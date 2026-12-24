package agent

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"mtsec/kernel/seams"
)

func TestCodexWirePlacesRootKeysBeforeTablesWithoutDuplicates(t *testing.T) {
	home := t.TempDir()
	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	orig := `model = "gpt-6.3-astra"
model_reasoning_effort = "max"

[windows]
sandbox = "elevated"

[computer_use.windows.always_allowed_app_ids]
"360se.exe" = true
`
	cfgPath := filepath.Join(codexDir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}

	adp := &codexCLIAdapter{}
	if err := adp.Wire(home, "http://127.0.0.1:3425", "mtsec-local-link", "gpt-5.4"); err != nil {
		t.Fatalf("Wire failed: %v", err)
	}
	// Re-wire with a different model to verify full idempotency.
	if err := adp.Wire(home, "http://127.0.0.1:3425", "mtsec-local-link", "o3"); err != nil {
		t.Fatalf("second Wire failed: %v", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)

	firstSection := strings.Index(text, "[windows]")
	rootBlockIdx := strings.Index(text, `model_provider = "mtsec_link"`)
	modelIdx := strings.Index(text, `model = "o3"`)
	tableIdx := strings.Index(text, `[model_providers.mtsec_link]`)

	if rootBlockIdx < 0 || rootBlockIdx > firstSection {
		t.Fatalf("model_provider must appear before [windows], got:\n%s", text)
	}
	if modelIdx < 0 || modelIdx > firstSection {
		t.Fatalf("model must appear before [windows], got:\n%s", text)
	}
	if tableIdx < firstSection {
		t.Fatalf("[model_providers.mtsec_link] should appear after existing tables, got:\n%s", text)
	}

	// Ensure original `model = "gpt-6.3-astra"` was commented out so TOML has no duplicate root key.
	activeModelLines := 0
	for _, ln := range strings.Split(text[:firstSection], "\n") {
		tr := strings.TrimSpace(ln)
		if isTomlKeyLine(tr, "model") {
			activeModelLines++
		}
	}
	if activeModelLines != 1 {
		t.Fatalf("expected exactly 1 active root model key, got %d:\n%s", activeModelLines, text)
	}

	// Ensure nothing was injected inside [computer_use.windows.always_allowed_app_ids].
	afterCUA := text[strings.Index(text, `[computer_use.windows.always_allowed_app_ids]`):tableIdx]
	if strings.Contains(afterCUA, "model_provider") || strings.Contains(afterCUA, "model =") {
		t.Fatalf("must not inject keys inside [computer_use.windows.always_allowed_app_ids]:\n%s", afterCUA)
	}

	st := adp.Detect(home)
	if !st.Wired || st.ActiveModel != "o3" {
		t.Fatalf("unexpected Detect status: %+v", st)
	}

	// Disconnect must restore the exact original file.
	if err := adp.Disconnect(home); err != nil {
		t.Fatalf("Disconnect failed: %v", err)
	}
	restored, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != orig {
		t.Fatalf("Disconnect did not restore original config:\ngot:\n%s\nwant:\n%s", string(restored), orig)
	}
}

func TestOpenCodeWireWithCatalogWritesV2GroupedProvidersAndModels(t *testing.T) {
	home := t.TempDir()
	adp := &openCodeAdapter{}

	// Seed legacy v1 opencode.json with both a stale mtsec_link and a user-owned custom provider.
	ocDir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(ocDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"model":"mtsec_link/claude-sonnet-4-6","provider":{"mtsec_link":{"options":{"baseURL":"http://127.0.0.1:3425/v1"}},"my_custom":{"name":"Keep Me"}}}`
	if err := os.WriteFile(filepath.Join(ocDir, "opencode.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	groups := []seams.AgentModelGroup{
		{
			ID:   "owlay_workbuddy",
			Name: "OwlayAI · WorkBuddy",
			Models: []seams.AgentModelEntry{
				{ID: "deepseek-v4.1-flash", Name: "DeepSeek V4.1 Flash", ContextLimit: 200000, OutputLimit: 32768, SupportsImg: true},
				{ID: "hy4flash-free", Name: "Hy4 Flash Free", Free: true, ContextLimit: 128000, OutputLimit: 16384},
			},
		},
		{
			ID:   "owlay_zcode",
			Name: "OwlayAI · ZCode",
			Models: []seams.AgentModelEntry{
				{ID: "glm-5.4", Name: "GLM 5.4", ContextLimit: 200000, OutputLimit: 32768},
			},
		},
	}

	if err := adp.WireWithCatalog(home, "http://127.0.0.1:3425", "mtsec-local-link", "glm-5.4", groups); err != nil {
		t.Fatalf("WireWithCatalog failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(ocDir, "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if _, hasLegacy := obj["provider"]; hasLegacy {
		t.Fatalf("legacy v1 'provider' key should be migrated and deleted, got: %s", string(raw))
	}
	if obj["model"] != "owlay_zcode/glm-5.4" {
		t.Fatalf("model = %v, want owlay_zcode/glm-5.4", obj["model"])
	}
	provs, _ := obj["providers"].(map[string]any)
	if _, ok := provs["my_custom"]; !ok {
		t.Fatalf("user-owned custom provider must be preserved")
	}
	if _, ok := provs["mtsec_link"]; ok {
		t.Fatalf("stale mtsec_link key should be replaced by grouped owlay_* providers")
	}
	wb, ok := provs["owlay_workbuddy"].(map[string]any)
	if !ok || wb["package"] != "@opencode/ai/providers/openai-compatible" || wb["name"] != "OwlayAI · WorkBuddy" {
		t.Fatalf("unexpected owlay_workbuddy provider: %+v", wb)
	}
	models, _ := wb["models"].(map[string]any)
	freeModel, _ := models["hy4flash-free"].(map[string]any)
	if freeModel == nil || freeModel["cost"] == nil {
		t.Fatalf("expected free model with zero cost badge metadata, got: %+v", freeModel)
	}

	st := adp.Detect(home)
	if !st.Wired || st.ActiveModel != "owlay_zcode/glm-5.4" {
		t.Fatalf("unexpected Detect status: %+v", st)
	}
}

func TestCodexWireWithCatalogGeneratesModelsJSONAndBearerAuth(t *testing.T) {
	home := t.TempDir()
	adp := &codexCLIAdapter{}
	groups := []seams.AgentModelGroup{{
		ID:   "owlay_workbuddy",
		Name: "OwlayAI · WorkBuddy",
		Models: []seams.AgentModelEntry{
			{ID: "deepseek-v4-pro", Name: "DeepSeek V4 Pro", ContextLimit: 200000, SupportsImg: true},
			{ID: "hy4flash-free", Name: "Hy4 Flash Free", Free: true, ContextLimit: 128000},
		},
	}}
	if err := adp.WireWithCatalog(home, "http://127.0.0.1:3425", "mtsec-local-link", "deepseek-v4-pro", groups); err != nil {
		t.Fatalf("WireWithCatalog failed: %v", err)
	}
	cfgRaw, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(cfgRaw)
	if !strings.Contains(cfg, "model_catalog_json =") || !strings.Contains(cfg, `experimental_bearer_token = "mtsec-local-link"`) || !strings.Contains(cfg, `requires_openai_auth = false`) {
		t.Fatalf("missing expected Codex desktop config fields:\n%s", cfg)
	}
	catRaw, err := os.ReadFile(filepath.Join(home, ".codex", "owlay-models.json"))
	if err != nil {
		t.Fatalf("owlay-models.json not written: %v", err)
	}
	var cat struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(catRaw, &cat); err != nil || len(cat.Models) != 2 {
		t.Fatalf("unexpected owlay-models.json: err=%v len=%d", err, len(cat.Models))
	}
	if cat.Models[1].DisplayName != "[WorkBuddy] Hy4 Flash Free (免费)" {
		t.Fatalf("unexpected display name: %s", cat.Models[1].DisplayName)
	}
}

func TestGrokBuildWireWithCatalogWritesGroupedConfigToml(t *testing.T) {
	home := t.TempDir()
	adp := &grokBuildAdapter{}
	groups := []seams.AgentModelGroup{{
		ID:   "owlay_workbuddy",
		Name: "OwlayAI · WorkBuddy",
		Models: []seams.AgentModelEntry{
			{ID: "deepseek-v4-pro", Name: "DeepSeek V4 Pro"},
			{ID: "hy4flash-free", Name: "Hy4 Flash Free", Free: true},
		},
	}}
	if err := adp.WireWithCatalog(home, "http://127.0.0.1:3425", "mtsec-local-link", "deepseek-v4-pro", groups); err != nil {
		t.Fatalf("Grok WireWithCatalog failed: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(home, ".grok", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `default = "owlay_workbuddy_deepseek-v4-pro"`) || !strings.Contains(text, `[WorkBuddy] Hy4 Flash Free (免费)`) || !strings.Contains(text, `base_url = "http://127.0.0.1:3425/v1"`) {
		t.Fatalf("unexpected grok config.toml:\n%s", text)
	}
	st := adp.Detect(home)
	if !st.Wired {
		t.Fatalf("expected Grok Detect wired=true, got %+v", st)
	}
}

func TestSyncOpenCodeDesktopVisibilityEnablesAllOwlayModels(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "drafts.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE state (name TEXT NOT NULL, key TEXT NOT NULL, value TEXT NOT NULL, updated_at INTEGER NOT NULL, PRIMARY KEY (name, key))`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO state VALUES ('opencode.global.dat', 'model', '{"user":[{"providerID":"opencode","modelID":"fledge-alpha-free","visibility":"show"}],"recent":[],"variant":{}}', 1000)`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	groups := []seams.AgentModelGroup{{
		ID:   "owlay_workbuddy",
		Name: "OwlayAI · WorkBuddy",
		Models: []seams.AgentModelEntry{
			{ID: "deepseek-v4.1-flash", Name: "DeepSeek V4.1 Flash"},
			{ID: "glm-5.4", Name: "GLM 5.4"},
		},
	}}
	if err := syncOpenCodeDesktopVisibility(dbPath, groups, "owlay_workbuddy/deepseek-v4.1-flash"); err != nil {
		t.Fatalf("syncOpenCodeDesktopVisibility failed: %v", err)
	}

	db2, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	var val string
	if err := db2.QueryRow(`SELECT value FROM state WHERE name='opencode.global.dat' AND key='model'`).Scan(&val); err != nil {
		t.Fatal(err)
	}
	var parsed openCodeGlobalModelState
	if err := json.Unmarshal([]byte(val), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.User) != 3 {
		t.Fatalf("expected 3 visible models (1 preserved + 2 owlay), got %d: %+v", len(parsed.User), parsed.User)
	}
	if len(parsed.Recent) == 0 || parsed.Recent[0].ProviderID != "owlay_workbuddy" || parsed.Recent[0].ModelID != "deepseek-v4.1-flash" {
		t.Fatalf("expected recent[0] = owlay_workbuddy/deepseek-v4.1-flash, got %+v", parsed.Recent)
	}
	db2.Close()

	// Lossless restore must bring drafts.sqlite back to the exact pre-OwlayAI JSON value!
	if err := restoreOpenCodeDesktopVisibility(dbPath); err != nil {
		t.Fatalf("restoreOpenCodeDesktopVisibility failed: %v", err)
	}
	db3, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db3.Close()
	var restoredVal string
	if err := db3.QueryRow(`SELECT value FROM state WHERE name='opencode.global.dat' AND key='model'`).Scan(&restoredVal); err != nil {
		t.Fatal(err)
	}
	wantOrig := `{"user":[{"providerID":"opencode","modelID":"fledge-alpha-free","visibility":"show"}],"recent":[],"variant":{}}`
	if restoredVal != wantOrig {
		t.Fatalf("expected byte-for-byte restored drafts.sqlite row:\ngot:  %s\nwant: %s", restoredVal, wantOrig)
	}
}

func TestLosslessBackupAndRestoreForExistingAndAbsentConfigs(t *testing.T) {
	home := t.TempDir()

	// 1. Existing Claude settings.json must be restored byte-for-byte after multiple Wire calls!
	claudeDir := filepath.Join(home, ".claude")
	_ = os.MkdirAll(claudeDir, 0o755)
	origClaude := "{\n  \"theme\": \"dark-daltonized\",\n  \"custom_flag\": 42\n}\n"
	claudePath := filepath.Join(claudeDir, "settings.json")
	_ = os.WriteFile(claudePath, []byte(origClaude), 0o600)

	claudeAdp := &claudeCodeAdapter{}
	if err := claudeAdp.Wire(home, "http://127.0.0.1:3425", "mtsec-local-link", "deepseek-v4-pro"); err != nil {
		t.Fatalf("claude Wire 1: %v", err)
	}
	if err := claudeAdp.Wire(home, "http://127.0.0.1:3425", "mtsec-local-link", "glm-5.4"); err != nil {
		t.Fatalf("claude Wire 2: %v", err)
	}
	st := claudeAdp.Detect(home)
	if !st.Wired || !st.HasBackup {
		t.Fatalf("expected claude wired=true hasBackup=true, got %+v", st)
	}
	if err := claudeAdp.Disconnect(home); err != nil {
		t.Fatalf("claude Disconnect: %v", err)
	}
	gotClaude, err := os.ReadFile(claudePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotClaude) != origClaude {
		t.Fatalf("claude settings.json not restored verbatim:\ngot:\n%s\nwant:\n%s", string(gotClaude), origClaude)
	}

	// 2. Absent Grok config must be cleanly REMOVED on Disconnect (zero leftover files!)
	grokAdp := &grokBuildAdapter{}
	if err := grokAdp.Wire(home, "http://127.0.0.1:3425", "mtsec-local-link", "deepseek-v4-pro"); err != nil {
		t.Fatalf("grok Wire: %v", err)
	}
	gst := grokAdp.Detect(home)
	if !gst.Wired || !gst.HasBackup {
		t.Fatalf("expected grok wired=true hasBackup=true, got %+v", gst)
	}
	if err := grokAdp.Disconnect(home); err != nil {
		t.Fatalf("grok Disconnect: %v", err)
	}
	if _, err := os.Stat(grokAdp.configPath(home)); !os.IsNotExist(err) {
		t.Fatalf("expected newly-created grok config.toml to be removed on restore, err=%v", err)
	}
	if _, err := os.Stat(grokAdp.userSettingsPath(home)); !os.IsNotExist(err) {
		t.Fatalf("expected newly-created grok user-settings.json to be removed on restore, err=%v", err)
	}
}
