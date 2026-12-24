//go:build windows

package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

const (
	createNewConsole = 0x00000010
	createNoWindow   = 0x08000000
)

// EnsureWindowsDesktopEnv persists MTSEC_LINK_API_KEY in Windows User Environment (HKCU\Environment)
// so MSIX Desktop apps (Codex Desktop, Claude Desktop, Grok Desktop) launched via Explorer
// always inherit the local gateway key automatically without blocking the UI thread.
func EnsureWindowsDesktopEnv(apiKey string) {
	if strings.TrimSpace(apiKey) == "" {
		apiKey = "mtsec-local-link"
	}
	if os.Getenv("MTSEC_LINK_API_KEY") == apiKey {
		return
	}
	go func() {
		cmd := exec.Command("setx.exe", "MTSEC_LINK_API_KEY", apiKey)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
		_ = cmd.Run()
	}()
}

// WriteWindowsLaunchScript generates a clean UTF-8-with-BOM PowerShell launcher script on disk.
// Using `-File <script.ps1>` avoids Windows Terminal (`wt.exe`) splitting command strings on `;`
// AND ensures PowerShell 5.1 renders Chinese prompts without mojibake!
func WriteWindowsLaunchScript(req LaunchRequest, spec AgentSpec, binPath, workDir string, isShellOnly bool) (string, string, error) {
	gw := strings.TrimRight(strings.TrimSpace(req.GatewayURL), "/")
	if gw == "" {
		gw = "http://127.0.0.1:3425"
	}
	envMap := BuildEnvMap(req, spec.DisplayName)

	var lines []string
	lines = append(lines,
		"[Console]::InputEncoding = [System.Text.Encoding]::UTF8",
		"[Console]::OutputEncoding = [System.Text.Encoding]::UTF8",
		fmt.Sprintf("$Host.UI.RawUI.WindowTitle = 'OwlayAI Link - %s'", escapePSSingle(spec.DisplayName)),
	)

	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		lines = append(lines, fmt.Sprintf("$env:%s = '%s'", k, escapePSSingle(envMap[k])))
	}

	if binPath != "" {
		binDir := filepath.Dir(binPath)
		lines = append(lines, fmt.Sprintf("$env:PATH = '%s;' + $env:PATH", escapePSSingle(binDir)))
	}

	lines = append(lines,
		fmt.Sprintf("Set-Location -LiteralPath '%s'", escapePSSingle(workDir)),
		"Write-Host ''",
		fmt.Sprintf("Write-Host '  [OwlayAI Link] 已自动接入本地微内核 API 网关 -> %s' -ForegroundColor Green", escapePSSingle(gw)),
		fmt.Sprintf("Write-Host '  [OwlayAI Link] 工作目录: %s | 默认模型: %s' -ForegroundColor Cyan", escapePSSingle(workDir), escapePSSingle(req.Model)),
	)

	launchedCmd := "powershell"
	if !isShellOnly {
		if binPath != "" {
			lines = append(lines,
				fmt.Sprintf("Write-Host '  [OwlayAI Link] 启动程序: %s' -ForegroundColor DarkGray", escapePSSingle(binPath)),
				"Write-Host ''",
				launchCommandForAgent(spec, binPath, strings.TrimSpace(req.Model)),
			)
			launchedCmd = binPath
		} else {
			lines = append(lines,
				"Write-Host ''",
				fmt.Sprintf("Write-Host '  未在本机检测到 %s CLI，请先安装或点击客户端的「指定程序」绑定路径（本终端环境变量已自动配置就绪）：' -ForegroundColor Yellow", escapePSSingle(spec.DisplayName)),
				fmt.Sprintf("Write-Host '    %s' -ForegroundColor White", escapePSSingle(spec.InstallHint)),
				"Write-Host ''",
			)
			launchedCmd = spec.InstallHint
		}
	} else {
		lines = append(lines, "Write-Host ''")
	}

	scriptDir := filepath.Join(resolveDataDir(req.DataDir), "launchers")
	if err := os.MkdirAll(scriptDir, 0o700); err != nil {
		return "", "", err
	}
	scriptPath := filepath.Join(scriptDir, "launch-"+spec.ID+".ps1")

	// Prefix UTF-8 BOM so Windows PowerShell 5.1 parses UTF-8 Chinese characters cleanly.
	body := "\uFEFF" + strings.Join(lines, "\r\n") + "\r\n"
	if err := os.WriteFile(scriptPath, []byte(body), 0o600); err != nil {
		return "", "", err
	}
	return scriptPath, launchedCmd, nil
}

// Launch spawns either the Desktop GUI client (MSIX App / .exe / .lnk) OR an interactive Windows Terminal / PowerShell
// CLI session, both pre-wired to OwlayAI Link's local API gateway!
func Launch(req LaunchRequest) (LaunchResult, error) {
	workDir := resolveWorkDir(req.WorkDir)

	var spec AgentSpec
	isShellOnly := req.AgentID == "" || req.AgentID == "terminal"
	if isShellOnly {
		spec = AgentSpec{ID: "terminal", DisplayName: "OwlayAI API 终端", SupportsCLI: true}
	} else {
		var ok bool
		spec, ok = SpecByID(req.AgentID)
		if !ok {
			return LaunchResult{}, fmt.Errorf("未知的 Agent 类型：%s", req.AgentID)
		}
	}

	var customMap map[string]string
	if strings.TrimSpace(req.CustomPath) != "" {
		customMap = map[string]string{spec.ID: strings.TrimSpace(req.CustomPath)}
	}
	var det DetectedCLI
	if !isShellOnly {
		det = DetectAllWithCustom(customMap)[spec.ID]
	}

	// Decide Desktop vs CLI mode cleanly.
	wantDesktop := false
	if !isShellOnly {
		switch req.Mode {
		case LaunchModeDesktop:
			wantDesktop = true
		case LaunchModeCLI:
			wantDesktop = false
		default:
			// Auto mode: prefer Desktop if desktop-only (or OpenCode Desktop), else CLI.
			wantDesktop = (!det.CLIFound && det.DesktopFound) || (spec.ID == "opencode" && det.DesktopFound)
		}
	}

	if wantDesktop {
		EnsureWindowsDesktopEnv(req.APIKey)
		if !det.DesktopFound || det.DesktopTarget == "" {
			return LaunchResult{}, fmt.Errorf("未检测到 %s 桌面客户端，请点击卡片上的「指定程序」选择本地 .exe / 快捷方式，或改用「拉起 CLI」", spec.DisplayName)
		}
		return launchDesktopWindows(req, spec, det, workDir)
	}

	// CLI / API Terminal Mode
	binPath := det.CLIPath
	scriptPath, launchedCmd, err := WriteWindowsLaunchScript(req, spec, binPath, workDir, isShellOnly)
	if err != nil {
		return LaunchResult{}, fmt.Errorf("写入启动脚本失败：%w", err)
	}

	psArgs := []string{"-NoLogo", "-NoExit", "-ExecutionPolicy", "Bypass", "-File", scriptPath}

	// Prefer Windows Terminal (wt.exe) with ZERO semicolons in arguments!
	if wt, err := exec.LookPath("wt.exe"); err == nil && wt != "" {
		wtArgs := append([]string{"-d", workDir, "--title", "OwlayAI Link - " + spec.DisplayName, "powershell.exe"}, psArgs...)
		cmd := exec.Command(wt, wtArgs...)
		if err := cmd.Start(); err == nil {
			return LaunchResult{
				Terminal: "Windows Terminal",
				Command:  launchedCmd,
				WorkDir:  workDir,
				FoundBin: binPath != "" || isShellOnly,
				Launched: LaunchModeCLI,
				Script:   scriptPath,
			}, nil
		}
	}

	// Fallback: standalone PowerShell window with CREATE_NEW_CONSOLE (required when caller is -H=windowsgui).
	psBin, err := exec.LookPath("powershell.exe")
	if err != nil {
		psBin = "powershell.exe"
	}
	cmd := exec.Command(psBin, psArgs...)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
	if err := cmd.Start(); err != nil {
		return LaunchResult{}, fmt.Errorf("拉起终端失败：%w", err)
	}
	return LaunchResult{
		Terminal: "PowerShell",
		Command:  launchedCmd,
		WorkDir:  workDir,
		FoundBin: binPath != "" || isShellOnly,
		Launched: LaunchModeCLI,
		Script:   scriptPath,
	}, nil
}

func launchDesktopWindows(req LaunchRequest, spec AgentSpec, det DetectedCLI, workDir string) (LaunchResult, error) {
	envMap := BuildEnvMap(req, spec.DisplayName)
	switch det.DesktopKind {
	case "msix":
		// Windows MSIX / Store desktop apps (Codex Desktop, Claude Desktop, Grok Desktop) launch cleanly via shell:AppsFolder.
		cmd := exec.Command("explorer.exe", "shell:AppsFolder\\"+det.DesktopTarget)
		if err := cmd.Start(); err != nil {
			return LaunchResult{}, fmt.Errorf("拉起 %s 客户端失败：%w", spec.DisplayName, err)
		}
		return LaunchResult{
			Terminal: det.DesktopLabel,
			Command:  "shell:AppsFolder\\" + det.DesktopTarget,
			WorkDir:  workDir,
			FoundBin: true,
			Launched: LaunchModeDesktop,
		}, nil
	case "lnk":
		cmd := exec.Command("cmd.exe", "/c", "start", "", det.DesktopTarget)
		cmd.Dir = workDir
		cmd.Env = mergeEnv(os.Environ(), envMap)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
		if err := cmd.Start(); err != nil {
			return LaunchResult{}, fmt.Errorf("拉起 %s 快捷方式失败：%w", spec.DisplayName, err)
		}
		return LaunchResult{
			Terminal: det.DesktopLabel,
			Command:  det.DesktopTarget,
			WorkDir:  workDir,
			FoundBin: true,
			Launched: LaunchModeDesktop,
		}, nil
	default:
		// Standard desktop .exe (OpenCode.exe, Grok.exe, custom .exe) — inherits full OwlayAI Link env vars directly!
		cmd := exec.Command(det.DesktopTarget)
		cmd.Dir = workDir
		cmd.Env = mergeEnv(os.Environ(), envMap)
		if err := cmd.Start(); err != nil {
			return LaunchResult{}, fmt.Errorf("拉起 %s 桌面客户端失败：%w", spec.DisplayName, err)
		}
		return LaunchResult{
			Terminal: det.DesktopLabel,
			Command:  det.DesktopTarget,
			WorkDir:  workDir,
			FoundBin: true,
			Launched: LaunchModeDesktop,
		}, nil
	}
}

func mergeEnv(base []string, overrides map[string]string) []string {
	idx := make(map[string]int, len(base))
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok {
			idx[strings.ToUpper(k)] = len(out)
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		entry := k + "=" + v
		if pos, exists := idx[strings.ToUpper(k)]; exists {
			out[pos] = entry
		} else {
			out = append(out, entry)
		}
	}
	return out
}
