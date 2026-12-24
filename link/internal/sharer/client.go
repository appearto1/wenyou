package sharer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"mtsec/kernel/seams"
	"mtsec/kernel/security"
	"mtsec/kernel/tunnel"
	"mtsec/link/internal/pluginmgr"
	"mtsec/link/internal/store"
)

type Status struct {
	Running         bool      `json:"running"`
	NodeID          string    `json:"node_id"`
	Draining        bool      `json:"draining"`
	ActiveStreams   int       `json:"active_streams"`
	ServedRequests  int64     `json:"served_requests"`
	SharedModels    []string  `json:"shared_models"`
	ConnectedSince  time.Time `json:"connected_since,omitempty"`
	LastError       string    `json:"last_error,omitempty"`
}

// Client connects Link to the Cloud Relay Station's EdgeHub over a multiplexed WSS reverse tunnel.
// Sharer upstream credentials NEVER leave the local machine; dev_unsigned plugins are strictly rejected.
type Client struct {
	store     *store.Store
	plugins   *pluginmgr.Manager
	drivers   map[string]seams.UpstreamDriver
	logger    *slog.Logger

	mu             sync.RWMutex
	running        bool
	draining       bool
	conn           *tunnel.Conn
	cancel         context.CancelFunc
	connectedSince time.Time
	servedRequests int64
	sharedModels   []string
	lastErr        string
	inFlightCancel map[string]context.CancelFunc
	paceMu         sync.Mutex
	lastDispatch   time.Time
}

func NewClient(st *store.Store, pm *pluginmgr.Manager, drivers map[string]seams.UpstreamDriver, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		store:          st,
		plugins:        pm,
		drivers:        drivers,
		logger:         logger,
		inFlightCancel: make(map[string]context.CancelFunc),
	}
}

func (c *Client) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	active := 0
	if c.conn != nil {
		active = c.conn.ActiveStreams()
	}
	st := c.store.Snapshot()
	return Status{
		Running:        c.running,
		NodeID:         st.Share.NodeID,
		Draining:       c.draining,
		ActiveStreams:  active,
		ServedRequests: c.servedRequests,
		SharedModels:   slices.Clone(c.sharedModels),
		ConnectedSince: c.connectedSince,
		LastError:      c.lastErr,
	}
}

// Start verifies local compliance & plugin trust, connects to /edge/tunnel, and begins serving shared requests.
func (c *Client) Start(ctx context.Context) error {
	st := c.store.Snapshot()
	if st.LinkToken == "" {
		return errors.New("must login to cloud account before starting shared node mode")
	}
	if st.EnterpriseLock {
		return errors.New("shared node mode is disabled under enterprise compliance lock")
	}

	// Build eligible shared provider list (HARD SECURITY CHECK: reject any dev_unsigned or killed plugin!)
	killMap := make(map[string]bool, len(st.CloudKillList))
	for _, k := range st.CloudKillList {
		killMap[k] = true
	}
	pluginByID := make(map[string]seams.PluginManifest, len(st.InstalledPlugins))
	for _, p := range st.InstalledPlugins {
		pluginByID[p.ID] = p
	}

	var verifiedManifests []seams.PluginManifest
	var providers []store.LocalProvider
	var models []string
	var wires []seams.WireProtocol

	for _, lp := range st.LocalProviders {
		if !lp.Enabled {
			continue
		}
		if len(st.Share.SharedProviderIDs) > 0 && !slices.Contains(st.Share.SharedProviderIDs, lp.ID) {
			continue
		}
		// Reject unsigned dev plugins!
		if lp.PluginTrust == seams.TrustDevUnsigned {
			return security.ErrUnsignedSharedDenied
		}
		if lp.PluginID != "" {
			if pm, ok := pluginByID[lp.PluginID]; ok {
				if err := security.EnforcePluginPolicy(pm, true, st.EnterpriseLock, killMap); err != nil {
					return err
				}
				verifiedManifests = append(verifiedManifests, pm)
			}
		}
		providers = append(providers, lp)
		for _, m := range lp.Models {
			if !slices.Contains(models, m) {
				models = append(models, m)
			}
		}
		if lp.WireProtocol != "" && !slices.Contains(wires, lp.WireProtocol) {
			wires = append(wires, lp.WireProtocol)
		}
	}
	if len(providers) == 0 {
		return errors.New("no eligible signed local providers configured for sharing")
	}

	nodeID := st.Share.NodeID
	if nodeID == "" {
		nodeID = "node_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
		_ = c.store.Update(func(s *store.State) error {
			s.Share.NodeID = nodeID
			s.Share.Enabled = true
			return nil
		})
	}

	wsURL, err := buildTunnelWSURL(st.CloudURL)
	if err != nil {
		return err
	}
	hdr := http.Header{"Authorization": []string{"Bearer " + st.LinkToken}}
	wsConn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL, hdr)
	if err != nil {
		return err
	}
	tc := tunnel.NewConn(wsConn)

	// Send Hello with verified manifests & local pace/concurrency guardrails.
	hello := tunnel.HelloPayload{
		NodeID:          nodeID,
		DeviceID:        st.DeviceID,
		LinkVersion:     "1.0.0",
		Models:          models,
		WireProtocols:   wires,
		MaxConcurrency:  max(1, st.Share.MaxConcurrency),
		HourlyTokenCap:  st.Share.HourlyTokenCap,
		PaceMillis:      st.Share.PaceMillis,
		VerifiedPlugins: verifiedManifests,
	}
	if err := tc.Send(tunnel.FrameHello, "", hello); err != nil {
		_ = tc.Close()
		return err
	}
	ackFrame, err := tc.ReadFrame()
	if err != nil || ackFrame.Type != tunnel.FrameHelloAck {
		_ = tc.Close()
		return errors.New("edge hub handshake failed")
	}
	var ack tunnel.HelloAckPayload
	if err := jsonUnmarshal(ackFrame.Payload, &ack); err != nil || !ack.Accepted {
		_ = tc.Close()
		return errors.New("edge hub rejected node: " + ack.Reason)
	}
	if len(ack.KillPluginIDs) > 0 && c.plugins != nil {
		c.plugins.ApplyKillList(ack.KillPluginIDs)
	}

	runCtx, cancel := context.WithCancel(context.Background())
	c.mu.Lock()
	c.running = true
	c.draining = false
	c.conn = tc
	c.cancel = cancel
	c.connectedSince = time.Now().UTC()
	c.sharedModels = models
	c.lastErr = ""
	c.mu.Unlock()

	tc.OnPolicyPush = func(p tunnel.PolicyPushPayload) {
		if len(p.KillPluginIDs) > 0 && c.plugins != nil {
			c.plugins.ApplyKillList(p.KillPluginIDs)
		}
		if p.EnterpriseLock {
			_ = c.store.Update(func(s *store.State) error {
				s.EnterpriseLock = true
				s.MaskingEnabled = true
				return nil
			})
			_ = c.StopGracefully(3 * time.Second)
		}
	}

	tc.OnCancel = func(streamID string) {
		c.mu.Lock()
		if fn, ok := c.inFlightCancel[streamID]; ok {
			fn()
			delete(c.inFlightCancel, streamID)
		}
		c.mu.Unlock()
	}

	tc.OnRequest = func(loopCtx context.Context, streamID string, req tunnel.ReqOpenPayload) {
		c.handleIncomingStream(loopCtx, tc, providers, st.Share.PaceMillis, streamID, req)
	}

	// Heartbeat loop
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-tc.Done():
				return
			case <-ticker.C:
				c.mu.RLock()
				dr := c.draining
				c.mu.RUnlock()
				_ = tc.Send(tunnel.FrameHeartbeat, "", tunnel.HeartbeatPayload{
					ActiveStreams: tc.ActiveStreams(),
					QuotaRatio:    1.0,
					Draining:      dr,
				})
			}
		}
	}()

	// Main serve loop
	go func() {
		err := tc.ServeLoop(runCtx)
		c.mu.Lock()
		c.running = false
		c.conn = nil
		if err != nil && runCtx.Err() == nil {
			c.lastErr = err.Error()
		}
		c.mu.Unlock()
	}()

	return nil
}

// StopGracefully emits a DRAIN frame first so in-flight buyer SSE streams finish cleanly before disconnect.
func (c *Client) StopGracefully(wait time.Duration) error {
	c.mu.Lock()
	tc := c.conn
	cancel := c.cancel
	c.draining = true
	c.mu.Unlock()

	if tc == nil {
		return nil
	}
	_ = tc.SignalDrain()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if tc.ActiveStreams() == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if cancel != nil {
		cancel()
	}
	return tc.Close()
}

func (c *Client) handleIncomingStream(parent context.Context, tc *tunnel.Conn, providers []store.LocalProvider, paceMs int64, streamID string, req tunnel.ReqOpenPayload) {
	// Pace Control: gently space requests to protect the sharer's upstream account from rate-limit bans.
	if paceMs > 0 {
		c.paceMu.Lock()
		wait := time.Until(c.lastDispatch.Add(time.Duration(paceMs) * time.Millisecond))
		if wait > 0 {
			time.Sleep(wait)
		}
		c.lastDispatch = time.Now()
		c.paceMu.Unlock()
	}

	var chosen *store.LocalProvider
	for i := range providers {
		if slices.Contains(providers[i].Models, req.Model) || slices.Contains(providers[i].Models, "*") {
			chosen = &providers[i]
			break
		}
	}
	if chosen == nil {
		_ = tc.Send(tunnel.FrameResErr, streamID, tunnel.ResErrPayload{
			StatusCode: http.StatusNotFound,
			Code:       "model_not_served",
			Message:    "model not available on this edge node",
		})
		return
	}
	drv, ok := c.drivers[chosen.DriverID]
	if !ok {
		drv = c.drivers["native_http"]
	}
	if drv == nil {
		_ = tc.Send(tunnel.FrameResErr, streamID, tunnel.ResErrPayload{
			StatusCode: http.StatusInternalServerError,
			Code:       "driver_missing",
			Message:    "local upstream driver unavailable",
		})
		return
	}

	reqCtx, cancel := context.WithCancel(parent)
	c.mu.Lock()
	c.inFlightCancel[streamID] = cancel
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		delete(c.inFlightCancel, streamID)
		c.servedRequests++
		c.mu.Unlock()
	}()

	resp, err := drv.Dispatch(reqCtx, seams.DispatchRequest{
		RequestID: streamID,
		Target: seams.UpstreamTarget{
			ID:            chosen.ID,
			Name:          chosen.Name,
			DriverID:      chosen.DriverID,
			WireProtocol:  chosen.WireProtocol,
			BaseURL:       chosen.BaseURL,
			APIKey:        chosen.APIKey, // Credentials stay 100% local!
			UpstreamModel: req.Model,
			PluginID:      chosen.PluginID,
		},
		Method:  req.Method,
		Path:    req.Path,
		Headers: tunnel.MapToHeader(req.Headers),
		Body:    req.Body,
		Stream:  req.Stream,
	})
	if err != nil {
		_ = tc.Send(tunnel.FrameResErr, streamID, tunnel.ResErrPayload{
			StatusCode: http.StatusBadGateway,
			Code:       "local_dispatch_error",
			Message:    err.Error(),
		})
		return
	}
	defer resp.Body.Close()

	_ = tc.Send(tunnel.FrameResHead, streamID, tunnel.ResHeadPayload{
		StatusCode: resp.StatusCode,
		Headers:    tunnel.HeaderToMap(resp.Headers),
	})

	buf := make([]byte, 16*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			if sendErr := tc.Send(tunnel.FrameResChunk, streamID, tunnel.ResChunkPayload{Data: chunk}); sendErr != nil {
				return
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				_ = tc.Send(tunnel.FrameResErr, streamID, tunnel.ResErrPayload{
					StatusCode: http.StatusBadGateway,
					Code:       "stream_read_error",
					Message:    rerr.Error(),
				})
				return
			}
			break
		}
	}
	_ = tc.Send(tunnel.FrameResEnd, streamID, tunnel.ResEndPayload{})
}

func buildTunnelWSURL(cloudURL string) (string, error) {
	u, err := url.Parse(strings.TrimRight(cloudURL, "/"))
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	default:
		u.Scheme = "ws"
	}
	u.Path = "/edge/tunnel"
	return u.String(), nil
}
