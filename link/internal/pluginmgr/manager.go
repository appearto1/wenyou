package pluginmgr

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"mtsec/kernel/seams"
	"mtsec/kernel/security"
	"mtsec/link/internal/store"
)

// Manager handles installing plugins strictly from OUR Cloud Private Plugin Registry
// (with mandatory Ed25519 + SHA-256 verification and Kill-Switch enforcement)
// PLUS an explicit Local Developer Debug Mode for geeks testing unsigned plugins locally.
type Manager struct {
	store  *store.Store
	client *http.Client
}

func NewManager(st *store.Store) *Manager {
	return &Manager{
		store:  st,
		client: &http.Client{Timeout: 20 * time.Second},
	}
}

type CloudCatalogResponse struct {
	PublicKey string                 `json:"public_key"`
	KillList  []string               `json:"kill_list"`
	Plugins   []seams.PluginManifest `json:"plugins"`
}

// FetchCloudCatalog retrieves the signed plugin catalog exclusively from our Cloud Relay Station.
func (m *Manager) FetchCloudCatalog(ctx context.Context) (CloudCatalogResponse, error) {
	st := m.store.Snapshot()
	if st.CloudURL == "" {
		return CloudCatalogResponse{}, errors.New("cloud_url not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(st.CloudURL, "/")+"/api/v1/plugins/catalog?scope=client_only", nil)
	if err != nil {
		return CloudCatalogResponse{}, err
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return CloudCatalogResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CloudCatalogResponse{}, fmt.Errorf("cloud plugin registry returned %d", resp.StatusCode)
	}
	var cat CloudCatalogResponse
	if err := json.NewDecoder(resp.Body).Decode(&cat); err != nil {
		return CloudCatalogResponse{}, err
	}
	// Sync public verification key & kill-switch list into local state.
	_ = m.store.Update(func(s *store.State) error {
		if cat.PublicKey != "" {
			s.CloudPublicKey = cat.PublicKey
		}
		s.CloudKillList = cat.KillList
		killMap := make(map[string]bool, len(cat.KillList))
		for _, id := range cat.KillList {
			killMap[id] = true
		}
		for i := range s.InstalledPlugins {
			if killMap[s.InstalledPlugins[i].ID] {
				s.InstalledPlugins[i].Killed = true
			}
		}
		return nil
	})
	return cat, nil
}

// InstallFromCloud downloads a plugin from our Cloud Plugin Registry, verifies its Ed25519 signature & SHA-256,
// writes the verified artifact to ~/.mtsec-link/plugins/, and registers it in state.
func (m *Manager) InstallFromCloud(ctx context.Context, pluginID string) (seams.PluginManifest, error) {
	st := m.store.Snapshot()
	if st.CloudPublicKey == "" {
		if _, err := m.FetchCloudCatalog(ctx); err != nil {
			return seams.PluginManifest{}, err
		}
		st = m.store.Snapshot()
	}
	signer, err := security.SignerFromBase64(st.CloudPublicKey, "")
	if err != nil {
		return seams.PluginManifest{}, fmt.Errorf("invalid cloud registry public key: %w", err)
	}

	url := fmt.Sprintf("%s/api/v1/plugins/%s/download", strings.TrimRight(st.CloudURL, "/"), pluginID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return seams.PluginManifest{}, err
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return seams.PluginManifest{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return seams.PluginManifest{}, fmt.Errorf("plugin %q download failed (%d)", pluginID, resp.StatusCode)
	}
	var dl struct {
		Manifest       seams.PluginManifest `json:"manifest"`
		ArtifactBase64 string               `json:"artifact_base64"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dl); err != nil {
		return seams.PluginManifest{}, err
	}
	artifact, err := base64.StdEncoding.DecodeString(dl.ArtifactBase64)
	if err != nil {
		return seams.PluginManifest{}, err
	}

	// Mandatory cryptographic signature + SHA-256 verification!
	if err := signer.VerifyManifest(dl.Manifest, artifact); err != nil {
		return seams.PluginManifest{}, err
	}
	dl.Manifest.Trust = seams.TrustCloudSigned

	dir := filepath.Join(m.store.Dir(), "plugins", dl.Manifest.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return seams.PluginManifest{}, err
	}
	entryName := dl.Manifest.Entrypoint
	if entryName == "" {
		entryName = "index.mjs"
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.Base(entryName)), artifact, 0o600); err != nil {
		return seams.PluginManifest{}, err
	}

	err = m.store.Update(func(s *store.State) error {
		upsertPlugin(&s.InstalledPlugins, dl.Manifest)
		return nil
	})
	return dl.Manifest, err
}

// InstallLocalDev loads an unsigned Magpie plugin from local disk when Developer Debug Mode is enabled.
// Hard security guardrail: tagged TrustDevUnsigned + Sharable=false, prohibited from Shared Node pool & Enterprise workspaces!
func (m *Manager) InstallLocalDev(pluginID, name, filePath string, models []string) (seams.PluginManifest, error) {
	st := m.store.Snapshot()
	if !st.DevDebugMode {
		return seams.PluginManifest{}, errors.New("developer debug mode is disabled; enable dev_debug_mode to load unsigned local plugins")
	}
	if st.EnterpriseLock {
		return seams.PluginManifest{}, security.ErrEnterprisePluginDeny
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return seams.PluginManifest{}, err
	}
	if pluginID == "" {
		pluginID = "dev-" + strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	}
	if name == "" {
		name = pluginID + " (Local Dev)"
	}
	manifest := seams.PluginManifest{
		ID:          pluginID,
		Name:        name,
		Version:     "0.0.0-dev",
		Description: "Local developer debug plugin (unsigned — local self-use only, blocked from shared pool & enterprise mode)",
		Author:      "local-developer",
		Kind:        "provider",
		TargetScope: "client_only",
		Sharable:    false, // HARD INVARIANT: never sharable!
		Entrypoint:  filePath,
		Models:      models,
		ArtifactSHA: security.SHA256Hex(raw),
		Trust:       seams.TrustDevUnsigned,
		PublishedAt: time.Now().UTC(),
	}
	err = m.store.Update(func(s *store.State) error {
		upsertPlugin(&s.InstalledPlugins, manifest)
		return nil
	})
	return manifest, err
}

func (m *Manager) ApplyKillList(killIDs []string) {
	if len(killIDs) == 0 {
		return
	}
	_ = m.store.Update(func(s *store.State) error {
		for _, id := range killIDs {
			if !slices.Contains(s.CloudKillList, id) {
				s.CloudKillList = append(s.CloudKillList, id)
			}
			for i := range s.InstalledPlugins {
				if s.InstalledPlugins[i].ID == id {
					s.InstalledPlugins[i].Killed = true
				}
			}
		}
		return nil
	})
}

func upsertPlugin(list *[]seams.PluginManifest, item seams.PluginManifest) {
	for i := range *list {
		if (*list)[i].ID == item.ID {
			(*list)[i] = item
			return
		}
	}
	*list = append(*list, item)
}
