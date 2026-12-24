package launcher

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DetectOfficialClientExe finds official desktop/CLI executables for sanctioned multi-profile isolation
// (Codex CLI via CODEX_HOME, Antigravity Desktop / Cursor Desktop via standard --user-data-dir).
func DetectOfficialClientExe(clientType string) string {
	switch strings.ToLower(strings.TrimSpace(clientType)) {
	case "codex":
		if spec, ok := SpecByID("codex"); ok {
			return findCLIForAgent(spec)
		}
	case "antigravity":
		if runtime.GOOS == "windows" {
			localAppData := os.Getenv("LOCALAPPDATA")
			programFiles := os.Getenv("ProgramFiles")
			if programFiles == "" {
				programFiles = `C:\Program Files`
			}
			return firstNewestFile([]string{
				filepath.Join(localAppData, "Programs", "antigravity", "Antigravity.exe"),
				filepath.Join(localAppData, "Programs", "Antigravity", "Antigravity.exe"),
				filepath.Join(programFiles, "Antigravity", "Antigravity.exe"),
				filepath.Join(`D:\Program Files`, "Antigravity", "Antigravity.exe"),
			})
		}
	case "cursor":
		if runtime.GOOS == "windows" {
			localAppData := os.Getenv("LOCALAPPDATA")
			programFiles := os.Getenv("ProgramFiles")
			if programFiles == "" {
				programFiles = `C:\Program Files`
			}
			return firstNewestFile([]string{
				filepath.Join(localAppData, "Programs", "cursor", "Cursor.exe"),
				filepath.Join(programFiles, "cursor", "Cursor.exe"),
				filepath.Join(`D:\Program Files`, "cursor", "Cursor.exe"),
				filepath.Join(`D:\Program Files`, "Cursor", "Cursor.exe"),
			})
		}
	}
	return ""
}

// IsProfileInitialized performs a read-only filesystem presence check (never reads or parses credentials!)
// to indicate whether the user has previously launched/initialized this isolated profile directory.
func IsProfileInitialized(clientType, dirPath string) bool {
	if strings.TrimSpace(dirPath) == "" {
		return false
	}
	switch strings.ToLower(clientType) {
	case "codex":
		_, err := os.Stat(filepath.Join(dirPath, "auth.json"))
		if err == nil {
			return true
		}
		_, err2 := os.Stat(filepath.Join(dirPath, "config.toml"))
		return err2 == nil
	default:
		entries, err := os.ReadDir(dirPath)
		return err == nil && len(entries) > 0
	}
}
