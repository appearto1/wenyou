package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

const ServiceAgentAdapter host.ServiceID = "seams.agent_adapter"

// BuiltinAgentAdaptersPlugin registers Magpie-style surgical config wiring adapters
// for Claude Code, Codex CLI, DeepSeek Harness (DSH), and OpenCode.
type BuiltinAgentAdaptersPlugin struct {
	adapters []seams.AgentAdapter
}

func NewBuiltinAgentAdaptersPlugin() *BuiltinAgentAdaptersPlugin {
	return &BuiltinAgentAdaptersPlugin{
		adapters: []seams.AgentAdapter{
			&claudeCodeAdapter{},
			&codexCLIAdapter{},
			&openCodeAdapter{},
			&grokBuildAdapter{},
			&dshAdapter{},
		},
	}
}

func (p *BuiltinAgentAdaptersPlugin) ID() string              { return "agent-adapters-builtin" }
func (p *BuiltinAgentAdaptersPlugin) Kind() host.PluginKind   { return host.KindAgent }
func (p *BuiltinAgentAdaptersPlugin) Requires() []host.ServiceID { return nil }
func (p *BuiltinAgentAdaptersPlugin) Provide(reg *host.Registry) error {
	for _, a := range p.adapters {
		reg.RegisterExtension(ServiceAgentAdapter, a)
	}
	return nil
}
func (p *BuiltinAgentAdaptersPlugin) Start(context.Context) error { return nil }
func (p *BuiltinAgentAdaptersPlugin) Stop(context.Context) error  { return nil }

// --- Claude Code (~/.claude/settings.json) ---
type claudeCodeAdapter struct{}

func (a *claudeCodeAdapter) AgentID() string     { return "claude-code" }
func (a *claudeCodeAdapter) DisplayName() string { return "Claude Code" }

func (a *claudeCodeAdapter) configPath(home string) string {
	return filepath.Join(home, ".claude", "settings.json")
}

func (a *claudeCodeAdapter) Detect(home string) seams.AgentWiringStatus {
	p := a.configPath(home)
	st := seams.AgentWiringStatus{
		AgentID:     a.AgentID(),
		DisplayName: a.DisplayName(),
		ConfigPath:  p,
		HasBackup:   hasOriginalBackup(p),
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		_, dirErr := os.Stat(filepath.Dir(p))
		st.Installed = dirErr == nil
		return st
	}
	st.Installed = true
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		if env, ok := obj["env"].(map[string]any); ok {
			if url, _ := env["ANTHROPIC_BASE_URL"].(string); strings.Contains(url, "127.0.0.1") || strings.Contains(url, "localhost") {
				st.Wired = true
			}
			st.ActiveModel, _ = env["ANTHROPIC_MODEL"].(string)
			if st.ActiveModel == "" {
				st.ActiveModel, _ = env["OWLAY_CLAUDE_TARGET_MODEL"].(string)
			}
		}
	}
	return st
}

func (a *claudeCodeAdapter) Wire(home, gatewayURL, apiKey, model string) error {
	return a.WireWithCatalog(home, gatewayURL, apiKey, model, nil)
}

func (a *claudeCodeAdapter) WireWithCatalog(home, gatewayURL, apiKey, model string, groups []seams.AgentModelGroup) error {
	p := a.configPath(home)
	if err := backupOriginalIfAbsent(p); err != nil {
		return err
	}
	obj := readJSONMapOrEmpty(p)
	env, _ := obj["env"].(map[string]any)
	if env == nil {
		env = make(map[string]any)
	}
	env["ANTHROPIC_BASE_URL"] = strings.TrimRight(gatewayURL, "/")
	env["ANTHROPIC_AUTH_TOKEN"] = apiKey
	env["ANTHROPIC_API_KEY"] = apiKey
	if model == "" && len(groups) > 0 && len(groups[0].Models) > 0 {
		model = groups[0].Models[0].ID
	}
	if model != "" {
		// Claude Desktop strictly validates that ANTHROPIC_MODEL / ANTHROPIC_DEFAULT_*_MODEL look like Claude models;
		// non-Claude models (e.g. deepseek-v4-pro from WorkBuddy) are stored in OWLAY_CLAUDE_TARGET_MODEL so
		// Claude Desktop shows zero unrecognized-model warnings while OwlayAI Link transparently routes claude-* to it!
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "claude-") {
			env["ANTHROPIC_MODEL"] = model
			env["ANTHROPIC_DEFAULT_SONNET_MODEL"] = model
			env["ANTHROPIC_DEFAULT_OPUS_MODEL"] = model
			env["ANTHROPIC_DEFAULT_HAIKU_MODEL"] = model
			delete(env, "OWLAY_CLAUDE_TARGET_MODEL")
		} else {
			env["OWLAY_CLAUDE_TARGET_MODEL"] = model
			delete(env, "ANTHROPIC_MODEL")
			delete(env, "ANTHROPIC_DEFAULT_SONNET_MODEL")
			delete(env, "ANTHROPIC_DEFAULT_OPUS_MODEL")
			delete(env, "ANTHROPIC_DEFAULT_HAIKU_MODEL")
		}
	}
	obj["env"] = env
	return writeJSONAtomic(p, obj)
}

func (a *claudeCodeAdapter) Disconnect(home string) error {
	p := a.configPath(home)
	if hasOriginalBackup(p) {
		return restoreFromBackup(p)
	}
	obj := readJSONMapOrEmpty(p)
	if len(obj) == 0 {
		return nil
	}
	if env, ok := obj["env"].(map[string]any); ok {
		if url, _ := env["ANTHROPIC_BASE_URL"].(string); strings.Contains(url, "127.0.0.1") || strings.Contains(url, "localhost") {
			delete(env, "ANTHROPIC_BASE_URL")
		}
		if tok, _ := env["ANTHROPIC_AUTH_TOKEN"].(string); tok == "mtsec-local-link" {
			delete(env, "ANTHROPIC_AUTH_TOKEN")
		}
		if key, _ := env["ANTHROPIC_API_KEY"].(string); key == "mtsec-local-link" {
			delete(env, "ANTHROPIC_API_KEY")
		}
		delete(env, "OWLAY_CLAUDE_TARGET_MODEL")
		if len(env) == 0 {
			delete(obj, "env")
		}
	}
	if len(obj) == 0 {
		_ = os.Remove(p)
		return nil
	}
	return writeJSONAtomic(p, obj)
}

// --- Codex CLI (~/.codex/config.toml) ---
type codexCLIAdapter struct{}

func (a *codexCLIAdapter) AgentID() string     { return "codex" }
func (a *codexCLIAdapter) DisplayName() string { return "OpenAI Codex CLI" }

func (a *codexCLIAdapter) configPath(home string) string {
	return filepath.Join(home, ".codex", "config.toml")
}

func (a *codexCLIAdapter) Detect(home string) seams.AgentWiringStatus {
	p := a.configPath(home)
	st := seams.AgentWiringStatus{
		AgentID:     a.AgentID(),
		DisplayName: a.DisplayName(),
		ConfigPath:  p,
		HasBackup:   hasOriginalBackup(p),
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		_, dirErr := os.Stat(filepath.Dir(p))
		st.Installed = dirErr == nil
		return st
	}
	st.Installed = true
	content := string(raw)
	st.Wired = strings.Contains(content, "# BEGIN MTSEC-LINK")
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			// Stop at the first [table] section so we only read top-level root model.
			break
		}
		if strings.HasPrefix(trimmed, "model =") {
			st.ActiveModel = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "model =")), `"'`)
		}
	}
	return st
}

const (
	codexRootBegin  = "# BEGIN MTSEC-LINK-ROOT"
	codexRootEnd    = "# END MTSEC-LINK-ROOT"
	codexTableBegin = "# BEGIN MTSEC-LINK"
	codexTableEnd   = "# END MTSEC-LINK"
	codexOrigPrefix = "# mtsec-orig: "
)

func (a *codexCLIAdapter) catalogPath(home string) string {
	return filepath.Join(home, ".codex", "owlay-models.json")
}

func (a *codexCLIAdapter) Wire(home, gatewayURL, apiKey, model string) error {
	return a.WireWithCatalog(home, gatewayURL, apiKey, model, nil)
}

// WireWithCatalog surgically places root-level keys (`model_provider`, `model`, `model_catalog_json`)
// BEFORE the first TOML [table], writes Link's full grouped model catalog into `~/.codex/owlay-models.json`
// so BOTH Codex Desktop App and Codex CLI show all Link models, and configures `[model_providers.mtsec_link]`
// with `experimental_bearer_token` + `requires_openai_auth = false` so Codex Desktop authenticates cleanly
// even without an interactive shell env!
func (a *codexCLIAdapter) WireWithCatalog(home, gatewayURL, apiKey, model string, groups []seams.AgentModelGroup) error {
	p := a.configPath(home)
	if err := backupOriginalIfAbsent(p); err != nil {
		return err
	}
	existing, _ := os.ReadFile(p)
	cleaned := cleanCodexManagedContent(string(existing))

	if strings.TrimSpace(model) == "" {
		if len(groups) > 0 && len(groups[0].Models) > 0 {
			model = groups[0].Models[0].ID
		} else {
			model = "gpt-5.4"
		}
	}
	if strings.TrimSpace(apiKey) == "" {
		apiKey = "mtsec-local-link"
	}

	// Write pure UTF-8 (no BOM) custom model catalog JSON when Link has live grouped models.
	catalogLine := ""
	catFile := a.catalogPath(home)
	if len(groups) > 0 {
		if err := writeCodexModelCatalog(catFile, groups); err == nil {
			catalogLine = fmt.Sprintf("model_catalog_json = %q\n", catFile)
		}
	}

	// Split cleaned content into root lines (before first [table]) and table sections.
	lines := strings.Split(strings.ReplaceAll(cleaned, "\r\n", "\n"), "\n")
	firstSection := len(lines)
	for i, ln := range lines {
		if strings.HasPrefix(strings.TrimSpace(ln), "[") {
			firstSection = i
			break
		}
	}

	var rootOut []string
	for _, ln := range lines[:firstSection] {
		trimmed := strings.TrimSpace(ln)
		if isTomlKeyLine(trimmed, "model") || isTomlKeyLine(trimmed, "model_provider") || isTomlKeyLine(trimmed, "model_catalog_json") {
			rootOut = append(rootOut, codexOrigPrefix+ln)
		} else {
			rootOut = append(rootOut, ln)
		}
	}

	rootBlock := fmt.Sprintf(
		"%s\nmodel_provider = \"mtsec_link\"\nmodel = %q\n%s%s",
		codexRootBegin, model, catalogLine, codexRootEnd,
	)
	tableBlock := fmt.Sprintf(
		"%s\n[model_providers.mtsec_link]\nname = \"OwlayAI Link\"\nbase_url = %q\nwire_api = \"responses\"\nexperimental_bearer_token = %q\nrequires_openai_auth = false\n%s\n",
		codexTableBegin, strings.TrimRight(gatewayURL, "/")+"/v1", apiKey, codexTableEnd,
	)

	var parts []string
	parts = append(parts, rootBlock)
	if restRoot := strings.TrimSpace(strings.Join(rootOut, "\n")); restRoot != "" {
		parts = append(parts, restRoot)
	}
	if firstSection < len(lines) {
		if sections := strings.TrimSpace(strings.Join(lines[firstSection:], "\n")); sections != "" {
			parts = append(parts, sections)
		}
	}
	parts = append(parts, strings.TrimSpace(tableBlock))

	final := strings.Join(parts, "\n\n") + "\n"
	return writeFileAtomic(p, []byte(final))
}

func writeCodexModelCatalog(path string, groups []seams.AgentModelGroup) error {
	type codexReasoning struct {
		Effort      string `json:"effort"`
		Description string `json:"description"`
	}
	type codexTrunc struct {
		Mode  string `json:"mode"`
		Limit int    `json:"limit"`
	}
	type codexModel struct {
		Slug                          string           `json:"slug"`
		DisplayName                   string           `json:"display_name"`
		Description                   string           `json:"description"`
		DefaultReasoningLevel         string           `json:"default_reasoning_level"`
		SupportedReasoningLevels      []codexReasoning `json:"supported_reasoning_levels"`
		ShellType                     string           `json:"shell_type"`
		Visibility                    string           `json:"visibility"`
		SupportedInAPI                bool             `json:"supported_in_api"`
		Priority                      int              `json:"priority"`
		DefaultReasoningSummary       string           `json:"default_reasoning_summary"`
		SupportVerbosity              bool             `json:"support_verbosity"`
		DefaultVerbosity              string           `json:"default_verbosity"`
		ApplyPatchToolType            string           `json:"apply_patch_tool_type"`
		WebSearchToolType             string           `json:"web_search_tool_type"`
		TruncationPolicy              codexTrunc       `json:"truncation_policy"`
		SupportsImageDetailOriginal   bool             `json:"supports_image_detail_original"`
		ContextWindow                 int              `json:"context_window"`
		EffectiveContextWindowPercent int              `json:"effective_context_window_percent"`
		ExperimentalSupportedTools    []string         `json:"experimental_supported_tools"`
		InputModalities               []string         `json:"input_modalities"`
		SupportsSearchTool            bool             `json:"supports_search_tool"`
		BaseInstructions              string           `json:"base_instructions"`
	}

	levels := []codexReasoning{
		{Effort: "low", Description: "快速响应，轻量推理"},
		{Effort: "medium", Description: "均衡速度与深度推理"},
		{Effort: "high", Description: "深度代码分析与复杂任务推理"},
	}

	seen := map[string]bool{}
	var list []codexModel
	prio := 1
	for _, g := range groups {
		shortGroup := strings.TrimPrefix(strings.TrimSpace(g.Name), "OwlayAI · ")
		if shortGroup == "" {
			shortGroup = "OwlayAI"
		}
		for _, m := range g.Models {
			if m.ID == "" || seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			disp := m.Name
			if disp == "" {
				disp = m.ID
			}
			if m.Free {
				disp += " (免费)"
			}
			ctxWin := m.ContextLimit
			if ctxWin <= 0 {
				ctxWin = 200_000
			}
			mods := []string{"text"}
			if m.SupportsImg {
				mods = []string{"text", "image"}
			}
			list = append(list, codexModel{
				Slug:                          m.ID,
				DisplayName:                   fmt.Sprintf("[%s] %s", shortGroup, disp),
				Description:                   fmt.Sprintf("%s · 通过 OwlayAI Link 本地网关路由", g.Name),
				DefaultReasoningLevel:         "medium",
				SupportedReasoningLevels:      levels,
				ShellType:                     "unified_exec",
				Visibility:                    "list",
				SupportedInAPI:                true,
				Priority:                      prio,
				DefaultReasoningSummary:       "none",
				SupportVerbosity:              false,
				DefaultVerbosity:              "low",
				ApplyPatchToolType:            "freeform",
				WebSearchToolType:             "text_and_image",
				TruncationPolicy:              codexTrunc{Mode: "tokens", Limit: 10000},
				SupportsImageDetailOriginal:   false,
				ContextWindow:                 ctxWin,
				EffectiveContextWindowPercent: 95,
				ExperimentalSupportedTools:    []string{},
				InputModalities:               mods,
				SupportsSearchTool:            false,
				BaseInstructions:              "You are Codex, an expert AI coding assistant powered via OwlayAI Link.",
			})
			prio++
		}
	}
	if len(list) == 0 {
		return nil
	}
	raw, err := json.MarshalIndent(map[string]any{"models": list}, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(raw, '\n'))
}

func (a *codexCLIAdapter) Disconnect(home string) error {
	_ = os.Remove(a.catalogPath(home))
	p := a.configPath(home)
	if hasOriginalBackup(p) {
		return restoreFromBackup(p)
	}
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	restored := strings.TrimSpace(cleanCodexManagedContent(string(raw)))
	if restored == "" {
		return os.Remove(p)
	}
	return writeFileAtomic(p, []byte(restored+"\n"))
}

func cleanCodexManagedContent(content string) string {
	s := strings.ReplaceAll(content, "\r\n", "\n")
	s = stripManagedBlock(s, codexRootBegin, codexRootEnd)
	s = stripManagedBlock(s, codexTableBegin, codexTableEnd)
	// Restore any previously commented original root keys.
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		if strings.HasPrefix(ln, codexOrigPrefix) {
			lines[i] = strings.TrimPrefix(ln, codexOrigPrefix)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func isTomlKeyLine(trimmed, key string) bool {
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	if !strings.HasPrefix(trimmed, key) {
		return false
	}
	rest := strings.TrimSpace(trimmed[len(key):])
	return strings.HasPrefix(rest, "=")
}

// --- DeepSeek Harness (~/.dsh/config.json) ---
type dshAdapter struct{}

func (a *dshAdapter) AgentID() string     { return "dsh" }
func (a *dshAdapter) DisplayName() string { return "DeepSeek Harness (DSH)" }

func (a *dshAdapter) configPath(home string) string {
	return filepath.Join(home, ".dsh", "config.json")
}

func (a *dshAdapter) Detect(home string) seams.AgentWiringStatus {
	p := a.configPath(home)
	st := seams.AgentWiringStatus{
		AgentID:     a.AgentID(),
		DisplayName: a.DisplayName(),
		ConfigPath:  p,
		HasBackup:   hasOriginalBackup(p),
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		_, dirErr := os.Stat(filepath.Dir(p))
		st.Installed = dirErr == nil
		return st
	}
	st.Installed = true
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		if provs, ok := obj["providers"].(map[string]any); ok {
			if _, ok := provs["mtsec_link"]; ok {
				st.Wired = true
			}
		}
		st.ActiveModel, _ = obj["default_model"].(string)
	}
	return st
}

func (a *dshAdapter) Wire(home, gatewayURL, apiKey, model string) error {
	return a.WireWithCatalog(home, gatewayURL, apiKey, model, nil)
}

func (a *dshAdapter) WireWithCatalog(home, gatewayURL, apiKey, model string, groups []seams.AgentModelGroup) error {
	p := a.configPath(home)
	if err := backupOriginalIfAbsent(p); err != nil {
		return err
	}
	obj := readJSONMapOrEmpty(p)
	provs, _ := obj["providers"].(map[string]any)
	if provs == nil {
		provs = make(map[string]any)
	}
	var modelIDs []string
	seen := map[string]bool{}
	for _, g := range groups {
		for _, m := range g.Models {
			if !seen[m.ID] {
				seen[m.ID] = true
				modelIDs = append(modelIDs, m.ID)
			}
		}
	}
	entry := map[string]any{
		"base_url": strings.TrimRight(gatewayURL, "/") + "/v1",
		"api_key":  apiKey,
		"protocol": "openai",
	}
	if len(modelIDs) > 0 {
		entry["models"] = modelIDs
	}
	provs["mtsec_link"] = entry
	obj["providers"] = provs
	if model != "" {
		obj["default_model"] = "mtsec_link/" + model
	} else if len(modelIDs) > 0 {
		obj["default_model"] = "mtsec_link/" + modelIDs[0]
	}
	return writeJSONAtomic(p, obj)
}

func (a *dshAdapter) Disconnect(home string) error {
	p := a.configPath(home)
	if hasOriginalBackup(p) {
		return restoreFromBackup(p)
	}
	obj := readJSONMapOrEmpty(p)
	if len(obj) == 0 {
		return nil
	}
	if provs, ok := obj["providers"].(map[string]any); ok {
		delete(provs, "mtsec_link")
		if len(provs) == 0 {
			delete(obj, "providers")
		}
	}
	if m, _ := obj["default_model"].(string); strings.HasPrefix(m, "mtsec_link/") {
		delete(obj, "default_model")
	}
	if len(obj) == 0 {
		_ = os.Remove(p)
		return nil
	}
	return writeJSONAtomic(p, obj)
}

// --- OpenCode (~/.config/opencode/opencode.json) ---
type openCodeAdapter struct{}

func (a *openCodeAdapter) AgentID() string     { return "opencode" }
func (a *openCodeAdapter) DisplayName() string { return "OpenCode" }

func (a *openCodeAdapter) configPath(home string) string {
	return filepath.Join(home, ".config", "opencode", "opencode.json")
}

func (a *openCodeAdapter) Detect(home string) seams.AgentWiringStatus {
	p := a.configPath(home)
	st := seams.AgentWiringStatus{
		AgentID:     a.AgentID(),
		DisplayName: a.DisplayName(),
		ConfigPath:  p,
		HasBackup:   hasOriginalBackup(p),
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		_, dirErr := os.Stat(filepath.Dir(p))
		st.Installed = dirErr == nil
		return st
	}
	st.Installed = true
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		// Check OpenCode v2 `providers` first, plus legacy v1 `provider`.
		for _, field := range []string{"providers", "provider"} {
			if prov, ok := obj[field].(map[string]any); ok {
				for k := range prov {
					if k == "mtsec_link" || strings.HasPrefix(k, "owlay_") {
						st.Wired = true
						break
					}
				}
			}
		}
		switch m := obj["model"].(type) {
		case string:
			st.ActiveModel = m
		case map[string]any:
			pid, _ := m["providerID"].(string)
			mid, _ := m["model"].(string)
			if pid != "" && mid != "" {
				st.ActiveModel = pid + "/" + mid
			} else {
				st.ActiveModel = mid
			}
		}
	}
	return st
}

func (a *openCodeAdapter) Wire(home, gatewayURL, apiKey, model string) error {
	return a.WireWithCatalog(home, gatewayURL, apiKey, model, nil)
}

// WireWithCatalog writes native OpenCode v2 `providers` entries grouped by provider/source
// (e.g. `owlay_workbuddy` -> "OwlayAI · WorkBuddy"), using `@opencode/ai/providers/openai-compatible`
// and explicit `models` metadata so OpenCode's model picker renders grouped sections & free badges!
func (a *openCodeAdapter) WireWithCatalog(home, gatewayURL, apiKey, model string, groups []seams.AgentModelGroup) error {
	p := a.configPath(home)
	if err := backupOriginalIfAbsent(p); err != nil {
		return err
	}
	obj := readJSONMapOrEmpty(p)

	// Migrate any non-OwlayAI entries from legacy v1 `provider` into v2 `providers`, then remove legacy `provider`
	// so OpenCode v2's strict schema (`additionalProperties: false`) accepts opencode.json cleanly.
	provs, _ := obj["providers"].(map[string]any)
	if provs == nil {
		provs = make(map[string]any)
	}
	if legacyProv, ok := obj["provider"].(map[string]any); ok {
		for k, v := range legacyProv {
			if k == "mtsec_link" || strings.HasPrefix(k, "owlay_") {
				continue
			}
			if _, exists := provs[k]; !exists {
				provs[k] = v
			}
		}
		delete(obj, "provider")
	}
	// Strip previously managed OwlayAI / mtsec_link provider groups before writing the latest catalog.
	for k := range provs {
		if k == "mtsec_link" || strings.HasPrefix(k, "owlay_") {
			delete(provs, k)
		}
	}

	baseURL := strings.TrimRight(gatewayURL, "/") + "/v1"
	if len(groups) == 0 {
		fallbackModel := strings.TrimSpace(model)
		if fallbackModel == "" {
			fallbackModel = "claude-sonnet-4-6"
		}
		groups = []seams.AgentModelGroup{{
			ID:   "owlay_link",
			Name: "OwlayAI Link",
			Models: []seams.AgentModelEntry{{
				ID:           fallbackModel,
				Name:         fallbackModel,
				ContextLimit: 200_000,
				OutputLimit:  32_768,
				SupportsImg:  true,
			}},
		}}
	}

	selectedModelRef := ""
	firstModelRef := ""
	reqModel := strings.TrimSpace(model)
	if _, after, hasSlash := strings.Cut(reqModel, "/"); hasSlash {
		reqModel = after
	}

	for _, grp := range groups {
		if len(grp.Models) == 0 {
			continue
		}
		gid := strings.TrimSpace(grp.ID)
		if gid == "" {
			gid = "owlay_link"
		}
		if !strings.HasPrefix(gid, "owlay_") {
			gid = "owlay_" + gid
		}
		gname := strings.TrimSpace(grp.Name)
		if gname == "" {
			gname = "OwlayAI Link"
		}

		modelsMap := make(map[string]any, len(grp.Models))
		for _, m := range grp.Models {
			mID := strings.TrimSpace(m.ID)
			if mID == "" {
				continue
			}
			dispName := strings.TrimSpace(m.Name)
			if dispName == "" {
				dispName = mID
			}
			ctxLim := m.ContextLimit
			if ctxLim <= 0 {
				ctxLim = 128_000
			}
			outLim := m.OutputLimit
			if outLim <= 0 {
				outLim = 16_384
			}
			inputs := []string{"text"}
			if m.SupportsImg {
				inputs = []string{"text", "image"}
			}
			mObj := map[string]any{
				"modelID": mID,
				"name":    dispName,
				"capabilities": map[string]any{
					"tools":  true,
					"input":  inputs,
					"output": []string{"text"},
				},
				"limit": map[string]any{
					"context": ctxLim,
					"output":  outLim,
				},
			}
			if m.Free {
				mObj["cost"] = map[string]any{
					"input":  0,
					"output": 0,
				}
			}
			modelsMap[mID] = mObj

			ref := gid + "/" + mID
			if firstModelRef == "" {
				firstModelRef = ref
			}
			if reqModel != "" && mID == reqModel && selectedModelRef == "" {
				selectedModelRef = ref
			}
		}

		if len(modelsMap) == 0 {
			continue
		}
		provs[gid] = map[string]any{
			"name":    gname,
			"package": "@opencode/ai/providers/openai-compatible",
			"settings": map[string]any{
				"baseURL": baseURL,
				"apiKey":  apiKey,
			},
			"headers": map[string]any{
				"X-Owlay-Client":         "OpenCode",
				"X-Owlay-Provider-Group": gid,
			},
			"models": modelsMap,
		}
	}

	obj["providers"] = provs
	finalModelRef := ""
	if selectedModelRef != "" {
		finalModelRef = selectedModelRef
		obj["model"] = selectedModelRef
	} else if firstModelRef != "" {
		finalModelRef = firstModelRef
		obj["model"] = firstModelRef
	}
	if err := writeJSONAtomic(p, obj); err != nil {
		return err
	}
	// Automatically enable visibility ("show") for all OwlayAI models inside OpenCode Desktop's drafts.sqlite
	// so every model shows up enabled immediately without requiring manual toggles in "管理模型"!
	_ = syncOpenCodeDesktopVisibility(openCodeDesktopDraftsDBPath(home), groups, finalModelRef)
	return nil
}

func (a *openCodeAdapter) Disconnect(home string) error {
	_ = restoreOpenCodeDesktopVisibility(openCodeDesktopDraftsDBPath(home))
	p := a.configPath(home)
	if hasOriginalBackup(p) {
		return restoreFromBackup(p)
	}
	obj := readJSONMapOrEmpty(p)
	if len(obj) == 0 {
		return nil
	}
	for _, field := range []string{"providers", "provider"} {
		if prov, ok := obj[field].(map[string]any); ok {
			for k := range prov {
				if k == "mtsec_link" || strings.HasPrefix(k, "owlay_") {
					delete(prov, k)
				}
			}
			if len(prov) == 0 {
				delete(obj, field)
			}
		}
	}
	if m, ok := obj["model"].(string); ok && (strings.HasPrefix(m, "mtsec_link/") || strings.HasPrefix(m, "owlay_")) {
		delete(obj, "model")
	}
	if len(obj) == 0 {
		_ = os.Remove(p)
		return nil
	}
	return writeJSONAtomic(p, obj)
}

// --- Grok Build / Grok CLI (~/.grok/config.toml & ~/.grok/user-settings.json) ---
type grokBuildAdapter struct{}

func (a *grokBuildAdapter) AgentID() string     { return "grok" }
func (a *grokBuildAdapter) DisplayName() string { return "Grok Build (Grok)" }

func (a *grokBuildAdapter) configPath(home string) string {
	return filepath.Join(home, ".grok", "config.toml")
}

func (a *grokBuildAdapter) userSettingsPath(home string) string {
	return filepath.Join(home, ".grok", "user-settings.json")
}

func (a *grokBuildAdapter) Detect(home string) seams.AgentWiringStatus {
	p := a.configPath(home)
	st := seams.AgentWiringStatus{
		AgentID:     a.AgentID(),
		DisplayName: a.DisplayName(),
		ConfigPath:  p,
		HasBackup:   hasOriginalBackup(p) || hasOriginalBackup(a.userSettingsPath(home)),
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		_, dirErr := os.Stat(filepath.Dir(p))
		st.Installed = dirErr == nil
		return st
	}
	st.Installed = true
	content := string(raw)
	st.Wired = strings.Contains(content, "# BEGIN MTSEC-LINK")
	// Extract the default model slug or active model from managed block.
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		tr := strings.TrimSpace(line)
		if strings.HasPrefix(tr, "default =") {
			st.ActiveModel = strings.Trim(strings.TrimSpace(strings.TrimPrefix(tr, "default =")), `"'`)
			break
		}
	}
	return st
}

func (a *grokBuildAdapter) Wire(home, gatewayURL, apiKey, model string) error {
	return a.WireWithCatalog(home, gatewayURL, apiKey, model, nil)
}

// WireWithCatalog writes OwlayAI Link's full grouped model catalog into Grok Build's `~/.grok/config.toml`
// (using official `[models] default = ...` + `[model.<key>]` entries) AND mirrors settings into
// `~/.grok/user-settings.json` for community Grok CLI clients.
func (a *grokBuildAdapter) WireWithCatalog(home, gatewayURL, apiKey, model string, groups []seams.AgentModelGroup) error {
	p := a.configPath(home)
	if err := backupOriginalIfAbsent(p); err != nil {
		return err
	}
	existing, _ := os.ReadFile(p)
	cleaned := strings.TrimSpace(stripManagedBlock(strings.ReplaceAll(string(existing), "\r\n", "\n"), "# BEGIN MTSEC-LINK", "# END MTSEC-LINK"))

	baseURL := strings.TrimRight(gatewayURL, "/") + "/v1"
	if strings.TrimSpace(apiKey) == "" {
		apiKey = "mtsec-local-link"
	}
	if len(groups) == 0 {
		m := strings.TrimSpace(model)
		if m == "" {
			m = "deepseek-v4-pro"
		}
		groups = []seams.AgentModelGroup{{
			ID:   "owlay_link",
			Name: "OwlayAI Link",
			Models: []seams.AgentModelEntry{{
				ID:   m,
				Name: m,
			}},
		}}
	}

	reqModel := strings.TrimSpace(model)
	if _, after, hasSlash := strings.Cut(reqModel, "/"); hasSlash {
		reqModel = after
	}

	var tables []string
	var flatModelIDs []string
	defaultKey := ""
	firstKey := ""
	firstModelID := ""
	usedKeys := map[string]bool{}

	for _, g := range groups {
		shortGroup := strings.TrimPrefix(strings.TrimSpace(g.Name), "OwlayAI · ")
		if shortGroup == "" {
			shortGroup = "OwlayAI"
		}
		for _, m := range g.Models {
			if m.ID == "" {
				continue
			}
			key := grokSafeKey(g.ID + "_" + m.ID)
			if usedKeys[key] {
				continue
			}
			usedKeys[key] = true
			disp := m.Name
			if disp == "" {
				disp = m.ID
			}
			if m.Free {
				disp += " (免费)"
			}
			tables = append(tables, fmt.Sprintf(
				"[model.%s]\nmodel = %q\nbase_url = %q\nname = %q\nenv_key = \"MTSEC_LINK_API_KEY\"\napi_backend = \"chat_completions\"",
				key, m.ID, baseURL, fmt.Sprintf("[%s] %s", shortGroup, disp),
			))
			flatModelIDs = append(flatModelIDs, m.ID)
			if firstKey == "" {
				firstKey = key
				firstModelID = m.ID
			}
			if reqModel != "" && m.ID == reqModel && defaultKey == "" {
				defaultKey = key
			}
		}
	}
	if defaultKey == "" {
		defaultKey = firstKey
	}

	var block strings.Builder
	block.WriteString("# BEGIN MTSEC-LINK\n")
	if defaultKey != "" {
		fmt.Fprintf(&block, "[models]\ndefault = %q\n\n", defaultKey)
	}
	block.WriteString(strings.Join(tables, "\n\n"))
	block.WriteString("\n# END MTSEC-LINK\n")

	// Comment out any existing top-level `[models]` section outside our managed block to avoid duplicate TOML tables.
	if cleaned != "" {
		cleaned = commentOutTomlSection(cleaned, "[models]")
	}
	final := block.String()
	if cleaned != "" {
		final = strings.TrimSpace(cleaned) + "\n\n" + final
	}
	if err := writeFileAtomic(p, []byte(final)); err != nil {
		return err
	}

	// Mirror into ~/.grok/user-settings.json for community Grok CLI compatibility.
	usPath := a.userSettingsPath(home)
	_ = backupOriginalIfAbsent(usPath)
	usObj := readJSONMapOrEmpty(usPath)
	usObj["baseURL"] = baseURL
	usObj["apiKey"] = apiKey
	chosenModel := reqModel
	if chosenModel == "" {
		chosenModel = firstModelID
	}
	if chosenModel != "" {
		usObj["defaultModel"] = chosenModel
		usObj["model"] = chosenModel
	}
	if len(flatModelIDs) > 0 {
		usObj["models"] = flatModelIDs
	}
	_ = writeJSONAtomic(usPath, usObj)
	return nil
}

func (a *grokBuildAdapter) Disconnect(home string) error {
	usPath := a.userSettingsPath(home)
	if hasOriginalBackup(usPath) {
		_ = restoreFromBackup(usPath)
	}
	p := a.configPath(home)
	if hasOriginalBackup(p) {
		return restoreFromBackup(p)
	}
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	restored := strings.TrimSpace(stripManagedBlock(strings.ReplaceAll(string(raw), "\r\n", "\n"), "# BEGIN MTSEC-LINK", "# END MTSEC-LINK"))
	if restored == "" {
		return os.Remove(p)
	}
	return writeFileAtomic(p, []byte(restored+"\n"))
}

func grokSafeKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-_")
	if out == "" {
		return "owlay-default"
	}
	return out
}

func commentOutTomlSection(content, header string) string {
	lines := strings.Split(content, "\n")
	inTarget := false
	for i, ln := range lines {
		tr := strings.TrimSpace(ln)
		if strings.HasPrefix(tr, "[") {
			inTarget = tr == header
		}
		if inTarget && !strings.HasPrefix(tr, "#") {
			lines[i] = "# mtsec-orig: " + ln
		}
	}
	return strings.Join(lines, "\n")
}

// --- Surgical atomic file helpers ---
func backupPath(target string) string       { return target + ".mtsec-backup" }
func absentMarkerPath(target string) string { return target + ".mtsec-absent" }

func hasOriginalBackup(target string) bool {
	if _, err := os.Stat(backupPath(target)); err == nil {
		return true
	}
	if _, err := os.Stat(absentMarkerPath(target)); err == nil {
		return true
	}
	return false
}

// backupOriginalIfAbsent captures the exact pre-OwlayAI state of `target` before our very first edit.
// If `target` existed, its exact bytes are saved to `.mtsec-backup`; if it did not exist yet,
// `.mtsec-absent` is recorded so Disconnect can cleanly remove the newly created file.
func backupOriginalIfAbsent(target string) error {
	if hasOriginalBackup(target) {
		return nil
	}
	bp := backupPath(target)
	raw, err := os.ReadFile(target)
	if os.IsNotExist(err) {
		ap := absentMarkerPath(target)
		if err := os.MkdirAll(filepath.Dir(ap), 0o755); err != nil {
			return err
		}
		return os.WriteFile(ap, []byte("absent\n"), 0o600)
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(bp), 0o755); err != nil {
		return err
	}
	return os.WriteFile(bp, raw, 0o600)
}

func restoreFromBackup(target string) error {
	bp := backupPath(target)
	raw, err := os.ReadFile(bp)
	if err == nil {
		if err := writeFileAtomic(target, raw); err != nil {
			return err
		}
		return os.Remove(bp)
	}
	if !os.IsNotExist(err) {
		return err
	}
	ap := absentMarkerPath(target)
	if _, statErr := os.Stat(ap); statErr == nil {
		if rmErr := os.Remove(target); rmErr != nil && !os.IsNotExist(rmErr) {
			return rmErr
		}
		return os.Remove(ap)
	}
	if rmErr := os.Remove(target); rmErr != nil && !os.IsNotExist(rmErr) {
		return rmErr
	}
	return nil
}

func readJSONMapOrEmpty(p string) map[string]any {
	obj := make(map[string]any)
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &obj)
	}
	return obj
}

func writeJSONAtomic(p string, obj map[string]any) error {
	raw, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeFileAtomic(p, raw)
}

func writeFileAtomic(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func stripManagedBlock(content, begin, end string) string {
	start := strings.Index(content, begin)
	if start < 0 {
		return content
	}
	finish := strings.Index(content[start:], end)
	if finish < 0 {
		return content
	}
	endIdx := start + finish + len(end)
	return strings.TrimSpace(content[:start]) + "\n" + strings.TrimSpace(content[endIdx:])
}
