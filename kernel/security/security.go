package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"mtsec/kernel/seams"
)

var (
	ErrInvalidSignature     = errors.New("plugin manifest signature verification failed")
	ErrArtifactHashMismatch = errors.New("plugin artifact sha256 mismatch")
	ErrPluginKilled         = errors.New("plugin revoked by cloud kill-switch")
	ErrUnsignedSharedDenied = errors.New("unsigned dev plugin is prohibited from shared edge node pool")
	ErrEnterprisePluginDeny = errors.New("unsigned or unapproved plugin blocked by enterprise compliance policy")
)

// PluginSigner signs and verifies Cloud Plugin Registry manifests using Ed25519.
type PluginSigner struct {
	PublicKey  ed25519.PublicKey
	PrivateKey ed25519.PrivateKey
}

func GeneratePluginSigner() (*PluginSigner, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &PluginSigner{PublicKey: pub, PrivateKey: priv}, nil
}

func SignerFromBase64(pubB64, privB64 string) (*PluginSigner, error) {
	pub, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("invalid ed25519 public key")
	}
	var priv ed25519.PrivateKey
	if privB64 != "" {
		priv, err = base64.StdEncoding.DecodeString(privB64)
		if err != nil || len(priv) != ed25519.PrivateKeySize {
			return nil, errors.New("invalid ed25519 private key")
		}
	}
	return &PluginSigner{PublicKey: ed25519.PublicKey(pub), PrivateKey: priv}, nil
}

func (s *PluginSigner) PublicKeyBase64() string {
	return base64.StdEncoding.EncodeToString(s.PublicKey)
}

func (s *PluginSigner) PrivateKeyBase64() string {
	if len(s.PrivateKey) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(s.PrivateKey)
}

func canonicalManifestBytes(m seams.PluginManifest) ([]byte, error) {
	payload := struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Version     string   `json:"version"`
		Kind        string   `json:"kind"`
		TargetScope string   `json:"target_scope"`
		Sharable    bool     `json:"sharable"`
		Entrypoint  string   `json:"entrypoint"`
		Models      []string `json:"models,omitempty"`
		ArtifactSHA string   `json:"artifact_sha256"`
	}{
		ID:          m.ID,
		Name:        m.Name,
		Version:     m.Version,
		Kind:        m.Kind,
		TargetScope: m.TargetScope,
		Sharable:    m.Sharable,
		Entrypoint:  m.Entrypoint,
		Models:      m.Models,
		ArtifactSHA: m.ArtifactSHA,
	}
	return json.Marshal(payload)
}

func (s *PluginSigner) SignManifest(m *seams.PluginManifest) error {
	if len(s.PrivateKey) != ed25519.PrivateKeySize {
		return errors.New("private key not loaded")
	}
	raw, err := canonicalManifestBytes(*m)
	if err != nil {
		return err
	}
	sig := ed25519.Sign(s.PrivateKey, raw)
	m.Signature = base64.StdEncoding.EncodeToString(sig)
	m.Trust = seams.TrustCloudSigned
	return nil
}

func (s *PluginSigner) VerifyManifest(m seams.PluginManifest, artifactBytes []byte) error {
	if m.Killed {
		return ErrPluginKilled
	}
	raw, err := canonicalManifestBytes(m)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrInvalidSignature
	}
	if !ed25519.Verify(s.PublicKey, raw, sig) {
		return ErrInvalidSignature
	}
	if artifactBytes != nil {
		sum := sha256.Sum256(artifactBytes)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), m.ArtifactSHA) {
			return ErrArtifactHashMismatch
		}
	}
	return nil
}

// EnforcePluginPolicy enforces non-bypassable kernel security invariants.
func EnforcePluginPolicy(m seams.PluginManifest, forSharedNode bool, enterpriseLock bool, killList map[string]bool) error {
	if m.Killed || killList[m.ID] {
		return ErrPluginKilled
	}
	if enterpriseLock && m.Trust != seams.TrustBuiltin && m.Trust != seams.TrustCloudSigned {
		return ErrEnterprisePluginDeny
	}
	if forSharedNode {
		if m.Trust != seams.TrustCloudSigned && m.Trust != seams.TrustBuiltin {
			return ErrUnsignedSharedDenied
		}
		if !m.Sharable {
			return fmt.Errorf("plugin %q is not marked sharable by cloud registry", m.ID)
		}
	}
	return nil
}

// SecretBox encrypts upstream API keys and OAuth tokens at rest using AES-256-GCM.
type SecretBox struct {
	key []byte
}

func NewSecretBox(masterKey string) *SecretBox {
	sum := sha256.Sum256([]byte(masterKey))
	return &SecretBox{key: sum[:]}
}

func (b *SecretBox) Encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func (b *SecretBox) Decrypt(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// GenerateAPIKey returns (plaintext, sha256Hex, maskedPrefix).
func GenerateAPIKey(prefix string) (string, string, string, error) {
	if prefix == "" {
		prefix = "sk-mt-"
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", err
	}
	token := prefix + hex.EncodeToString(buf)
	hash := HashSecret(token)
	mask := token[:len(prefix)+6] + "..." + token[len(token)-4:]
	return token, hash, mask, nil
}

func HashSecret(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
