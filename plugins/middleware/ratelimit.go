package middleware

import (
	"context"
	"sync"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

const ServiceRateLimiter host.ServiceID = "seams.rate_limiter"

type LimitConfig struct {
	GlobalRPM       int
	GlobalMaxConc   int
	IPRPM           int
	AccountRPM      int
	AccountTPM      int64
	AccountMaxConc  int
	GroupRPM        int
	DefaultKeyRPM   int
	DefaultKeyTPM   int64
	DefaultKeyConc  int
}

func DefaultLimitConfig() LimitConfig {
	return LimitConfig{
		GlobalRPM:      100000,
		GlobalMaxConc:  10000,
		IPRPM:          1200,
		AccountRPM:     600,
		AccountTPM:     2_000_000,
		AccountMaxConc: 64,
		GroupRPM:       50000,
		DefaultKeyRPM:  300,
		DefaultKeyTPM:  1_000_000,
		DefaultKeyConc: 32,
	}
}

type bucket struct {
	windowStart time.Time
	reqs        int
	tokens      int64
	conc        int
}

// SixLayerRateLimiter enforces Global, IP, Account, API Key, Group, and Upstream RPM/TPM/Concurrency limits.
type SixLayerRateLimiter struct {
	cfg LimitConfig

	mu      sync.Mutex
	buckets map[string]*bucket
}

func NewSixLayerRateLimiter(cfg LimitConfig) *SixLayerRateLimiter {
	if cfg.GlobalRPM <= 0 {
		cfg = DefaultLimitConfig()
	}
	return &SixLayerRateLimiter{
		cfg:     cfg,
		buckets: make(map[string]*bucket),
	}
}

func (l *SixLayerRateLimiter) ID() string              { return "mw-six-layer-ratelimit" }
func (l *SixLayerRateLimiter) Kind() host.PluginKind   { return host.KindMiddleware }
func (l *SixLayerRateLimiter) Requires() []host.ServiceID { return nil }
func (l *SixLayerRateLimiter) Provide(reg *host.Registry) error {
	return reg.ProvideService(ServiceRateLimiter, seams.RateLimiter(l))
}
func (l *SixLayerRateLimiter) Start(context.Context) error { return nil }
func (l *SixLayerRateLimiter) Stop(context.Context) error  { return nil }

func (l *SixLayerRateLimiter) Acquire(_ context.Context, c seams.RateLimitCheck) (seams.RateLimitResult, error) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	type spec struct {
		layer   string
		key     string
		rpm     int
		tpm     int64
		maxConc int
	}

	keyRPM := c.KeyRPM
	if keyRPM <= 0 {
		keyRPM = l.cfg.DefaultKeyRPM
	}
	keyTPM := int64(c.KeyTPM)
	if keyTPM <= 0 {
		keyTPM = l.cfg.DefaultKeyTPM
	}
	keyConc := c.KeyMaxConc
	if keyConc <= 0 {
		keyConc = l.cfg.DefaultKeyConc
	}

	layers := []spec{
		{layer: "global", key: "g:all", rpm: l.cfg.GlobalRPM, maxConc: l.cfg.GlobalMaxConc},
	}
	if c.IP != "" {
		layers = append(layers, spec{layer: "ip", key: "ip:" + c.IP, rpm: l.cfg.IPRPM})
	}
	if c.AccountID != "" {
		layers = append(layers, spec{layer: "account", key: "acc:" + c.AccountID, rpm: l.cfg.AccountRPM, tpm: l.cfg.AccountTPM, maxConc: l.cfg.AccountMaxConc})
	}
	if c.APIKeyID != "" {
		layers = append(layers, spec{layer: "api_key", key: "key:" + c.APIKeyID, rpm: keyRPM, tpm: keyTPM, maxConc: keyConc})
	}
	if c.Tier != "" {
		layers = append(layers, spec{layer: "group", key: "grp:" + string(c.Tier), rpm: l.cfg.GroupRPM})
	}
	if c.UpstreamID != "" {
		layers = append(layers, spec{layer: "upstream", key: "up:" + c.UpstreamID, rpm: l.cfg.GroupRPM})
	}

	// Pass 1: validate all layers atomically before mutating counters.
	for _, sp := range layers {
		b := l.getBucketLocked(sp.key, now)
		if sp.rpm > 0 && b.reqs+1 > sp.rpm {
			retry := time.Until(b.windowStart.Add(time.Minute))
			return seams.RateLimitResult{Allowed: false, Layer: sp.layer + ":rpm", RetryAfter: max(time.Second, retry)}, nil
		}
		if sp.tpm > 0 && c.EstimatedTokens > 0 && b.tokens+c.EstimatedTokens > sp.tpm {
			retry := time.Until(b.windowStart.Add(time.Minute))
			return seams.RateLimitResult{Allowed: false, Layer: sp.layer + ":tpm", RetryAfter: max(time.Second, retry)}, nil
		}
		if sp.maxConc > 0 && b.conc+1 > sp.maxConc {
			return seams.RateLimitResult{Allowed: false, Layer: sp.layer + ":concurrency", RetryAfter: 2 * time.Second}, nil
		}
	}

	// Pass 2: commit all layers and record concurrency keys to release.
	var concKeys []string
	for _, sp := range layers {
		b := l.getBucketLocked(sp.key, now)
		b.reqs++
		if c.EstimatedTokens > 0 {
			b.tokens += c.EstimatedTokens
		}
		if sp.maxConc > 0 {
			b.conc++
			concKeys = append(concKeys, sp.key)
		}
	}

	var released bool
	return seams.RateLimitResult{
		Allowed: true,
		Release: func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			if released {
				return
			}
			released = true
			for _, k := range concKeys {
				if b, ok := l.buckets[k]; ok && b.conc > 0 {
					b.conc--
				}
			}
		},
	}, nil
}

func (l *SixLayerRateLimiter) getBucketLocked(key string, now time.Time) *bucket {
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{windowStart: now}
		l.buckets[key] = b
		return b
	}
	if now.Sub(b.windowStart) >= time.Minute {
		b.windowStart = now
		b.reqs = 0
		b.tokens = 0
	}
	return b
}
