package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// LaunchMode chooses whether to launch the Desktop GUI client or the terminal CLI.
type LaunchMode string

const (
	LaunchModeAuto    LaunchMode = ""
	LaunchModeDesktop LaunchMode = "desktop"
	LaunchModeCLI     LaunchMode = "cli"
)

// AgentSpec describes a Coding Agent / AI Desktop Client that OwlayAI Link can configure and directly launch.
type AgentSpec struct {
	ID              string
	DisplayName     string
	BinaryNames     []string
	InstallHint     string
	DefaultModel    string
	Protocol        string
	SupportsDesktop bool
	SupportsCLI     bool
}

// DetectedCLI reports both CLI binary and Desktop GUI client availability on the local machine.
type DetectedCLI struct {
	Spec          AgentSpec
	Found         bool   // true if either Desktop or CLI was found
	BinPath       string // primary path (CLI or Desktop)
	IsGUI         bool   // true when primary path is Desktop-only
	Available     bool
	CLIFound      bool
	CLIPath       string
	DesktopFound  bool
	DesktopTarget string // .exe path, .lnk path, or MSIX AUMID (e.g. OpenAI.Codex_2p2nqsd0c76g0!App)
	DesktopKind   string // "exe" | "lnk" | "msix"
	DesktopLabel  string // short label e.g. "Codex Desktop", "Claude Desktop", "OpenCode.exe"
}

// LaunchRequest configures one direct launch of a Desktop Client or CLI wired to OwlayAI Link.
type LaunchRequest struct {
	AgentID    string
	Mode       LaunchMode // "desktop" | "cli" | "" (auto)
	CustomPath string     // optional user-specified .exe / .lnk / CLI binary path
	GatewayURL string     // e.g. http://127.0.0.1:3425
	APIKey     string     // e.g. mtsec-local-link
	Model      string
	WorkDir    string
	DataDir    string // optional dir for generated launcher scripts (defaults to ~/.mtsec-link)
}

// LaunchResult summarizes the launched session.
type LaunchResult struct {
	Terminal string
	Command  string
	WorkDir  string
	FoundBin bool
	Launched LaunchMode
	Script   string
}

var BuiltinSpecs = []AgentSpec{
	{
		ID:              "codex",
		DisplayName:     "OpenAI Codex",
		BinaryNames:     []string{"codex", "codex.cmd", "codex.exe"},
		InstallHint:     "npm install -g @openai/codex",
		DefaultModel:    "gpt-5.4",
		Protocol:        "OpenAI Responses",
		SupportsDesktop: true,
		SupportsCLI:     true,
	},
	{
		ID:              "claude-code",
		DisplayName:     "Claude (Desktop / Code)",
		BinaryNames:     []string{"claude", "claude.cmd", "claude.exe"},
		InstallHint:     "npm install -g @anthropic-ai/claude-code",
		DefaultModel:    "claude-sonnet-4-6",
		Protocol:        "Anthropic Messages",
		SupportsDesktop: true,
		SupportsCLI:     true,
	},
	{
		ID:              "opencode",
		DisplayName:     "OpenCode",
		BinaryNames:     []string{"opencode", "opencode.cmd", "opencode.exe", "opencode-cli.exe"},
		InstallHint:     "npm install -g opencode-ai",
		DefaultModel:    "deepseek-v4-pro",
		Protocol:        "Multi-Protocol",
		SupportsDesktop: true,
		SupportsCLI:     true,
	},
	{
		ID:              "grok",
		DisplayName:     "Grok Build (Grok)",
		BinaryNames:     []string{"grok", "grok.cmd", "grok.exe", "grok-build", "grok-build.exe", "gork", "gork.exe"},
		InstallHint:     "npm install -g @xai-official/grok-cli  或前往 grok.com 下载 Grok Build 客户端",
		DefaultModel:    "deepseek-v4-pro",
		Protocol:        "OpenAI Chat",
		SupportsDesktop: true,
		SupportsCLI:     true,
	},
	{
		ID:              "dsh",
		DisplayName:     "DeepSeek Harness (DSH)",
		BinaryNames:     []string{"dsh", "dsh.cmd", "dsh.exe"},
		InstallHint:     "npm install -g @deepseek/dsh",
		DefaultModel:    "deepseek-v4",
		Protocol:        "OpenAI Chat",
		SupportsDesktop: false,
		SupportsCLI:     true,
	},
}

func SpecByID(id string) (AgentSpec, bool) {
	for _, s := range BuiltinSpecs {
		if s.ID == id {
			return s, true
		}
	}
	return AgentSpec{}, false
}

// DetectAll probes PATH, developer package managers, Windows MSIX apps, IDE extensions,
// and desktop installs for BOTH Desktop Clients and CLIs.
func DetectAll() map[string]DetectedCLI {
	return DetectAllWithCustom(nil)
}

// DetectAllWithCustom merges user-configured custom binary/client paths with auto-detected apps.
func DetectAllWithCustom(customPaths map[string]string) map[string]DetectedCLI {
	out := make(map[string]DetectedCLI, len(BuiltinSpecs))
	for _, spec := range BuiltinSpecs {
		cliPath := findCLIForAgent(spec)
		deskTarget, deskKind, deskLabel := findDesktopForAgent(spec)

		if customPaths != nil {
			if p := strings.TrimSpace(customPaths[spec.ID]); p != "" {
				if info, err := os.Stat(p); err == nil && !info.IsDir() {
					low := strings.ToLower(p)
					if strings.HasSuffix(low, ".lnk") {
						deskTarget, deskKind, deskLabel = p, "lnk", strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
					} else if isLikelyDesktopExe(spec.ID, p) || !spec.SupportsCLI {
						deskTarget, deskKind, deskLabel = p, "exe", filepath.Base(p)
					} else {
						cliPath = p
						// Also allow custom exe to be launched as desktop client if no desktop client was auto-detected.
						if deskTarget == "" && spec.SupportsDesktop {
							deskTarget, deskKind, deskLabel = p, "exe", filepath.Base(p)
						}
					}
				}
			}
		}

		primary := cliPath
		isGUI := false
		if primary == "" && deskTarget != "" {
			primary = deskTarget
			isGUI = true
		}
		found := cliPath != "" || deskTarget != ""

		out[spec.ID] = DetectedCLI{
			Spec:          spec,
			Found:         found,
			BinPath:       primary,
			IsGUI:         isGUI,
			Available:     found,
			CLIFound:      cliPath != "",
			CLIPath:       cliPath,
			DesktopFound:  deskTarget != "",
			DesktopTarget: deskTarget,
			DesktopKind:   deskKind,
			DesktopLabel:  deskLabel,
		}
	}
	return out
}

func isLikelyDesktopExe(agentID, path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if strings.Contains(base, "cli") {
		return false
	}
	switch agentID {
	case "opencode":
		return base == "opencode.exe"
	case "codex":
		return base == "chatgpt.exe" || strings.Contains(base, "desktop")
	case "claude-code":
		return base == "claude.exe" && !strings.Contains(strings.ToLower(path), "native-binary")
	case "grok":
		return strings.Contains(strings.ToLower(path), "programs") || strings.Contains(strings.ToLower(path), "program files")
	}
	return false
}

func findCLIForAgent(spec AgentSpec) string {
	home, _ := os.UserHomeDir()
	localAppData := os.Getenv("LOCALAPPDATA")
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}

	// For Codex, prefer the newest WindowsApps package (matches latest Codex Desktop config schema)
	// or CODEX_CLI_PATH recorded in ~/.codex/config.toml.
	if spec.ID == "codex" && runtime.GOOS == "windows" {
		if p := firstNewestFile([]string{
			filepath.Join(programFiles, "WindowsApps", "OpenAI.Codex_*", "app", "resources", "codex.exe"),
		}); p != "" {
			return p
		}
		if home != "" {
			if p := readCodexCLIPathFromConfig(home); p != "" {
				return p
			}
		}
	}

	if p := findBinary(spec.BinaryNames); p != "" {
		return p
	}
	if runtime.GOOS != "windows" {
		return ""
	}

	var cliGlobs []string
	switch spec.ID {
	case "codex":
		if home != "" {
			cliGlobs = append(cliGlobs,
				filepath.Join(home, ".cursor", "extensions", "openai.chatgpt-*", "bin", "windows-x86_64", "codex.exe"),
				filepath.Join(home, ".vscode", "extensions", "openai.chatgpt-*", "bin", "windows-x86_64", "codex.exe"),
				filepath.Join(home, ".codex", "bin", "codex.exe"),
			)
		}
		if localAppData != "" {
			cliGlobs = append(cliGlobs,
				filepath.Join(localAppData, "Programs", "OpenAI Codex", "resources", "codex.exe"),
				filepath.Join(localAppData, "Packages", "OpenAI.Codex_*", "LocalCache", "Local", "OpenAI", "Codex", "bin", "codex.exe"),
			)
		}
	case "claude-code":
		if home != "" {
			cliGlobs = append(cliGlobs,
				filepath.Join(home, ".cursor", "extensions", "anthropic.claude-code-*", "resources", "native-binary", "claude.exe"),
				filepath.Join(home, ".vscode", "extensions", "anthropic.claude-code-*", "resources", "native-binary", "claude.exe"),
				filepath.Join(home, ".claude", "local", "claude.exe"),
			)
		}
		if localAppData != "" {
			cliGlobs = append(cliGlobs,
				filepath.Join(localAppData, "Programs", "claude-code", "claude.exe"),
			)
		}
	case "opencode":
		if localAppData != "" {
			cliGlobs = append(cliGlobs,
				filepath.Join(localAppData, "Programs", "@opencodedesktop", "resources", "opencode-cli.exe"),
				filepath.Join(localAppData, "Programs", "OpenCode", "resources", "opencode-cli.exe"),
				filepath.Join(localAppData, "Programs", "opencode", "opencode-cli.exe"),
			)
		}
	case "grok":
		if home != "" {
			cliGlobs = append(cliGlobs,
				filepath.Join(home, ".grok", "bin", "grok.exe"),
				filepath.Join(home, ".grok", "bin", "grok-build.exe"),
				filepath.Join(home, ".gork", "bin", "gork.exe"),
			)
		}
		if localAppData != "" {
			cliGlobs = append(cliGlobs,
				filepath.Join(localAppData, "Programs", "Grok*", "resources", "grok*.exe"),
				filepath.Join(localAppData, "Programs", "grok*", "grok*.exe"),
			)
		}
	}
	return firstNewestFile(cliGlobs)
}

func findDesktopForAgent(spec AgentSpec) (target, kind, label string) {
	if !spec.SupportsDesktop || runtime.GOOS != "windows" {
		return "", "", ""
	}
	localAppData := os.Getenv("LOCALAPPDATA")
	appData := os.Getenv("APPDATA")
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}

	switch spec.ID {
	case "codex":
		if fam := findMSIXFamily(localAppData, "OpenAI.Codex_*"); fam != "" {
			return fam + "!App", "msix", "Codex Desktop"
		}
		if p := firstNewestFile([]string{
			filepath.Join(localAppData, "Programs", "OpenAI Codex", "Codex.exe"),
			filepath.Join(programFiles, "OpenAI Codex", "Codex.exe"),
		}); p != "" {
			return p, "exe", filepath.Base(p)
		}
	case "claude-code":
		if fam := findMSIXFamily(localAppData, "Claude_*"); fam != "" {
			return fam + "!Claude", "msix", "Claude Desktop"
		}
		if p := firstNewestFile([]string{
			filepath.Join(localAppData, "AnthropicClaude", "claude.exe"),
			filepath.Join(localAppData, "Programs", "Claude", "Claude.exe"),
		}); p != "" {
			return p, "exe", "Claude Desktop"
		}
	case "opencode":
		if p := firstNewestFile([]string{
			filepath.Join(localAppData, "Programs", "@opencodedesktop", "OpenCode.exe"),
			filepath.Join(localAppData, "Programs", "OpenCode", "OpenCode.exe"),
		}); p != "" {
			return p, "exe", filepath.Base(p)
		}
	case "grok":
		for _, pat := range []string{"*Grok*", "*xAI.Grok*", "*Gork*"} {
			if fam := findMSIXFamily(localAppData, pat); fam != "" {
				return fam + "!App", "msix", "Grok Desktop"
			}
		}
		if p := firstNewestFile([]string{
			filepath.Join(localAppData, "Programs", "Grok", "Grok.exe"),
			filepath.Join(localAppData, "Programs", "Grok Build", "Grok Build.exe"),
			filepath.Join(localAppData, "Programs", "grok-desktop", "Grok.exe"),
			filepath.Join(programFiles, "Grok", "Grok.exe"),
			filepath.Join(programFiles, "Grok Build", "Grok Build.exe"),
			filepath.Join(`D:\Program Files`, "Grok", "Grok.exe"),
			filepath.Join(`D:\Program Files`, "Grok Build", "Grok Build.exe"),
		}); p != "" {
			return p, "exe", filepath.Base(p)
		}
		if appData != "" {
			if lnk := firstNewestFile([]string{
				filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "*Grok*.lnk"),
				filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "*", "*Grok*.lnk"),
				filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "*Gork*.lnk"),
			}); lnk != "" {
				return lnk, "lnk", strings.TrimSuffix(filepath.Base(lnk), ".lnk")
			}
		}
	}
	return "", "", ""
}

func findMSIXFamily(localAppData, pattern string) string {
	if localAppData == "" {
		return ""
	}
	matches, err := filepath.Glob(filepath.Join(localAppData, "Packages", pattern))
	if err != nil || len(matches) == 0 {
		return ""
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i] > matches[j] })
	for _, m := range matches {
		if info, err := os.Stat(m); err == nil && info.IsDir() {
			base := filepath.Base(m)
			// Skip helper runtime packages like OpenAI.CodexPrimaryRuntime.*
			if strings.Contains(strings.ToLower(base), "primaryruntime") {
				continue
			}
			return base
		}
	}
	return ""
}

func firstNewestFile(patterns []string) string {
	for _, pat := range patterns {
		matches, err := filepath.Glob(pat)
		if err != nil || len(matches) == 0 {
			continue
		}
		// Sort descending so highest semver extension/package wins (e.g. 2.1.263 > 2.1.100).
		sort.Slice(matches, func(i, j int) bool {
			return matches[i] > matches[j]
		})
		for _, m := range matches {
			if info, err := os.Stat(m); err == nil && !info.IsDir() {
				return m
			}
		}
	}
	return ""
}

func readCodexCLIPathFromConfig(home string) string {
	raw, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "CODEX_CLI_PATH") {
			continue
		}
		_, val, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		cand := strings.TrimSpace(val)
		cand = strings.Trim(cand, `"'`)
		cand = strings.ReplaceAll(cand, `\\`, `\`)
		if cand != "" {
			if info, statErr := os.Stat(cand); statErr == nil && !info.IsDir() {
				return cand
			}
		}
	}
	return ""
}

func findBinary(names []string) string {
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil && p != "" {
			return p
		}
	}
	// Check common developer CLI install directories not always inherited by GUI apps on Windows/macOS.
	home, _ := os.UserHomeDir()
	var dirs []string
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			dirs = append(dirs, filepath.Join(appData, "npm"))
		}
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			dirs = append(dirs,
				filepath.Join(localAppData, "pnpm"),
				filepath.Join(localAppData, "Volta", "bin"),
				filepath.Join(localAppData, "fnm_multishells"),
			)
		}
		if home != "" {
			dirs = append(dirs,
				filepath.Join(home, ".bun", "bin"),
				filepath.Join(home, ".cargo", "bin"),
				filepath.Join(home, ".local", "bin"),
				filepath.Join(home, "scoop", "shims"),
			)
		}
		dirs = append(dirs, `C:\Program Files\nodejs`, `D:\Program Files\nodejs`)
	} else if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".npm-global", "bin"),
			"/usr/local/bin",
			"/opt/homebrew/bin",
		)
	}
	for _, dir := range dirs {
		for _, name := range names {
			cand := filepath.Join(dir, name)
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand
			}
		}
	}
	return ""
}

// BuildEnvMap builds the full set of OwlayAI Link gateway environment variables injected into launched agents.
func BuildEnvMap(req LaunchRequest, displayName string) map[string]string {
	gw := strings.TrimRight(strings.TrimSpace(req.GatewayURL), "/")
	if gw == "" {
		gw = "http://127.0.0.1:3425"
	}
	key := strings.TrimSpace(req.APIKey)
	if key == "" {
		key = "mtsec-local-link"
	}
	env := map[string]string{
		"OPENAI_BASE_URL":      gw + "/v1",
		"OPENAI_API_BASE":      gw + "/v1",
		"OPENAI_API_KEY":       key,
		"MTSEC_LINK_API_KEY":   key,
		"ANTHROPIC_BASE_URL":   gw,
		"ANTHROPIC_AUTH_TOKEN": key,
		"ANTHROPIC_API_KEY":    key,
		"GROK_BASE_URL":        gw + "/v1",
		"GROK_API_KEY":         key,
		"XAI_API_BASE":         gw + "/v1",
		"XAI_API_KEY":          key,
		"OWLAY_LINK_GATEWAY":   gw,
		"OWLAY_CLIENT_SOURCE":  displayName,
	}
	if m := strings.TrimSpace(req.Model); m != "" {
		env["ANTHROPIC_MODEL"] = m
		env["OPENAI_MODEL"] = m
		env["GROK_MODEL"] = m
		env["OWLAY_DEFAULT_MODEL"] = m
	}
	return env
}

func resolveWorkDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	return "."
}

func resolveDataDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".mtsec-link")
	}
	return os.TempDir()
}

func launchCommandForAgent(spec AgentSpec, binPath, model string) string {
	cmd := spec.BinaryNames[0]
	if binPath != "" {
		cmd = binPath
	}
	switch spec.ID {
	case "codex":
		// Force model_provider="mtsec_link" via -c in addition to ~/.codex/config.toml so Codex ALWAYS routes through OwlayAI Link!
		if model != "" {
			return fmt.Sprintf("& '%s' -c 'model_provider=\"mtsec_link\"' -m '%s'", escapePSSingle(cmd), escapePSSingle(model))
		}
		return fmt.Sprintf("& '%s' -c 'model_provider=\"mtsec_link\"'", escapePSSingle(cmd))
	case "claude-code":
		if model != "" {
			return fmt.Sprintf("& '%s' --model '%s'", escapePSSingle(cmd), escapePSSingle(model))
		}
		return fmt.Sprintf("& '%s'", escapePSSingle(cmd))
	default:
		return fmt.Sprintf("& '%s'", escapePSSingle(cmd))
	}
}

func escapePSSingle(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}
