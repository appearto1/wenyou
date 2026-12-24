package registry

import (
	"context"
	"testing"

	"mtsec/kernel/security"
)

func TestFetchMagpieMarketplaceEmbeddedSnapshot(t *testing.T) {
	signer, err := security.GeneratePluginSigner()
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(signer, nil)
	items, stats := svc.FetchMagpieMarketplace(context.Background(), false)
	if len(items) < 270 {
		t.Fatalf("expected >= 270 merged official + community plugins, got %d (stats=%+v)", len(items), stats)
	}
	if stats.ByCategory["official_vendor"] < 30 {
		t.Fatalf("expected >= 30 official vendor presets, got %d", stats.ByCategory["official_vendor"])
	}
	if stats.ByCategory["provider"] < 90 {
		t.Fatalf("expected >= 90 community provider plugins, got %d", stats.ByCategory["provider"])
	}
	if stats.ByCategory["middleware"] < 30 {
		t.Fatalf("expected >= 30 community middleware plugins, got %d", stats.ByCategory["middleware"])
	}
}
