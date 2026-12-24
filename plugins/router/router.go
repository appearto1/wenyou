package router

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

const ServiceRoutingPolicy host.ServiceID = "seams.routing_policy"

type circuitState struct {
	failures    int
	cooldownEnd time.Time
	lastUsed    time.Time
	avgTTFT     time.Duration
}

type stickyEntry struct {
	targetID  string
	expiresAt time.Time
}

// SmartRouterPlugin unifies Magpie's 5 strategies (smart/order/pace/rotate/usage)
// with Sub2API-style Prompt Cache sticky affinity and automatic circuit breakers.
type SmartRouterPlugin struct {
	StickyTTL time.Duration

	mu       sync.RWMutex
	circuits map[string]*circuitState
	sticky   map[string]stickyEntry
	rrCursor atomic.Uint64
}

func NewSmartRouterPlugin(stickyTTL time.Duration) *SmartRouterPlugin {
	if stickyTTL <= 0 {
		stickyTTL = 10 * time.Minute
	}
	return &SmartRouterPlugin{
		StickyTTL: stickyTTL,
		circuits:  make(map[string]*circuitState),
		sticky:    make(map[string]stickyEntry),
	}
}

func (r *SmartRouterPlugin) ID() string              { return "router-smart-sticky" }
func (r *SmartRouterPlugin) Kind() host.PluginKind   { return host.KindRouter }
func (r *SmartRouterPlugin) Requires() []host.ServiceID { return nil }
func (r *SmartRouterPlugin) Provide(reg *host.Registry) error {
	return reg.ProvideService(ServiceRoutingPolicy, seams.RoutingPolicy(r))
}
func (r *SmartRouterPlugin) Start(context.Context) error { return nil }
func (r *SmartRouterPlugin) Stop(context.Context) error  { return nil }

func (r *SmartRouterPlugin) Select(_ context.Context, req seams.RouteRequest, candidates []seams.UpstreamTarget) ([]seams.UpstreamTarget, error) {
	now := time.Now()
	r.mu.RLock()
	healthy := make([]seams.UpstreamTarget, 0, len(candidates))
	cooling := make([]seams.UpstreamTarget, 0)
	for _, c := range candidates {
		if req.ExcludeIDs[c.ID] {
			continue
		}
		// Enforce enterprise hard isolation: never route enterprise-locked traffic to community nodes or unsigned dev plugins.
		if req.EnterpriseLock && (c.Tier == seams.PoolCommunity || c.PluginTrust == seams.TrustDevUnsigned) {
			continue
		}
		cs := r.circuits[c.ID]
		if cs != nil && now.Before(cs.cooldownEnd) {
			cooling = append(cooling, c)
			continue
		}
		healthy = append(healthy, c)
	}

	var stickyID string
	if req.SessionKey != "" {
		if entry, ok := r.sticky[req.SessionKey+"|"+req.Model]; ok && now.Before(entry.expiresAt) {
			stickyID = entry.targetID
		}
	}
	r.mu.RUnlock()

	if len(healthy) == 0 {
		// Half-open fallback: probe least-recently-failed cooling target instead of total blackout.
		healthy = cooling
	}
	if len(healthy) <= 1 {
		return healthy, nil
	}

	switch req.Strategy {
	case seams.StrategySmart:
		// Magpie "smart": prioritize remaining quota whose reset window expires soonest.
		slices.SortFunc(healthy, func(a, b seams.UpstreamTarget) int {
			aHas := a.QuotaRemaining > 0.05
			bHas := b.QuotaRemaining > 0.05
			if aHas != bHas {
				if aHas {
					return -1
				}
				return 1
			}
			if !a.QuotaResetAt.IsZero() && !b.QuotaResetAt.IsZero() && !a.QuotaResetAt.Equal(b.QuotaResetAt) {
				if a.QuotaResetAt.Before(b.QuotaResetAt) {
					return -1
				}
				return 1
			}
			return comparePriority(a, b)
		})
	case seams.StrategyUsage:
		// Pick accounts with highest remaining quota ratio first.
		slices.SortFunc(healthy, func(a, b seams.UpstreamTarget) int {
			if a.QuotaRemaining != b.QuotaRemaining {
				if a.QuotaRemaining > b.QuotaRemaining {
					return -1
				}
				return 1
			}
			return comparePriority(a, b)
		})
	case seams.StrategyPace:
		// Smoothly spread traffic respecting PaceInterval / oldest lastUsed first to prevent upstream rate-limit bans.
		r.mu.RLock()
		slices.SortFunc(healthy, func(a, b seams.UpstreamTarget) int {
			la := r.lastUsedLocked(a.ID)
			lb := r.lastUsedLocked(b.ID)
			if !la.Equal(lb) {
				if la.Before(lb) {
					return -1
				}
				return 1
			}
			return comparePriority(a, b)
		})
		r.mu.RUnlock()
	case seams.StrategyRotate:
		idx := int(r.rrCursor.Add(1)-1) % len(healthy)
		rotated := make([]seams.UpstreamTarget, 0, len(healthy))
		rotated = append(rotated, healthy[idx:]...)
		rotated = append(rotated, healthy[:idx]...)
		healthy = rotated
	default: // StrategyOrder or StrategySticky
		slices.SortFunc(healthy, comparePriority)
	}

	// Pin Prompt-Cache sticky upstream to index 0 while preserving failover tail order.
	if stickyID != "" {
		for i := range healthy {
			if healthy[i].ID == stickyID {
				if i > 0 {
					chosen := healthy[i]
					copy(healthy[1:i+1], healthy[0:i])
					healthy[0] = chosen
				}
				break
			}
		}
	}

	return healthy, nil
}

func (r *SmartRouterPlugin) RecordSuccess(targetID, sessionKey, model string, ttft time.Duration) {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	cs := r.circuits[targetID]
	if cs == nil {
		cs = &circuitState{}
		r.circuits[targetID] = cs
	}
	cs.failures = 0
	cs.cooldownEnd = time.Time{}
	cs.lastUsed = now
	if cs.avgTTFT == 0 {
		cs.avgTTFT = ttft
	} else {
		cs.avgTTFT = (cs.avgTTFT*3 + ttft) / 4
	}
	if sessionKey != "" && model != "" {
		r.sticky[sessionKey+"|"+model] = stickyEntry{
			targetID:  targetID,
			expiresAt: now.Add(r.StickyTTL),
		}
	}
}

func (r *SmartRouterPlugin) RecordFailure(targetID string, statusCode int, retryAfter time.Duration) {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	cs := r.circuits[targetID]
	if cs == nil {
		cs = &circuitState{}
		r.circuits[targetID] = cs
	}
	cs.failures++
	backoff := retryAfter
	if backoff <= 0 {
		shift := min(cs.failures, 5)
		backoff = time.Duration(5*(1<<(shift-1))) * time.Second
	}
	if statusCode == 429 && backoff < 15*time.Second {
		backoff = 15 * time.Second
	}
	cs.cooldownEnd = now.Add(backoff)
}

func (r *SmartRouterPlugin) lastUsedLocked(id string) time.Time {
	if cs := r.circuits[id]; cs != nil {
		return cs.lastUsed
	}
	return time.Time{}
}

func comparePriority(a, b seams.UpstreamTarget) int {
	if a.Priority != b.Priority {
		if a.Priority < b.Priority {
			return -1
		}
		return 1
	}
	if a.Weight != b.Weight {
		if a.Weight > b.Weight {
			return -1
		}
		return 1
	}
	return 0
}
