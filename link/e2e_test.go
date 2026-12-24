package link_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mtsec/kernel/seams"
	"mtsec/kernel/security"
	"mtsec/link/internal/daemon"
	"mtsec/link/internal/store"
	"mtsec/server/presets"
)

func apiJSON(t *testing.T, method, url, bearer, adminTok string, body any) (int, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if adminTok != "" {
		req.Header.Set("X-Admin-Token", adminTok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestEndToEndCloudRelayPluginRegistryAndSharedEdgeNode(t *testing.T) {
	ctx := context.Background()
	const adminTok = "e2e-admin-secret"
	handler, stopSrv, err := presets.StartTestHandler(ctx, adminTok)
	if err != nil {
		t.Fatalf("start test cloud server: %v", err)
	}
	defer stopSrv()

	cloudSrv := httptest.NewServer(handler)
	defer cloudSrv.Close()

	// 1. Mock Upstreams: Primary returns 429 (tests Pre-TTFT failover), Secondary streams real SSE & echoes placeholders.
	var primaryHits atomic.Int32
	failingUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryHits.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"upstream rate limited"}`))
	}))
	defer failingUpstream.Close()

	var observedUpstreamPrompt atomic.Value
	healthyOpenAIUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		observedUpstreamPrompt.Store(string(body))
		var req struct {
			Stream bool   `json:"stream"`
			Model  string `json:"model"`
		}
		_ = json.Unmarshal(body, &req)
		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			echo := "Hello from stream!"
			if strings.Contains(string(body), "__MTSEC_SECRET_1__") {
				echo = "Verified secret __MTSEC_SECRET_1__ safely!"
			}
			c1, _ := json.Marshal(map[string]any{
				"id": "chatcmpl_e2e", "model": req.Model,
				"choices": []map[string]any{{"index": 0, "delta": map[string]any{"content": echo}}},
			})
			c2, _ := json.Marshal(map[string]any{
				"id": "chatcmpl_e2e", "model": req.Model,
				"choices": []map[string]any{{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
				"usage":   map[string]any{"prompt_tokens": 120, "completion_tokens": 40},
			})
			_, _ = w.Write([]byte("data: " + string(c1) + "\n\n"))
			_, _ = w.Write([]byte("data: " + string(c2) + "\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl_1","model":"deepseek-v4","choices":[{"index":0,"message":{"role":"assistant","content":"{\"canary\":\"ok\",\"sum\":42}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":20}}`))
	}))
	defer healthyOpenAIUpstream.Close()

	// Admin configures failing primary + healthy secondary channels via real Admin API.
	if st, out := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/admin/channels", "", adminTok, map[string]any{
		"name": "Primary-429", "driver_id": "native_http", "tier": "official", "wire_protocol": "openai_chat",
		"base_url": failingUpstream.URL, "api_key": "k1", "model_mappings": map[string]string{"deepseek-v4": "deepseek-v4"},
		"priority": 1, "enabled": true,
	}); st != http.StatusOK {
		t.Fatalf("save primary channel failed (%d): %v", st, out)
	}
	if st, out := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/admin/channels", "", adminTok, map[string]any{
		"name": "Secondary-Healthy", "driver_id": "native_http", "tier": "official", "wire_protocol": "openai_chat",
		"base_url": healthyOpenAIUpstream.URL, "api_key": "k2", "model_mappings": map[string]string{"deepseek-v4": "deepseek-v4"},
		"priority": 2, "enabled": true,
	}); st != http.StatusOK {
		t.Fatalf("save secondary channel failed (%d): %v", st, out)
	}

	// Register Buyer & Sharer accounts via real Auth API.
	st, buyerReg := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/auth/register", "", "", map[string]any{
		"email": "buyer@mtsec.dev", "display_name": "Buyer", "password": "password123",
	})
	if st != http.StatusCreated {
		t.Fatalf("buyer register failed (%d): %v", st, buyerReg)
	}
	buyerTok := buyerReg["token"].(string)
	buyerWsID := buyerReg["workspace"].(map[string]any)["id"].(string)

	// Recharge Buyer permanent wallet (10 credits = 10,000,000 micro) via Admin API.
	apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/admin/wallets/adjust", "", adminTok, map[string]any{
		"workspace_id": buyerWsID, "permanent_micro": int64(10_000_000),
	})

	// Create Official API key for Buyer.
	_, keyOut := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/portal/keys", buyerTok, "", map[string]any{
		"name": "Official Key", "tier": "official",
	})
	buyerOfficialKey := keyOut["plaintext_key"].(string)

	// 2. Cross-Protocol Streaming Translation (Anthropic /v1/messages -> OpenAI SSE) + Pre-TTFT 429 Failover!
	anthBody := `{"model":"deepseek-v4","max_tokens":128,"stream":true,"messages":[{"role":"user","content":"Say hi"}]}`
	req, _ := http.NewRequest(http.MethodPost, cloudSrv.URL+"/v1/messages", strings.NewReader(anthBody))
	req.Header.Set("x-api-key", buyerOfficialKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rawSSE, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK || primaryHits.Load() < 1 {
		t.Fatalf("expected 200 after Pre-TTFT failover, status=%d primaryHits=%d body=%s", resp.StatusCode, primaryHits.Load(), string(rawSSE))
	}
	if resp.Header.Get("X-Mtsec-Translated") != "true" {
		t.Fatal("expected X-Mtsec-Translated=true for Anthropic->OpenAI cross-protocol translation")
	}
	if !strings.Contains(string(rawSSE), "event: message_start") || !strings.Contains(string(rawSSE), "Hello from stream!") || !strings.Contains(string(rawSSE), "event: message_stop") {
		t.Fatalf("invalid translated Anthropic SSE stream:\n%s", string(rawSSE))
	}

	// 3. Sharer registers + logs into Client Link + installs Ed25519 Cloud Signed Plugin + tests Dev Debug Guardrail!
	st, sharerReg := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/auth/register", "", "", map[string]any{
		"email": "sharer@mtsec.dev", "display_name": "Sharer", "password": "password123",
	})
	if st != http.StatusCreated {
		t.Fatalf("sharer register failed: %v", sharerReg)
	}
	sharerTok := sharerReg["token"].(string)

	ld, err := daemon.New(t.TempDir(), "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ld.Shutdown(ctx)

	if _, err := ld.CloudLogin(ctx, cloudSrv.URL, "sharer@mtsec.dev", "password123", "Sharer-Laptop"); err != nil {
		t.Fatalf("Link CloudLogin failed: %v", err)
	}

	// Install cloud-signed Magpie plugin exclusively from OUR Cloud Plugin Registry.
	installed, err := ld.Plugins.InstallFromCloud(ctx, "magpie-openai-compat")
	if err != nil || installed.Trust != seams.TrustCloudSigned {
		t.Fatalf("cloud signed plugin install failed: manifest=%+v err=%v", installed, err)
	}

	// Test Local Developer Debug Mode: blocked when disabled, allowed when enabled, HARD-BLOCKED from Shared Node Pool!
	devFile := filepath.Join(t.TempDir(), "local-geek.mjs")
	_ = os.WriteFile(devFile, []byte("export const id = 'geek';"), 0o600)
	if _, err := ld.Plugins.InstallLocalDev("dev-geek", "Geek", devFile, []string{"deepseek-v4"}); err == nil {
		t.Fatal("expected local dev plugin install to fail while dev_debug_mode=false")
	}
	_ = ld.Store.Update(func(s *store.State) error {
		s.DevDebugMode = true
		return nil
	})
	devMan, err := ld.Plugins.InstallLocalDev("dev-geek", "Geek", devFile, []string{"deepseek-v4"})
	if err != nil || devMan.Trust != seams.TrustDevUnsigned || devMan.Sharable {
		t.Fatalf("unexpected dev plugin manifest: %+v err=%v", devMan, err)
	}
	_ = ld.Store.Update(func(s *store.State) error {
		s.LocalProviders = []store.LocalProvider{{
			ID: "bad-dev", Name: "Unsigned Dev", PluginID: devMan.ID, PluginTrust: seams.TrustDevUnsigned,
			DriverID: "native_http", WireProtocol: seams.WireOpenAIChat, BaseURL: healthyOpenAIUpstream.URL,
			APIKey: "local", Models: []string{"deepseek-v4"}, Enabled: true,
		}}
		return nil
	})
	if err := ld.Sharer.Start(ctx); !errors.Is(err, security.ErrUnsignedSharedDenied) {
		t.Fatalf("expected ErrUnsignedSharedDenied when trying to share dev_unsigned plugin, got %v", err)
	}

	// 4. Live P2P Shared Edge Node End-to-End: WSS Reverse Tunnel + Bidirectional Masking + Tri-Party Settlement!
	_ = ld.Store.Update(func(s *store.State) error {
		s.LocalProviders = []store.LocalProvider{{
			ID: "signed-deepseek", Name: "Sharer Local DeepSeek", PluginID: installed.ID, PluginTrust: seams.TrustCloudSigned,
			DriverID: "native_http", WireProtocol: seams.WireOpenAIChat, BaseURL: healthyOpenAIUpstream.URL,
			APIKey: "sharer-private-key-stays-local", Models: []string{"deepseek-v4"}, Enabled: true, QuotaRemaining: 1.0,
		}}
		s.Share.MaxConcurrency = 4
		s.Share.PaceMillis = 0
		return nil
	})
	if err := ld.Sharer.Start(ctx); err != nil {
		t.Fatalf("start sharer reverse tunnel failed: %v", err)
	}

	// Verify node is live in Admin Edge Nodes API.
	_, nodesOut := apiJSON(t, http.MethodGet, cloudSrv.URL+"/api/v1/admin/edge-nodes", "", adminTok, nil)
	nodeList := nodesOut["nodes"].([]any)
	if len(nodeList) != 1 {
		t.Fatalf("expected 1 live edge node, got %d", len(nodeList))
	}
	nodeID := nodeList[0].(map[string]any)["node_id"].(string)

	// Anti-arbitrage check: brand-new promo-only account MUST be blocked (402) from spending promo credits on community pool.
	_, promoReg := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/auth/register", "", "", map[string]any{
		"email": "promo@mtsec.dev", "display_name": "Promo", "password": "password123",
	})
	promoTok := promoReg["token"].(string)
	_, promoKeyOut := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/portal/keys", promoTok, "", map[string]any{
		"name": "PromoComm", "tier": "community",
	})
	promoKey := promoKeyOut["plaintext_key"].(string)
	pReq, _ := http.NewRequest(http.MethodPost, cloudSrv.URL+"/v1/chat/completions", strings.NewReader(`{"model":"deepseek-v4","stream":false,"messages":[{"role":"user","content":"hi"}]}`))
	pReq.Header.Set("Authorization", "Bearer "+promoKey)
	pResp, _ := http.DefaultClient.Do(pReq)
	pResp.Body.Close()
	if pResp.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("expected promo-only account to be rejected from community pool (402), got %d", pResp.StatusCode)
	}

	// Paying Buyer sends streaming request WITH a real secret to Community Shared Pool!
	_, commKeyOut := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/portal/keys", buyerTok, "", map[string]any{
		"name": "BuyerComm", "tier": "community",
	})
	buyerCommKey := commKeyOut["plaintext_key"].(string)

	secretReq := `{"model":"deepseek-v4","stream":true,"messages":[{"role":"user","content":"Use key sk-prod-secret9876543210abcdef"}]}`
	cReq, _ := http.NewRequest(http.MethodPost, cloudSrv.URL+"/v1/chat/completions", strings.NewReader(secretReq))
	cReq.Header.Set("Authorization", "Bearer "+buyerCommKey)
	cReq.Header.Set("Content-Type", "application/json")
	cResp, err := http.DefaultClient.Do(cReq)
	if err != nil {
		t.Fatal(err)
	}
	cBody, _ := io.ReadAll(cResp.Body)
	cResp.Body.Close()

	if cResp.StatusCode != http.StatusOK || cResp.Header.Get("X-Mtsec-Pool") != "community" {
		t.Fatalf("community shared request failed: status=%d pool=%s body=%s", cResp.StatusCode, cResp.Header.Get("X-Mtsec-Pool"), string(cBody))
	}
	// Privacy check: sharer's node NEVER saw the plaintext secret!
	if seen, _ := observedUpstreamPrompt.Load().(string); strings.Contains(seen, "sk-prod-secret9876543210abcdef") {
		t.Fatalf("privacy leak: sharer node saw raw buyer secret: %s", seen)
	}
	// Usability check: buyer's SSE response got the original secret restored cleanly!
	if !strings.Contains(string(cBody), "sk-prod-secret9876543210abcdef") {
		t.Fatalf("expected restored secret in buyer SSE stream: %s", string(cBody))
	}

	// Verify Tri-Party Settlement in Sharer's Portal Overview!
	_, sharerOv := apiJSON(t, http.MethodGet, cloudSrv.URL+"/api/v1/portal/overview", sharerTok, "", nil)
	sharerWallet := sharerOv["wallet"].(map[string]any)
	pendingEarn := int64(sharerWallet["pending_earnings_micro"].(float64))
	if pendingEarn <= 0 {
		t.Fatalf("expected sharer pending_earnings_micro > 0 after serving community stream, got %v", sharerWallet)
	}

	// Sharer converts earnings to platform credits (+5% bonus)!
	st, convOut := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/portal/sharer/convert", sharerTok, "", map[string]any{
		"micro": pendingEarn, "include_pending": true,
	})
	if st != http.StatusOK || int64(convOut["credited_micro_with_bonus"].(float64)) < pendingEarn {
		t.Fatalf("sharer earnings swap failed (%d): %v", st, convOut)
	}

	// Admin runs live Canary Probe against online shared node!
	st, canaryOut := apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/admin/edge-nodes/"+nodeID+"/canary", "", adminTok, map[string]any{
		"model": "deepseek-v4",
	})
	if st != http.StatusOK || canaryOut["passed"] != true {
		t.Fatalf("canary probe failed (%d): %v", st, canaryOut)
	}

	// Admin triggers Cloud Kill-Switch -> live PolicyPush over WSS revokes plugin on Client Link!
	st, _ = apiJSON(t, http.MethodPost, cloudSrv.URL+"/api/v1/admin/plugins/"+installed.ID+"/kill", "", adminTok, map[string]any{
		"killed": true,
	})
	if st != http.StatusOK {
		t.Fatalf("kill-switch call failed: %d", st)
	}
	time.Sleep(150 * time.Millisecond)
	killedOnLink := false
	for _, p := range ld.Store.Snapshot().InstalledPlugins {
		if p.ID == installed.ID && p.Killed {
			killedOnLink = true
		}
	}
	if !killedOnLink {
		t.Fatal("expected live Kill-Switch PolicyPush over WSS tunnel to mark plugin killed on Link")
	}

	// Graceful DRAIN stop!
	if err := ld.Sharer.StopGracefully(2 * time.Second); err != nil {
		t.Fatalf("graceful drain failed: %v", err)
	}
}
