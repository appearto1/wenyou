package middleware

import (
	"context"
	"encoding/json"
	"strings"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
	"mtsec/plugins/driver"
)

// ActiveMiddlewareSpec describes an enabled Magpie community middleware rule to execute in priority order.
type ActiveMiddlewareSpec struct {
	ID          string
	Package     string
	Hooks       []string
	OptionsJSON string
}

// MagpieBridgeHookPlugin is a Tier 1 RequestHook plugin that dynamically executes enabled Tier 2
// Magpie community middleware plugins (e.g. magpie-squeeze, custom npm middleware) via plugin-host v2.0.
type MagpieBridgeHookPlugin struct {
	bridge *driver.MagpieBridgeDriver
	loader func() []ActiveMiddlewareSpec
}

func NewMagpieBridgeHookPlugin(bridge *driver.MagpieBridgeDriver, loader func() []ActiveMiddlewareSpec) *MagpieBridgeHookPlugin {
	return &MagpieBridgeHookPlugin{bridge: bridge, loader: loader}
}

func (p *MagpieBridgeHookPlugin) ID() string               { return "mw-magpie-bridge" }
func (p *MagpieBridgeHookPlugin) Kind() host.PluginKind    { return host.KindMiddleware }
func (p *MagpieBridgeHookPlugin) Requires() []host.ServiceID { return nil }
func (p *MagpieBridgeHookPlugin) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceRequestHook, seams.RequestHook(p))
	return nil
}
func (p *MagpieBridgeHookPlugin) Start(context.Context) error { return nil }
func (p *MagpieBridgeHookPlugin) Stop(context.Context) error  { return nil }
func (p *MagpieBridgeHookPlugin) HookID() string              { return "mw-magpie-bridge" }
func (p *MagpieBridgeHookPlugin) Priority() int               { return 35 }

func hasHookPhase(hooks []string, want string) bool {
	for _, h := range hooks {
		if strings.EqualFold(strings.TrimSpace(h), want) {
			return true
		}
	}
	return false
}

func (p *MagpieBridgeHookPlugin) OnRequest(ctx context.Context, hctx *seams.HookContext, body []byte) ([]byte, error) {
	if p.bridge == nil || p.loader == nil {
		return body, nil
	}
	cur := body
	for _, spec := range p.loader() {
		if spec.Package == "" || strings.HasPrefix(spec.Package, "magpie-builtin/") || !hasHookPhase(spec.Hooks, "onRequest") {
			continue
		}
		var opts map[string]any
		_ = json.Unmarshal([]byte(spec.OptionsJSON), &opts)
		next, err := p.bridge.RunMiddlewareHook(ctx, spec.ID, spec.Package, "onRequest", cur, opts, hctx.State)
		if err == nil && len(next) > 0 {
			cur = next
		}
	}
	return cur, nil
}

func (p *MagpieBridgeHookPlugin) OnResponse(ctx context.Context, hctx *seams.HookContext, body []byte) ([]byte, error) {
	if p.bridge == nil || p.loader == nil {
		return body, nil
	}
	cur := body
	for _, spec := range p.loader() {
		if spec.Package == "" || strings.HasPrefix(spec.Package, "magpie-builtin/") || !hasHookPhase(spec.Hooks, "onResponse") {
			continue
		}
		var opts map[string]any
		_ = json.Unmarshal([]byte(spec.OptionsJSON), &opts)
		next, err := p.bridge.RunMiddlewareHook(ctx, spec.ID, spec.Package, "onResponse", cur, opts, hctx.State)
		if err == nil && len(next) > 0 {
			cur = next
		}
	}
	return cur, nil
}

func (p *MagpieBridgeHookPlugin) OnStreamChunk(_ context.Context, _ *seams.HookContext, chunk []byte) ([]byte, error) {
	return chunk, nil
}
