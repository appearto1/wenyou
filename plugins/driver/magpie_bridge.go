package driver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

// MagpieBridgeDriver dispatches Tier 2 real Magpie/OpenCode v1 & v2 provider plugins to the isolated
// Node plugin-host v2.0 runtime (`auth.loader`, `chat.headers`, `chat.params`, `loader.fetch()`).
// Credentials are injected per-request (never stored inside plugin-host), and silent OAuth token
// renewals returned via X-Owlay-Refreshed-Auth are persisted back into Go's AES-256-GCM vault.
type MagpieBridgeDriver struct {
	HostURL         string
	HostToken       string
	OnAuthRefreshed func(channelID string, refreshedAuthJSON string)
	client          *http.Client
}

func NewMagpieBridgeDriver(hostURL, hostToken string) *MagpieBridgeDriver {
	return &MagpieBridgeDriver{
		HostURL:   strings.TrimRight(hostURL, "/"),
		HostToken: hostToken,
		client:    &http.Client{Timeout: 180 * time.Second},
	}
}

func (d *MagpieBridgeDriver) ID() string               { return "driver-magpie-bridge" }
func (d *MagpieBridgeDriver) Kind() host.PluginKind    { return host.KindDriver }
func (d *MagpieBridgeDriver) Requires() []host.ServiceID { return nil }
func (d *MagpieBridgeDriver) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceUpstreamDriver, seams.UpstreamDriver(d))
	return nil
}
func (d *MagpieBridgeDriver) Start(context.Context) error { return nil }
func (d *MagpieBridgeDriver) Stop(context.Context) error  { return nil }
func (d *MagpieBridgeDriver) DriverID() string            { return "magpie_bridge" }

func (d *MagpieBridgeDriver) Dispatch(ctx context.Context, req seams.DispatchRequest) (*seams.DispatchResponse, error) {
	if d.HostURL == "" {
		return nil, fmt.Errorf("plugin-host url not configured")
	}
	flatHeaders := make(map[string]string, len(req.Headers))
	for k, vals := range req.Headers {
		if len(vals) > 0 {
			flatHeaders[k] = vals[0]
		}
	}
	pkgName := ""
	subProv := ""
	pluginOpts := map[string]any{}
	if req.Target.Metadata != nil {
		pkgName = req.Target.Metadata["plugin_package"]
		subProv = req.Target.Metadata["sub_provider"]
		if rawOpts := req.Target.Metadata["plugin_options"]; rawOpts != "" {
			_ = json.Unmarshal([]byte(rawOpts), &pluginOpts)
		}
	}

	envelope := map[string]any{
		"request_id":     req.RequestID,
		"plugin_id":      req.Target.PluginID,
		"plugin_package": pkgName,
		"provider_id":    subProv,
		"model":          req.Target.UpstreamModel,
		"wire":           req.Target.WireProtocol,
		"path":           req.Path,
		"stream":         req.Stream,
		"base_url":       req.Target.BaseURL,
		"headers":        flatHeaders,
		"plugin_options": pluginOpts,
		"credentials": map[string]string{
			"api_key": req.Target.APIKey,
			"raw":     req.Target.APIKey,
		},
		"metadata": req.Target.Metadata,
		"body":     json.RawMessage(req.Body),
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, d.HostURL+"/invoke/provider", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if d.HostToken != "" {
		httpReq.Header.Set("X-Plugin-Host-Token", d.HostToken)
	}
	resp, err := d.client.Do(httpReq)
	if err != nil {
		return nil, err
	}

	// If the real Magpie plugin silently refreshed an OAuth token during this request, persist it immediately!
	if b64 := resp.Header.Get("X-Owlay-Refreshed-Auth"); b64 != "" && d.OnAuthRefreshed != nil {
		if decoded, decErr := base64.StdEncoding.DecodeString(b64); decErr == nil && len(decoded) > 0 {
			go d.OnAuthRefreshed(req.Target.ID, string(decoded))
		}
		resp.Header.Del("X-Owlay-Refreshed-Auth")
	}

	return &seams.DispatchResponse{
		StatusCode: resp.StatusCode,
		Headers:    resp.Header,
		Body:       resp.Body,
	}, nil
}

// RunMiddlewareHook executes a Tier 2 real Magpie community middleware hook with fail-safe fallback.
func (d *MagpieBridgeDriver) RunMiddlewareHook(ctx context.Context, pluginID, pkgName, phase string, body []byte, options map[string]any, state map[string]any) ([]byte, error) {
	if d.HostURL == "" {
		return body, nil
	}
	hookCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, _ := json.Marshal(map[string]any{
		"plugin_id": pluginID,
		"package":   pkgName,
		"phase":     phase,
		"body":      json.RawMessage(body),
		"options":   options,
		"state":     state,
	})
	httpReq, err := http.NewRequestWithContext(hookCtx, http.MethodPost, d.HostURL+"/magpie/middleware", bytes.NewReader(raw))
	if err != nil {
		return body, nil
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if d.HostToken != "" {
		httpReq.Header.Set("X-Plugin-Host-Token", d.HostToken)
	}
	resp, err := d.client.Do(httpReq)
	if err != nil {
		return body, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return body, nil
	}
	var out struct {
		Modified bool            `json:"modified"`
		Body     json.RawMessage `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || !out.Modified || len(out.Body) == 0 {
		return body, nil
	}
	return out.Body, nil
}
