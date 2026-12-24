package registry

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
	"mtsec/kernel/security"
)

const TopicPluginKilled = "registry.plugin.killed"

type storedPlugin struct {
	Manifest seams.PluginManifest
	Artifact []byte
}

// Service is the Cloud Private Magpie Plugin Registry.
// All clients (Link) and cloud workers fetch plugins exclusively from this signed registry
// (except Link's explicit dev_unsigned local debug sandbox).
type Service struct {
	mu      sync.RWMutex
	signer  *security.PluginSigner
	events  *host.EventBus
	plugins map[string]*storedPlugin
}

func NewService(signer *security.PluginSigner, events *host.EventBus) *Service {
	s := &Service{
		signer:  signer,
		events:  events,
		plugins: make(map[string]*storedPlugin),
	}
	s.seedDefaultCatalog()
	return s
}

func (s *Service) PublicKeyBase64() string {
	return s.signer.PublicKeyBase64()
}

func (s *Service) Signer() *security.PluginSigner {
	return s.signer
}

func (s *Service) Publish(m seams.PluginManifest, artifact []byte) (seams.PluginManifest, error) {
	if m.ID == "" || m.Version == "" {
		return seams.PluginManifest{}, errors.New("plugin id and version are required")
	}
	if len(artifact) == 0 {
		artifact = []byte("// signed placeholder bundle for " + m.ID + "\nexport default {};\n")
	}
	m.ArtifactSHA = security.SHA256Hex(artifact)
	m.PublishedAt = time.Now().UTC()
	m.Killed = false
	m.SignedBy = "mtsec-cloud-registry"
	if err := s.signer.SignManifest(&m); err != nil {
		return seams.PluginManifest{}, err
	}
	s.mu.Lock()
	s.plugins[m.ID] = &storedPlugin{Manifest: m, Artifact: slices.Clone(artifact)}
	s.mu.Unlock()
	return m, nil
}

// KillSwitch revokes a plugin globally; connected Link clients receive a push notification immediately.
func (s *Service) KillSwitch(ctx context.Context, pluginID string, killed bool) (seams.PluginManifest, error) {
	s.mu.Lock()
	sp, ok := s.plugins[pluginID]
	if !ok {
		s.mu.Unlock()
		return seams.PluginManifest{}, errors.New("plugin not found")
	}
	sp.Manifest.Killed = killed
	cp := sp.Manifest
	s.mu.Unlock()

	if killed && s.events != nil {
		s.events.Publish(ctx, TopicPluginKilled, pluginID)
	}
	return cp, nil
}

func (s *Service) List(scopeFilter string, includeKilled bool) []seams.PluginManifest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]seams.PluginManifest, 0, len(s.plugins))
	for _, sp := range s.plugins {
		if !includeKilled && sp.Manifest.Killed {
			continue
		}
		if scopeFilter != "" && sp.Manifest.TargetScope != "universal" && sp.Manifest.TargetScope != scopeFilter {
			continue
		}
		out = append(out, sp.Manifest)
	}
	return out
}

func (s *Service) Get(pluginID string) (seams.PluginManifest, []byte, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sp, ok := s.plugins[pluginID]
	if !ok {
		return seams.PluginManifest{}, nil, false
	}
	return sp.Manifest, slices.Clone(sp.Artifact), true
}

func (s *Service) KillList() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0)
	for id, sp := range s.plugins {
		if sp.Manifest.Killed {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *Service) KillMap() map[string]bool {
	m := make(map[string]bool)
	for _, id := range s.KillList() {
		m[id] = true
	}
	return m
}

func (s *Service) seedDefaultCatalog() {
	defaults := []struct {
		m    seams.PluginManifest
		code string
	}{
		{
			m: seams.PluginManifest{
				ID:          "magpie-openai-compat",
				Name:        "OpenAI 兼容通用供应商",
				Version:     "1.2.0",
				Description: "支持连接 DeepSeek、阿里云百炼、火山方舟、硅基流动或任意 OpenAI 兼容接口，零拷贝流式转发。",
				Author:      "OwlayAI 官方",
				Kind:        "provider",
				TargetScope: "universal",
				Sharable:    true,
				Entrypoint:  "openai-compat-provider.mjs",
				Models:      []string{"deepseek-chat", "deepseek-reasoner", "qwen3-coder-plus"},
				ConfigSchema: map[string]any{
					"type":     "object",
					"required": []string{"base_url", "api_key"},
					"properties": map[string]any{
						"base_url": map[string]any{"type": "string", "title": "接口地址 (Base URL)", "default": "https://api.deepseek.com/v1"},
						"api_key":  map[string]any{"type": "string", "title": "API 密钥", "format": "password"},
					},
				},
			},
			code: "export const id = 'magpie-openai-compat';\n",
		},
		{
			m: seams.PluginManifest{
				ID:          "magpie-claude-coding",
				Name:        "Anthropic Claude 原生编程适配器",
				Version:     "1.4.1",
				Description: "原生透传 Anthropic Messages 协议，完整保留思考签名与 5 分钟 / 1 小时 Prompt 缓存断点。",
				Author:      "OwlayAI 官方",
				Kind:        "provider",
				TargetScope: "universal",
				Sharable:    true,
				Entrypoint:  "claude-coding.mjs",
				Models:      []string{"claude-sonnet-4-6", "claude-opus-4-6", "claude-haiku-4-5"},
				ConfigSchema: map[string]any{
					"type":     "object",
					"required": []string{"api_key"},
					"properties": map[string]any{
						"base_url": map[string]any{"type": "string", "title": "Anthropic 接口地址", "default": "https://api.anthropic.com"},
						"api_key":  map[string]any{"type": "string", "title": "Anthropic 密钥 / OAuth 令牌", "format": "password"},
						"pace_ms":  map[string]any{"type": "number", "title": "最小请求间隔 (毫秒)", "default": 500},
					},
				},
			},
			code: "export const id = 'magpie-claude-coding';\n",
		},
		{
			m: seams.PluginManifest{
				ID:          "magpie-glm-coding-plan",
				Name:        "智谱 GLM Coding Plan 连接器",
				Version:     "1.1.0",
				Description: "池化管理智谱 GLM 编程订阅额度，支持 5 小时滚动窗口智能调度与自动防撞限流。",
				Author:      "OwlayAI 官方",
				Kind:        "provider",
				TargetScope: "universal",
				Sharable:    true,
				Entrypoint:  "glm-coding.mjs",
				Models:      []string{"glm-4.7", "glm-4.7-air"},
				ConfigSchema: map[string]any{
					"type":     "object",
					"required": []string{"api_key"},
					"properties": map[string]any{
						"api_key": map[string]any{"type": "string", "title": "GLM 编程套餐密钥", "format": "password"},
					},
				},
			},
			code: "export const id = 'magpie-glm-coding-plan';\n",
		},
		{
			m: seams.PluginManifest{
				ID:          "magpie-kimi-code",
				Name:        "月之暗面 Kimi Code 订阅池",
				Version:     "1.0.3",
				Description: "接入月之暗面 Kimi Code 编程订阅，自动兼容 Anthropic 与 OpenAI 双协议无感路由。",
				Author:      "OwlayAI 官方",
				Kind:        "provider",
				TargetScope: "client_only",
				Sharable:    true,
				Entrypoint:  "kimi-code.mjs",
				Models:      []string{"kimi-k2.5"},
				ConfigSchema: map[string]any{
					"type":     "object",
					"required": []string{"api_key"},
					"properties": map[string]any{
						"api_key": map[string]any{"type": "string", "title": "Kimi 密钥 / 令牌", "format": "password"},
					},
				},
			},
			code: "export const id = 'magpie-kimi-code';\n",
		},
		{
			m: seams.PluginManifest{
				ID:          "magpie-enterprise-pii-guard",
				Name:        "双向隐私与敏感词脱敏中间件",
				Version:     "2.0.0",
				Description: "支持自定义敏感词与正则表达式的双向隐私脱敏中间件，请求出站自动打码、回复流式无损还原。",
				Author:      "OwlayAI 安全团队",
				Kind:        "middleware",
				TargetScope: "universal",
				Sharable:    false,
				Entrypoint:  "pii-guard.mjs",
				ConfigSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"extra_words": map[string]any{"type": "string", "title": "自定义敏感词（英文逗号分隔）"},
					},
				},
			},
			code: "export const id = 'magpie-enterprise-pii-guard';\n",
		},
	}
	for _, d := range defaults {
		_, _ = s.Publish(d.m, []byte(d.code))
	}
}
