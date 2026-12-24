//go:build !windows

package launcher

import (
	"fmt"
	"os"
	"os/exec"
)

func LaunchClientProfile(clientType, profileName, profileDir, workDir, _ string) (LaunchResult, error) {
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return LaunchResult{}, err
	}
	bin := DetectOfficialClientExe(clientType)
	if bin == "" {
		return LaunchResult{}, fmt.Errorf("未检测到 %s 程序", clientType)
	}
	cmd := exec.Command(bin, "--user-data-dir", profileDir)
	cmd.Dir = resolveWorkDir(workDir)
	if err := cmd.Start(); err != nil {
		return LaunchResult{}, err
	}
	return LaunchResult{Terminal: profileName, Command: bin, WorkDir: cmd.Dir, FoundBin: true, Launched: LaunchModeDesktop}, nil
}
