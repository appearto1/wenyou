//go:build windows

package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// LaunchClientProfile launches an official client using strictly documented profile isolation flags:
//   - codex:       CODEX_HOME=<profileDir> (official Codex CLI env var for independent login profiles)
//   - antigravity: Antigravity.exe --user-data-dir <profileDir> (standard Chromium/Electron data isolation)
//   - cursor:      Cursor.exe --user-data-dir <profileDir>
//
// This never touches private OS keychains, never reads/modifies another profile's tokens, and never bypasses quotas.
func LaunchClientProfile(clientType, profileName, profileDir, workDir, dataDir string) (LaunchResult, error) {
	clientType = strings.ToLower(strings.TrimSpace(clientType))
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return LaunchResult{}, fmt.Errorf("创建隔离配置目录失败：%w", err)
	}
	wd := resolveWorkDir(workDir)
	bin := DetectOfficialClientExe(clientType)
	if bin == "" {
		return LaunchResult{}, fmt.Errorf("未在本机检测到 %s 可执行程序", clientType)
	}

	if clientType == "codex" {
		scriptDir := filepath.Join(resolveDataDir(dataDir), "launchers")
		if err := os.MkdirAll(scriptDir, 0o700); err != nil {
			return LaunchResult{}, err
		}
		safeID := filepath.Base(profileDir)
		scriptPath := filepath.Join(scriptDir, "profile-codex-"+safeID+".ps1")
		lines := []string{
			"[Console]::InputEncoding = [System.Text.Encoding]::UTF8",
			"[Console]::OutputEncoding = [System.Text.Encoding]::UTF8",
			fmt.Sprintf("$Host.UI.RawUI.WindowTitle = 'Codex Profile - %s'", escapePSSingle(profileName)),
			fmt.Sprintf("$env:CODEX_HOME = '%s'", escapePSSingle(profileDir)),
			fmt.Sprintf("$env:PATH = '%s;' + $env:PATH", escapePSSingle(filepath.Dir(bin))),
			fmt.Sprintf("Set-Location -LiteralPath '%s'", escapePSSingle(wd)),
			"Write-Host ''",
			fmt.Sprintf("Write-Host '  [Codex 独立配置 Profile] %s' -ForegroundColor Green", escapePSSingle(profileName)),
			fmt.Sprintf("Write-Host '  [CODEX_HOME] %s' -ForegroundColor Cyan", escapePSSingle(profileDir)),
			"Write-Host '  提示：首次使用该独立配置时，如未登录请先执行 codex login 完成官方登录。' -ForegroundColor DarkGray",
			"Write-Host ''",
			fmt.Sprintf("& '%s'", escapePSSingle(bin)),
		}
		body := "\uFEFF" + strings.Join(lines, "\r\n") + "\r\n"
		if err := os.WriteFile(scriptPath, []byte(body), 0o600); err != nil {
			return LaunchResult{}, err
		}
		psArgs := []string{"-NoLogo", "-NoExit", "-ExecutionPolicy", "Bypass", "-File", scriptPath}
		if wt, err := exec.LookPath("wt.exe"); err == nil && wt != "" {
			wtArgs := append([]string{"-d", wd, "--title", "Codex · " + profileName, "powershell.exe"}, psArgs...)
			if err := exec.Command(wt, wtArgs...).Start(); err == nil {
				return LaunchResult{Terminal: "Windows Terminal (CODEX_HOME)", Command: bin, WorkDir: wd, FoundBin: true, Launched: LaunchModeCLI, Script: scriptPath}, nil
			}
		}
		cmd := exec.Command("powershell.exe", psArgs...)
		cmd.Dir = wd
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
		if err := cmd.Start(); err != nil {
			return LaunchResult{}, err
		}
		return LaunchResult{Terminal: "PowerShell (CODEX_HOME)", Command: bin, WorkDir: wd, FoundBin: true, Launched: LaunchModeCLI, Script: scriptPath}, nil
	}

	// Standard Electron/Chromium --user-data-dir isolation (Antigravity Desktop / Cursor Desktop)
	cmd := exec.Command(bin, "--user-data-dir", profileDir)
	cmd.Dir = wd
	if err := cmd.Start(); err != nil {
		return LaunchResult{}, fmt.Errorf("启动 %s 独立 Profile 失败：%w", clientType, err)
	}
	return LaunchResult{
		Terminal: filepath.Base(bin) + " (--user-data-dir)",
		Command:  bin,
		WorkDir:  wd,
		FoundBin: true,
		Launched: LaunchModeDesktop,
	}, nil
}
