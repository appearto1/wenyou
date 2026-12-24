package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"
)

// ServiceID names a typed capability provided or consumed through the microkernel registry.
type ServiceID string

// PluginKind categorizes Tier 1 native plugins mounted on the microkernel.
type PluginKind string

const (
	KindIngress    PluginKind = "ingress"
	KindProtocol   PluginKind = "protocol"
	KindCore       PluginKind = "core"
	KindDriver     PluginKind = "driver"
	KindRouter     PluginKind = "router"
	KindMiddleware PluginKind = "middleware"
	KindPricing    PluginKind = "pricing"
	KindStorage    PluginKind = "storage"
	KindAgent      PluginKind = "agent"
	KindSystem     PluginKind = "system"
)

// PluginDescriptor exposes live microkernel plugin introspection metadata.
type PluginDescriptor struct {
	ID       string      `json:"id"`
	Kind     PluginKind  `json:"kind"`
	Requires []ServiceID `json:"requires"`
	Started  bool        `json:"started"`
}

// Plugin is the minimal Cordis/Caddy-inspired contract implemented by every Tier 1 module.
type Plugin interface {
	ID() string
	Kind() PluginKind
	Requires() []ServiceID
	Provide(reg *Registry) error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// Event is an asynchronous domain notification broadcast across plugins.
type Event struct {
	Topic     string
	Payload   any
	Timestamp time.Time
}

type EventHandler func(ctx context.Context, evt Event)

// EventBus decouples cross-module reactions (e.g. UsageRecorded, PluginKilled, NodeOffline).
type EventBus struct {
	mu       sync.RWMutex
	handlers map[string][]EventHandler
}

func NewEventBus() *EventBus {
	return &EventBus{handlers: make(map[string][]EventHandler)}
}

func (b *EventBus) Subscribe(topic string, fn EventHandler) func() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[topic] = append(b.handlers[topic], fn)
	idx := len(b.handlers[topic]) - 1
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if idx < len(b.handlers[topic]) {
			b.handlers[topic][idx] = nil
		}
	}
}

func (b *EventBus) Publish(ctx context.Context, topic string, payload any) {
	b.mu.RLock()
	list := slices.Clone(b.handlers[topic])
	b.mu.RUnlock()
	evt := Event{Topic: topic, Payload: payload, Timestamp: time.Now().UTC()}
	for _, fn := range list {
		if fn != nil {
			fn(ctx, evt)
		}
	}
}

// Registry holds singleton services and multi-extension seam lists registered by plugins.
type Registry struct {
	mu         sync.RWMutex
	services   map[ServiceID]any
	extensions map[ServiceID][]any
	events     *EventBus
	logger     *slog.Logger
}

func NewRegistry(logger *slog.Logger) *Registry {
	if logger == nil {
		logger = slog.Default()
	}
	return &Registry{
		services:   make(map[ServiceID]any),
		extensions: make(map[ServiceID][]any),
		events:     NewEventBus(),
		logger:     logger,
	}
}

func (r *Registry) Events() *EventBus   { return r.events }
func (r *Registry) Logger() *slog.Logger { return r.logger }

func (r *Registry) ProvideService(id ServiceID, impl any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.services[id]; exists {
		return fmt.Errorf("service %q already registered", id)
	}
	r.services[id] = impl
	return nil
}

func (r *Registry) RegisterExtension(id ServiceID, impl any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.extensions[id] = append(r.extensions[id], impl)
}

func (r *Registry) Has(id ServiceID) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if _, ok := r.services[id]; ok {
		return true
	}
	return len(r.extensions[id]) > 0
}

func Resolve[T any](r *Registry, id ServiceID) (T, error) {
	var zero T
	r.mu.RLock()
	raw, ok := r.services[id]
	r.mu.RUnlock()
	if !ok {
		return zero, fmt.Errorf("service %q not found", id)
	}
	typed, ok := raw.(T)
	if !ok {
		return zero, fmt.Errorf("service %q has incompatible type %T", id, raw)
	}
	return typed, nil
}

func ResolveAll[T any](r *Registry, id ServiceID) []T {
	r.mu.RLock()
	list := slices.Clone(r.extensions[id])
	r.mu.RUnlock()
	out := make([]T, 0, len(list))
	for _, item := range list {
		if typed, ok := item.(T); ok {
			out = append(out, typed)
		}
	}
	return out
}

// Host is the trusted Go microkernel orchestrating plugin registration, DAG startup, and reverse shutdown.
type Host struct {
	mu       sync.Mutex
	registry *Registry
	plugins  map[string]Plugin
	order    []string
	started  []string
}

func NewHost(logger *slog.Logger) *Host {
	return &Host{
		registry: NewRegistry(logger),
		plugins:  make(map[string]Plugin),
	}
}

func (h *Host) Registry() *Registry { return h.registry }

func (h *Host) Register(plugins ...Plugin) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range plugins {
		if p == nil {
			continue
		}
		if _, dup := h.plugins[p.ID()]; dup {
			return fmt.Errorf("duplicate plugin id %q", p.ID())
		}
		h.plugins[p.ID()] = p
		h.order = append(h.order, p.ID())
	}
	return nil
}

// Start runs Provide() for all registered plugins, verifies dependencies via DAG sort, then Starts in order.
func (h *Host) Start(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	providedBy := make(map[ServiceID][]string)
	for _, id := range h.order {
		p := h.plugins[id]
		beforeSvc := h.snapshotKeys()
		if err := p.Provide(h.registry); err != nil {
			return fmt.Errorf("plugin %q provide failed: %w", id, err)
		}
		for _, sid := range h.diffKeys(beforeSvc) {
			providedBy[sid] = append(providedBy[sid], id)
		}
	}

	// Verify all required services exist and build topological startup order.
	sorted, err := h.topoSort(providedBy)
	if err != nil {
		return err
	}

	h.started = h.started[:0]
	for _, id := range sorted {
		p := h.plugins[id]
		if err := p.Start(ctx); err != nil {
			// Reversible lifecycle: roll back already-started plugins in reverse order.
			_ = h.stopLocked(context.Background())
			return fmt.Errorf("plugin %q start failed: %w", id, err)
		}
		h.started = append(h.started, id)
		h.registry.Logger().Info("kernel plugin started", "plugin", id, "kind", p.Kind())
	}
	return nil
}

// Stop gracefully tears down plugins in exact reverse startup order.
func (h *Host) Stop(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stopLocked(ctx)
}

func (h *Host) stopLocked(ctx context.Context) error {
	var errs []error
	for i := len(h.started) - 1; i >= 0; i-- {
		id := h.started[i]
		p := h.plugins[id]
		if err := p.Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("plugin %q stop: %w", id, err))
		}
	}
	h.started = nil
	return errors.Join(errs...)
}

func (h *Host) LoadedPlugins() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.started)
}

func (h *Host) DescribePlugins() []PluginDescriptor {
	h.mu.Lock()
	defer h.mu.Unlock()
	startedSet := make(map[string]bool, len(h.started))
	for _, id := range h.started {
		startedSet[id] = true
	}
	out := make([]PluginDescriptor, 0, len(h.order))
	for _, id := range h.order {
		p := h.plugins[id]
		reqs := p.Requires()
		if reqs == nil {
			reqs = make([]ServiceID, 0)
		}
		out = append(out, PluginDescriptor{
			ID:       p.ID(),
			Kind:     p.Kind(),
			Requires: reqs,
			Started:  startedSet[id],
		})
	}
	return out
}

func (h *Host) snapshotKeys() map[ServiceID]int {
	h.registry.mu.RLock()
	defer h.registry.mu.RUnlock()
	snap := make(map[ServiceID]int, len(h.registry.services)+len(h.registry.extensions))
	for k := range h.registry.services {
		snap[k] = 1
	}
	for k, v := range h.registry.extensions {
		snap[k] += len(v)
	}
	return snap
}

func (h *Host) diffKeys(before map[ServiceID]int) []ServiceID {
	h.registry.mu.RLock()
	defer h.registry.mu.RUnlock()
	var added []ServiceID
	for k := range h.registry.services {
		if before[k] == 0 {
			added = append(added, k)
		}
	}
	for k, v := range h.registry.extensions {
		if len(v) > before[k] {
			added = append(added, k)
		}
	}
	return added
}

func (h *Host) topoSort(providedBy map[ServiceID][]string) ([]string, error) {
	deps := make(map[string][]string, len(h.order))
	for _, id := range h.order {
		p := h.plugins[id]
		for _, req := range p.Requires() {
			if !h.registry.Has(req) {
				return nil, fmt.Errorf("plugin %q requires missing service %q", id, req)
			}
			for _, prov := range providedBy[req] {
				if prov != id && !slices.Contains(deps[id], prov) {
					deps[id] = append(deps[id], prov)
				}
			}
		}
	}

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(h.order))
	result := make([]string, 0, len(h.order))

	var visit func(string) error
	visit = func(id string) error {
		switch state[id] {
		case visiting:
			return fmt.Errorf("cyclic plugin dependency involving %q", id)
		case visited:
			return nil
		}
		state[id] = visiting
		for _, d := range deps[id] {
			if err := visit(d); err != nil {
				return err
			}
		}
		state[id] = visited
		result = append(result, id)
		return nil
	}

	for _, id := range h.order {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return result, nil
}
