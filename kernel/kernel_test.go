package kernel_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
	"mtsec/kernel/security"
	"mtsec/kernel/tokenizer"
)

type testPlugin struct {
	id       string
	provides host.ServiceID
	requires []host.ServiceID
	events   *[]string
}

func (p *testPlugin) ID() string              { return p.id }
func (p *testPlugin) Kind() host.PluginKind   { return host.KindSystem }
func (p *testPlugin) Requires() []host.ServiceID { return p.requires }
func (p *testPlugin) Provide(reg *host.Registry) error {
	if p.provides != "" {
		return reg.ProvideService(p.provides, p.id)
	}
	return nil
}
func (p *testPlugin) Start(context.Context) error {
	*p.events = append(*p.events, "start:"+p.id)
	return nil
}
func (p *testPlugin) Stop(context.Context) error {
	*p.events = append(*p.events, "stop:"+p.id)
	return nil
}

func TestMicrokernelDAGLifecycle(t *testing.T) {
	var trace []string
	h := host.NewHost(nil)
	// Register consumer BEFORE provider to verify topological sorting.
	if err := h.Register(
		&testPlugin{id: "consumer", requires: []host.ServiceID{"svc.core"}, events: &trace},
		&testPlugin{id: "provider", provides: "svc.core", events: &trace},
	); err != nil {
		t.Fatal(err)
	}
	if err := h.Start(context.Background()); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if err := h.Stop(context.Background()); err != nil {
		t.Fatalf("stop failed: %v", err)
	}
	want := []string{"start:provider", "start:consumer", "stop:consumer", "stop:provider"}
	if !slices.Equal(trace, want) {
		t.Fatalf("lifecycle order mismatch: got %v want %v", trace, want)
	}
}

func TestMicrokernelCycleDetection(t *testing.T) {
	var trace []string
	h := host.NewHost(nil)
	_ = h.Register(
		&testPlugin{id: "a", provides: "svc.a", requires: []host.ServiceID{"svc.b"}, events: &trace},
		&testPlugin{id: "b", provides: "svc.b", requires: []host.ServiceID{"svc.a"}, events: &trace},
	)
	if err := h.Start(context.Background()); err == nil {
		t.Fatal("expected cycle error, got nil")
	}
}

func TestPluginEd25519SigningAndTrustPolicy(t *testing.T) {
	signer, err := security.GeneratePluginSigner()
	if err != nil {
		t.Fatal(err)
	}
	artifact := []byte("export async function onRequest(b){ return b; }")
	m := seams.PluginManifest{
		ID:          "magpie-test",
		Name:        "Test Plugin",
		Version:     "1.0.0",
		Kind:        "provider",
		TargetScope: "universal",
		Sharable:    true,
		Entrypoint:  "index.mjs",
		ArtifactSHA: security.SHA256Hex(artifact),
	}
	if err := signer.SignManifest(&m); err != nil {
		t.Fatal(err)
	}
	if err := signer.VerifyManifest(m, artifact); err != nil {
		t.Fatalf("expected valid signature: %v", err)
	}
	if err := signer.VerifyManifest(m, []byte("tampered")); !errors.Is(err, security.ErrArtifactHashMismatch) {
		t.Fatalf("expected artifact hash mismatch, got %v", err)
	}

	// Hard guardrail: unsigned dev plugin cannot enter shared node pool OR enterprise mode.
	devPlugin := seams.PluginManifest{
		ID:       "dev-local",
		Trust:    seams.TrustDevUnsigned,
		Sharable: true, // even if someone tries to flip sharable=true, kernel blocks it!
	}
	if err := security.EnforcePluginPolicy(devPlugin, true, false, nil); !errors.Is(err, security.ErrUnsignedSharedDenied) {
		t.Fatalf("expected ErrUnsignedSharedDenied, got %v", err)
	}
	if err := security.EnforcePluginPolicy(devPlugin, false, true, nil); !errors.Is(err, security.ErrEnterprisePluginDeny) {
		t.Fatalf("expected ErrEnterprisePluginDeny, got %v", err)
	}
	// Kill-switch revokes even signed plugins immediately.
	if err := security.EnforcePluginPolicy(m, true, false, map[string]bool{m.ID: true}); !errors.Is(err, security.ErrPluginKilled) {
		t.Fatalf("expected ErrPluginKilled, got %v", err)
	}
}

func TestSecretBoxAndAntiCheatTokenizer(t *testing.T) {
	box := security.NewSecretBox("unit-test-master-secret")
	enc, err := box.Encrypt("sk-upstream-super-secret-value")
	if err != nil {
		t.Fatal(err)
	}
	dec, err := box.Decrypt(enc)
	if err != nil || dec != "sk-upstream-super-secret-value" {
		t.Fatalf("secretbox roundtrip failed: %q err=%v", dec, err)
	}

	// Malicious edge node claims 5000 output tokens for a 30-byte response -> flagged & capped!
	chk := tokenizer.VerifySharedNodeOutput(5000, 0, 30)
	if !chk.Flagged {
		t.Fatal("expected anti-cheat tokenizer to flag inflated output_tokens")
	}
	if chk.AcceptedTokens >= 100 {
		t.Fatalf("expected capped accepted tokens, got %d", chk.AcceptedTokens)
	}
}
