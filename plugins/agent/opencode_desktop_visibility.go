package agent

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"mtsec/kernel/seams"
)

type openCodeUserModelPref struct {
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
	Visibility string `json:"visibility"`
	Favorite   *bool  `json:"favorite,omitempty"`
}

type openCodeRecentModel struct {
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
}

type openCodeGlobalModelState struct {
	User    []openCodeUserModelPref `json:"user"`
	Recent  []openCodeRecentModel   `json:"recent"`
	Variant map[string]any          `json:"variant"`
}

func openCodeDesktopDraftsDBPath(home string) string {
	switch runtime.GOOS {
	case "windows":
		realHome, _ := os.UserHomeDir()
		if realHome != "" && strings.EqualFold(filepath.Clean(home), filepath.Clean(realHome)) {
			if appData := os.Getenv("APPDATA"); appData != "" {
				return filepath.Join(appData, "ai.opencode.desktop", "drafts.sqlite")
			}
		}
		return filepath.Join(home, "AppData", "Roaming", "ai.opencode.desktop", "drafts.sqlite")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "ai.opencode.desktop", "drafts.sqlite")
	default:
		return filepath.Join(home, ".config", "ai.opencode.desktop", "drafts.sqlite")
	}
}

// syncOpenCodeDesktopVisibility writes `"visibility": "show"` for every OwlayAI Link model into
// OpenCode Desktop v2's `drafts.sqlite` (`state` table: `name='opencode.global.dat'`, `key='model'`).
// OpenCode Desktop v2 defaults custom `opencode.json` models to `released=0` (1970-01-01) and hides them
// from the model dropdown until marked `visibility: "show"`; doing this automatically eliminates manual toggling!
func syncOpenCodeDesktopVisibility(dbPath string, groups []seams.AgentModelGroup, defaultModelRef string) error {
	if _, err := os.Stat(dbPath); err != nil {
		return nil // OpenCode Desktop hasn't created drafts.sqlite yet; nothing to patch.
	}
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()

	// Ensure `state` table exists (created by OpenCode Desktop on first run).
	var tableName string
	if err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='state'`).Scan(&tableName); err != nil {
		return nil
	}

	st := openCodeGlobalModelState{
		User:    []openCodeUserModelPref{},
		Recent:  []openCodeRecentModel{},
		Variant: map[string]any{},
	}
	var existingRaw string
	rowExisted := false
	if err := db.QueryRow(`SELECT value FROM state WHERE name = 'opencode.global.dat' AND key = 'model'`).Scan(&existingRaw); err == nil {
		rowExisted = true
		if strings.TrimSpace(existingRaw) != "" {
			_ = json.Unmarshal([]byte(existingRaw), &st)
		}
	}
	// Preserve exact original OpenCode Desktop model state before our first patch so Disconnect restores verbatim!
	if len(groups) > 0 {
		_ = backupOpenCodeDesktopModelRowIfAbsent(dbPath, rowExisted, existingRaw)
	}
	if st.Variant == nil {
		st.Variant = map[string]any{}
	}

	// Preserve all non-OwlayAI user model preferences verbatim.
	keptUser := make([]openCodeUserModelPref, 0, len(st.User)+32)
	for _, u := range st.User {
		if u.ProviderID == "mtsec_link" || strings.HasPrefix(u.ProviderID, "owlay_") {
			continue
		}
		keptUser = append(keptUser, u)
	}

	// Add every OwlayAI Link model with visibility="show".
	seen := map[string]bool{}
	for _, grp := range groups {
		gid := strings.TrimSpace(grp.ID)
		if gid == "" {
			gid = "owlay_link"
		}
		if !strings.HasPrefix(gid, "owlay_") {
			gid = "owlay_" + gid
		}
		for _, m := range grp.Models {
			mID := strings.TrimSpace(m.ID)
			if mID == "" {
				continue
			}
			k := gid + ":" + mID
			if seen[k] {
				continue
			}
			seen[k] = true
			keptUser = append(keptUser, openCodeUserModelPref{
				ProviderID: gid,
				ModelID:    mID,
				Visibility: "show",
			})
		}
	}
	st.User = keptUser

	// Put the selected OwlayAI default model at the front of `recent` so new OpenCode sessions pick it immediately.
	if defProv, defModel, ok := strings.Cut(strings.TrimSpace(defaultModelRef), "/"); ok && defProv != "" && defModel != "" {
		nextRecent := []openCodeRecentModel{{ProviderID: defProv, ModelID: defModel}}
		for _, r := range st.Recent {
			if r.ProviderID == defProv && r.ModelID == defModel {
				continue
			}
			// Drop stale owlay_* recent models that no longer exist.
			if (r.ProviderID == "mtsec_link" || strings.HasPrefix(r.ProviderID, "owlay_")) && !seen[r.ProviderID+":"+r.ModelID] {
				continue
			}
			nextRecent = append(nextRecent, r)
			if len(nextRecent) >= 10 {
				break
			}
		}
		st.Recent = nextRecent
	} else if len(groups) == 0 {
		// Disconnect mode: remove owlay_* / mtsec_link from recent too.
		var keptRecent []openCodeRecentModel
		for _, r := range st.Recent {
			if r.ProviderID == "mtsec_link" || strings.HasPrefix(r.ProviderID, "owlay_") {
				continue
			}
			keptRecent = append(keptRecent, r)
		}
		st.Recent = keptRecent
	}

	encoded, err := json.Marshal(st)
	if err != nil {
		return err
	}
	nowMS := time.Now().UnixMilli()
	_, err = db.Exec(
		`INSERT INTO state (name, key, value, updated_at) VALUES ('opencode.global.dat', 'model', ?, ?)
		 ON CONFLICT(name, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		string(encoded), nowMS,
	)
	return err
}

func openCodeModelBackupPath(dbPath string) string { return dbPath + ".mtsec-model-backup" }
func openCodeModelAbsentPath(dbPath string) string { return dbPath + ".mtsec-model-absent" }

func backupOpenCodeDesktopModelRowIfAbsent(dbPath string, existed bool, raw string) error {
	bp := openCodeModelBackupPath(dbPath)
	ap := openCodeModelAbsentPath(dbPath)
	if _, err := os.Stat(bp); err == nil {
		return nil
	}
	if _, err := os.Stat(ap); err == nil {
		return nil
	}
	if existed {
		return os.WriteFile(bp, []byte(raw), 0o600)
	}
	return os.WriteFile(ap, []byte("absent\n"), 0o600)
}

// restoreOpenCodeDesktopVisibility restores OpenCode Desktop's drafts.sqlite model preferences
// byte-for-byte to their pre-OwlayAI state (falling back to stripping owlay_* entries if no backup exists).
func restoreOpenCodeDesktopVisibility(dbPath string) error {
	if _, err := os.Stat(dbPath); err != nil {
		_ = os.Remove(openCodeModelBackupPath(dbPath))
		_ = os.Remove(openCodeModelAbsentPath(dbPath))
		return nil
	}
	bp := openCodeModelBackupPath(dbPath)
	ap := openCodeModelAbsentPath(dbPath)

	rawBackup, errBackup := os.ReadFile(bp)
	_, errAbsent := os.Stat(ap)
	if errBackup != nil && errAbsent != nil {
		return syncOpenCodeDesktopVisibility(dbPath, nil, "")
	}

	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()

	if errBackup == nil {
		nowMS := time.Now().UnixMilli()
		_, err = db.Exec(
			`INSERT INTO state (name, key, value, updated_at) VALUES ('opencode.global.dat', 'model', ?, ?)
			 ON CONFLICT(name, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
			string(rawBackup), nowMS,
		)
		if err == nil {
			_ = os.Remove(bp)
		}
		return err
	}

	_, err = db.Exec(`DELETE FROM state WHERE name = 'opencode.global.dat' AND key = 'model'`)
	if err == nil {
		_ = os.Remove(ap)
	}
	return err
}
