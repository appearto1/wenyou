package platform

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/security"
)

// EncryptedVaultPlugin is a Tier 1 Storage Plugin that atomically persists OwlayAI operational state
// (mounted Magpie providers, encrypted OAuth credentials, channels, routing groups, Magpie Core config)
// to disk using AES-256-GCM encryption so server restarts never lose logged-in Magpie accounts.
type EncryptedVaultPlugin struct {
	mu       sync.RWMutex
	filePath string
	box      *security.SecretBox
	lastSave time.Time
}

type vaultEnvelope struct {
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
	Cipher    string    `json:"cipher"`
}

func NewEncryptedVaultPlugin(filePath string, box *security.SecretBox) *EncryptedVaultPlugin {
	if filePath == "" {
		filePath = filepath.Join("data", "owlay-vault.enc.json")
	}
	return &EncryptedVaultPlugin{
		filePath: filePath,
		box:      box,
	}
}

func (v *EncryptedVaultPlugin) ID() string               { return "storage-encrypted-vault" }
func (v *EncryptedVaultPlugin) Kind() host.PluginKind    { return host.KindStorage }
func (v *EncryptedVaultPlugin) Requires() []host.ServiceID { return nil }
func (v *EncryptedVaultPlugin) Provide(_ *host.Registry) error { return nil }
func (v *EncryptedVaultPlugin) Start(context.Context) error    { return nil }
func (v *EncryptedVaultPlugin) Stop(context.Context) error     { return nil }

func (v *EncryptedVaultPlugin) Path() string { return v.filePath }

func (v *EncryptedVaultPlugin) SaveJSON(key string, payload any) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	store := v.loadMapLocked()
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	store[key] = raw
	return v.writeMapLocked(store)
}

func (v *EncryptedVaultPlugin) LoadJSON(key string, out any) (bool, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	store := v.loadMapLocked()
	raw, ok := store[key]
	if !ok || len(raw) == 0 {
		return false, nil
	}
	return true, json.Unmarshal(raw, out)
}

func (v *EncryptedVaultPlugin) loadMapLocked() map[string]json.RawMessage {
	out := make(map[string]json.RawMessage)
	data, err := os.ReadFile(v.filePath)
	if err != nil {
		return out
	}
	var env vaultEnvelope
	if json.Unmarshal(data, &env) != nil || env.Cipher == "" {
		return out
	}
	plain, err := v.box.Decrypt(env.Cipher)
	if err != nil {
		return out
	}
	_ = json.Unmarshal([]byte(plain), &out)
	return out
}

func (v *EncryptedVaultPlugin) writeMapLocked(store map[string]json.RawMessage) error {
	if err := os.MkdirAll(filepath.Dir(v.filePath), 0o755); err != nil {
		return err
	}
	plain, err := json.Marshal(store)
	if err != nil {
		return err
	}
	cipher, err := v.box.Encrypt(string(plain))
	if err != nil {
		return err
	}
	env := vaultEnvelope{
		Version:   2,
		UpdatedAt: time.Now().UTC(),
		Cipher:    cipher,
	}
	encoded, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return err
	}
	tmp := v.filePath + ".tmp"
	if err := os.WriteFile(tmp, encoded, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, v.filePath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	v.lastSave = env.UpdatedAt
	return nil
}
