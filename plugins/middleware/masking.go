package middleware

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

const ServiceRequestHook host.ServiceID = "seams.request_hook"

const maskingStateKey = "mtsec.secret_masking.table"

// SecretMaskingPlugin implements Magpie-style bidirectional privacy masking:
// secrets are redacted with deterministic placeholders before leaving the host,
// and cleanly restored inside returned non-stream or SSE stream responses.
type SecretMaskingPlugin struct {
	mu               sync.RWMutex
	enabledByDefault bool
	forceOnCommunity bool
	redactWords      []string
	patterns         []*regexp.Regexp
}

func NewSecretMaskingPlugin(enabledByDefault, forceOnCommunity bool, customWords []string) *SecretMaskingPlugin {
	return &SecretMaskingPlugin{
		enabledByDefault: enabledByDefault,
		forceOnCommunity: forceOnCommunity,
		redactWords:      customWords,
		patterns: []*regexp.Regexp{
			regexp.MustCompile(`-----BEGIN [A-Z0-9 ]+ PRIVATE KEY-----[\s\S]+?-----END [A-Z0-9 ]+ PRIVATE KEY-----`),
			regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}\b`),
			regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b`),
			regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
			regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`),
		},
	}
}

func (m *SecretMaskingPlugin) ID() string              { return "mw-secret-masking" }
func (m *SecretMaskingPlugin) Kind() host.PluginKind   { return host.KindMiddleware }
func (m *SecretMaskingPlugin) Requires() []host.ServiceID { return nil }
func (m *SecretMaskingPlugin) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceRequestHook, seams.RequestHook(m))
	return nil
}
func (m *SecretMaskingPlugin) Start(context.Context) error { return nil }
func (m *SecretMaskingPlugin) Stop(context.Context) error  { return nil }

func (m *SecretMaskingPlugin) HookID() string { return "secret-masking" }
func (m *SecretMaskingPlugin) Priority() int  { return 10 }

func (m *SecretMaskingPlugin) SetEnabled(enabled bool, customWords []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.enabledByDefault = enabled
	if customWords != nil {
		m.redactWords = customWords
	}
}

func (m *SecretMaskingPlugin) shouldRun(hctx *seams.HookContext) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.enabledByDefault {
		return true
	}
	if hctx.EnterpriseLock {
		return true
	}
	if m.forceOnCommunity && hctx.Tier == seams.PoolCommunity {
		return true
	}
	return false
}

type maskTable struct {
	toPlaceholder map[string]string
	toOriginal    map[string]string
	seq           int
}

func (t *maskTable) mask(secret string) string {
	if ph, ok := t.toPlaceholder[secret]; ok {
		return ph
	}
	t.seq++
	ph := fmt.Sprintf("__MTSEC_SECRET_%d__", t.seq)
	t.toPlaceholder[secret] = ph
	t.toOriginal[ph] = secret
	return ph
}

func (m *SecretMaskingPlugin) OnRequest(_ context.Context, hctx *seams.HookContext, body []byte) ([]byte, error) {
	if !m.shouldRun(hctx) {
		return body, nil
	}
	table := &maskTable{
		toPlaceholder: make(map[string]string),
		toOriginal:    make(map[string]string),
	}
	text := string(body)

	m.mu.RLock()
	patterns := m.patterns
	words := append([]string(nil), m.redactWords...)
	m.mu.RUnlock()

	for _, rx := range patterns {
		text = rx.ReplaceAllStringFunc(text, func(match string) string {
			return table.mask(match)
		})
	}
	for _, w := range words {
		if w == "" {
			continue
		}
		if strings.Contains(text, w) {
			ph := table.mask(w)
			text = strings.ReplaceAll(text, w, ph)
		}
	}
	if len(table.toOriginal) > 0 {
		hctx.State[maskingStateKey] = table
	}
	return []byte(text), nil
}

func (m *SecretMaskingPlugin) OnStreamChunk(_ context.Context, hctx *seams.HookContext, chunk []byte) ([]byte, error) {
	return m.restore(hctx, chunk), nil
}

func (m *SecretMaskingPlugin) OnResponse(_ context.Context, hctx *seams.HookContext, body []byte) ([]byte, error) {
	return m.restore(hctx, body), nil
}

func (m *SecretMaskingPlugin) restore(hctx *seams.HookContext, data []byte) []byte {
	raw, ok := hctx.State[maskingStateKey]
	if !ok {
		return data
	}
	table, ok := raw.(*maskTable)
	if !ok || len(table.toOriginal) == 0 || !bytes.Contains(data, []byte("__MTSEC_SECRET_")) {
		return data
	}
	out := string(data)
	for ph, orig := range table.toOriginal {
		out = strings.ReplaceAll(out, ph, orig)
	}
	return []byte(out)
}
