//go:build !windows

package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// EnsureWindowsDesktopEnv is a no-op on non-Windows platforms.
func EnsureWindowsDesktopEnv(string) {}

// Launch spawns an interactive terminal pre-wired to the local OwlayAI Link gateway on macOS/Linux.
func Launch(req LaunchRequest) (LaunchResult, error) {
	workDir := resolveWorkDir(req.WorkDir)
	spec, ok := SpecByID(req.AgentID)
	isShellOnly := req.AgentID == "" || req.AgentID == "terminal" || !ok
	if isShellOnly {
		spec = AgentSpec{ID: "terminal", DisplayName: "OwlayAI API 终端"}
	}
	binPath := ""
	if !isShellOnly {
		binPath = findBinary(spec.BinaryNames)
	}
	envMap := BuildEnvMap(req, spec.DisplayName)
	var exports []string
	for k, v := range envMap {
		exports = append(exports, fmt.Sprintf("export %s=%q", k, v))
	}
	runCmd := "exec $SHELL"
	if !isShellOnly && binPath != "" {
		runCmd = fmt.Sprintf("%q", binPath)
		if req.Model != "" && (spec.ID == "codex" || spec.ID == "claude-code") {
			runCmd += fmt.Sprintf(" --model %q", req.Model)
		}
	}
	shellLine := fmt.Sprintf("cd %q && %s && %s", workDir, strings.Join(exports, " && "), runCmd)

	if runtime.GOOS == "darwin" {
		script := fmt.Sprintf(`tell application "Terminal" to do script %q`, shellLine)
		cmd := exec.Command("osascript", "-e", script)
		if err := cmd.Start(); err != nil {
			return LaunchResult{}, err
		}
		return LaunchResult{Terminal: "Terminal.app", Command: runCmd, WorkDir: workDir, FoundBin: binPath != "" || isShellOnly}, nil
	}

	cmd := exec.Command("sh", "-c", shellLine)
	cmd.Dir = workDir
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return LaunchResult{}, err
	}
	return LaunchResult{Terminal: "sh", Command: runCmd, WorkDir: workDir, FoundBin: binPath != "" || isShellOnly}, nil
}
