package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"mtsec/kernel/seams"
	"mtsec/link/internal/store"
)

func TestMagpiePluginInstallLoginQuotaAndDispatch(t *testing.T) {
	pollCalls := 0
	mockHost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":                 "ok",
				"runtime":                "owlay-magpie-plugin-host/2.1",
				"node_version":           "v20.13.1",
				"installed_magpie_count": 3,
			})
		case "/magpie/inspect":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"package": "magpie-workbuddy",
				"version": "0.2.75",
				"providers": []map[string]any{{
					"id":       "workbuddy",
					"name":     "WorkBuddy 国内版",
					"base_url": "https://workbuddy.example.com/v1",
					"models":   []string{"claude-sonnet-4-6", "glm-4.7"},
					"methods": []map[string]any{{
						"index":         0,
						"type":          "oauth",
						"label":         "浏览器一键扫码登录",
						"has_authorize": true,
					}},
				}},
			})
		case "/magpie/auth/start":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"session_id":    "sess-wb-001",
				"package":       "magpie-workbuddy",
				"provider_id":   "workbuddy",
				"provider_name": "WorkBuddy 国内版",
				"base_url":      "https://workbuddy.example.com/v1",
				"mode":          "auto",
				"status":        "pending",
				"url":           "https://workbuddy.example.com/oauth?code=123",
				"instructions":  "请在浏览器中确认 WorkBuddy 授权登录",
			})
		case "/magpie/auth/poll":
			pollCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"found":         true,
				"session_id":    "sess-wb-001",
				"package":       "magpie-workbuddy",
				"provider_id":   "workbuddy",
				"provider_name": "WorkBuddy 国内版",
				"base_url":      "https://workbuddy.example.com/v1",
				"mode":          "auto",
				"status":        "success",
				"models":        []string{"claude-sonnet-4-6", "glm-4.7"},
				"credential": map[string]any{
					"type":     "oauth",
					"access":   "wb-access-token-1",
					"refresh":  "wb-refresh-token-1",
					"identity": "alice@workbuddy.cn",
					"raw": map[string]any{
						"type":     "oauth",
						"access":   "wb-access-token-1",
						"refresh":  "wb-refresh-token-1",
						"identity": "alice@workbuddy.cn",
					},
				},
			})
		case "/magpie/models":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"provider_id": "workbuddy",
				"base_url":    "https://workbuddy.example.com/v1",
				"models":      []string{"claude-sonnet-4-6", "glm-4.7", "deepseek-v4"},
			})
		case "/magpie/usage":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"supported":   true,
				"provider_id": "workbuddy",
				"usage": map[string]any{
					"label":            "5小时窗口",
					"remainingPercent": 72.0,
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockHost.Close()

	mockCloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/plugins/link-marketplace" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"public_key": "test-ed25519-pub",
				"kill_list":  []string{"malicious-plugin"},
				"stats":      map[string]any{"total": 1, "community_count": 1},
				"plugins": []map[string]any{{
					"id":               "magpie-workbuddy",
					"package":          "magpie-workbuddy",
					"name":             "WorkBuddy",
					"category":         "provider",
					"community":        true,
					"version":          "0.2.75",
					"author":           "magpie-community",
					"description_zh":   "WorkBuddy 国内版与国际版订阅插件",
					"default_wire":     "openai_chat",
					"default_driver":   "magpie_bridge",
					"auth_mode":        "oauth",
					"providers":        []string{"workbuddy"},
					"models":           []string{"claude-sonnet-4-6"},
					"users_count":      98000,
					"likes_count":      180,
				}},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockCloud.Close()

	d, err := New(t.TempDir(), mockHost.URL, "", nil)
	if err != nil {
		t.Fatalf("daemon.New failed: %v", err)
	}
	d.HomeDir = t.TempDir()
	_ = d.Store.Update(func(s *store.State) error {
		s.CloudURL = mockCloud.URL
		return nil
	})

	ctx := context.Background()
	h := d.CheckPluginHostHealth(ctx)
	if !h.Healthy || h.InstalledCount != 3 {
		t.Fatalf("unexpected plugin host health: %+v", h)
	}

	mp, err := d.FetchCloudMagpieMarketplace(ctx, false)
	if err != nil || len(mp.Plugins) != 1 {
		t.Fatalf("FetchCloudMagpieMarketplace failed: err=%v len=%d", err, len(mp.Plugins))
	}

	manifest, inspected, err := d.InstallCloudMagpiePlugin(ctx, mp.Plugins[0])
	if err != nil {
		t.Fatalf("InstallCloudMagpiePlugin failed: %v", err)
	}
	if manifest.Package != "magpie-workbuddy" || inspected == nil || len(inspected.Providers) != 1 {
		t.Fatalf("unexpected install result: manifest=%+v inspected=%+v", manifest, inspected)
	}

	sess, err := d.StartPluginAccountAuth(ctx, MagpieAuthStartInput{
		PluginID:     manifest.ID,
		ProviderID:   "workbuddy",
		MethodIndex:  0,
		AccountLabel: "我的 WorkBuddy 订阅",
	})
	if err != nil || sess.Status != "pending" || sess.URL == "" {
		t.Fatalf("StartPluginAccountAuth failed: err=%v sess=%+v", err, sess)
	}

	done, err := d.PollPluginAccountAuth(ctx, sess.SessionID)
	if err != nil || done.Status != "authorized" || done.Account == nil {
		t.Fatalf("PollPluginAccountAuth failed: err=%v done=%+v", err, done)
	}
	if pollCalls != 1 {
		t.Fatalf("expected 1 poll call, got %d", pollCalls)
	}
	if done.Account.Kind != store.AccountMagpiePlugin || done.Account.DriverID != "magpie_bridge" {
		t.Fatalf("unexpected account slot: %+v", done.Account)
	}
	if done.Account.QuotaRatio < 0.71 || done.Account.QuotaRatio > 0.73 {
		t.Fatalf("expected real usage ratio ~0.72, got %.3f", done.Account.QuotaRatio)
	}

	// Verify target resolution dispatches via magpie_bridge with plugin_package + sub_provider metadata!
	targets, _, _, err := d.ResolveTargets(ctx, seams.Principal{}, "deepseek-v4", seams.PoolOfficial)
	if err != nil || len(targets) == 0 {
		t.Fatalf("ResolveTargets failed: err=%v targets=%+v", err, targets)
	}
	if targets[0].DriverID != "magpie_bridge" || targets[0].Metadata["plugin_package"] != "magpie-workbuddy" || targets[0].Metadata["sub_provider"] != "workbuddy" {
		t.Fatalf("unexpected magpie_bridge target: %+v", targets[0])
	}

	// Verify silent OAuth token renewal persists cleanly into store.
	d.updateRefreshedAccountAuth(targets[0].ID, `{"access":"wb-access-token-2"}`)
	snap := d.Store.Snapshot()
	if snap.Accounts[0].Token != `{"access":"wb-access-token-2"}` {
		t.Fatalf("refreshed auth token was not persisted: %s", snap.Accounts[0].Token)
	}
}
