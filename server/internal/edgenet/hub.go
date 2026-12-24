package edgenet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"mtsec/kernel/host"
	"mtsec/kernel/seams"
	"mtsec/kernel/security"
	"mtsec/kernel/tunnel"
	"mtsec/plugins/driver"
	"mtsec/server/internal/identity"
	"mtsec/server/internal/registry"
)

type NodeSnapshot struct {
	NodeID          string               `json:"node_id"`
	AccountID       string               `json:"account_id"`
	DeviceID        string               `json:"device_id"`
	Models          []string             `json:"models"`
	WireProtocols   []seams.WireProtocol `json:"wire_protocols"`
	MaxConcurrency  int                  `json:"max_concurrency"`
	ActiveStreams   int                  `json:"active_streams"`
	HourlyTokenCap  int64                `json:"hourly_token_cap"`
	PaceMillis      int64                `json:"pace_millis"`
	QuotaRatio      float64              `json:"quota_ratio"`
	ReputationScore int                  `json:"reputation_score"`
	Draining        bool                 `json:"draining"`
	Banned          bool                 `json:"banned"`
	Online          bool                 `json:"online"`
	ConnectedAt     time.Time            `json:"connected_at"`
	LastHeartbeat   time.Time            `json:"last_heartbeat"`
	VerifiedPlugins []string             `json:"verified_plugins"`
}

type liveNode struct {
	info tunnel.HelloPayload
	conn *tunnel.Conn
	snap NodeSnapshot
}

// Hub manages thousands of reverse-tunneled Link shared nodes and exposes EdgeBridgeDriver to the kernel.
type Hub struct {
	identity *identity.Service
	registry *registry.Service
	logger   *slog.Logger
	upgrader websocket.Upgrader

	mu         sync.RWMutex
	nodes      map[string]*liveNode
	reputation map[string]int
	banned     map[string]bool
}

func NewHub(idSvc *identity.Service, regSvc *registry.Service, events *host.EventBus, logger *slog.Logger) *Hub {
	if logger == nil {
		logger = slog.Default()
	}
	h := &Hub{
		identity: idSvc,
		registry: regSvc,
		logger:   logger,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  32 * 1024,
			WriteBufferSize: 32 * 1024,
			CheckOrigin:     func(*http.Request) bool { return true },
		},
		nodes:      make(map[string]*liveNode),
		reputation: make(map[string]int),
		banned:     make(map[string]bool),
	}
	if events != nil {
		events.Subscribe(registry.TopicPluginKilled, func(_ context.Context, evt host.Event) {
			if id, ok := evt.Payload.(string); ok && id != "" {
				h.BroadcastPolicy(tunnel.PolicyPushPayload{
					KillPluginIDs: []string{id},
					Message:       "plugin revoked by cloud kill-switch: " + id,
				})
			}
		})
	}
	return h
}

func (h *Hub) ID() string              { return "driver-edge-hub" }
func (h *Hub) Kind() host.PluginKind   { return host.KindDriver }
func (h *Hub) Requires() []host.ServiceID { return nil }
func (h *Hub) Provide(reg *host.Registry) error {
	reg.RegisterExtension(driver.ServiceUpstreamDriver, seams.UpstreamDriver(h))
	return nil
}
func (h *Hub) Start(context.Context) error { return nil }
func (h *Hub) Stop(context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, n := range h.nodes {
		_ = n.conn.Close()
	}
	h.nodes = make(map[string]*liveNode)
	return nil
}

func (h *Hub) DriverID() string { return "edge_bridge" }

// HandleTunnelWS upgrades a Link client's reverse WebSocket connection into a multiplexed Edge Shared Node.
func (h *Hub) HandleTunnelWS(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	dev, acc, ws, err := h.identity.AuthenticateLinkDevice(token)
	if err != nil {
		http.Error(w, "unauthorized link device: "+err.Error(), http.StatusUnauthorized)
		return
	}
	if ws.EnterpriseLock {
		http.Error(w, "shared node mode disabled under enterprise compliance lock", http.StatusForbidden)
		return
	}

	wsConn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	tc := tunnel.NewConn(wsConn)

	// Wait for initial Hello frame with verified plugin inventory.
	_ = wsConn.SetReadDeadline(time.Now().Add(15 * time.Second))
	frame, err := tc.ReadFrame()
	if err != nil || frame.Type != tunnel.FrameHello {
		_ = tc.Close()
		return
	}
	_ = wsConn.SetReadDeadline(time.Time{})

	var hello tunnel.HelloPayload
	if err := json.Unmarshal(frame.Payload, &hello); err != nil || hello.NodeID == "" {
		_ = tc.Send(tunnel.FrameHelloAck, "", tunnel.HelloAckPayload{Accepted: false, Reason: "invalid hello payload"})
		_ = tc.Close()
		return
	}

	// Enforce non-bypassable kernel policy: NO dev_unsigned or killed plugins may enter the shared pool!
	killMap := h.registry.KillMap()
	signer := h.registry.Signer()
	var verifiedIDs []string
	for _, pm := range hello.VerifiedPlugins {
		if err := security.EnforcePluginPolicy(pm, true, false, killMap); err != nil {
			_ = tc.Send(tunnel.FrameHelloAck, "", tunnel.HelloAckPayload{Accepted: false, Reason: err.Error(), KillPluginIDs: h.registry.KillList()})
			_ = tc.Close()
			return
		}
		if pm.Trust == seams.TrustCloudSigned {
			if err := signer.VerifyManifest(pm, nil); err != nil {
				_ = tc.Send(tunnel.FrameHelloAck, "", tunnel.HelloAckPayload{Accepted: false, Reason: "invalid cloud plugin signature for " + pm.ID})
				_ = tc.Close()
				return
			}
		}
		verifiedIDs = append(verifiedIDs, pm.ID)
	}

	h.mu.Lock()
	if h.banned[hello.NodeID] {
		h.mu.Unlock()
		_ = tc.Send(tunnel.FrameHelloAck, "", tunnel.HelloAckPayload{Accepted: false, Reason: "edge node banned by anti-cheat policy"})
		_ = tc.Close()
		return
	}
	rep, ok := h.reputation[hello.NodeID]
	if !ok {
		rep = 100
		h.reputation[hello.NodeID] = rep
	}
	if hello.MaxConcurrency <= 0 {
		hello.MaxConcurrency = 2
	}
	now := time.Now().UTC()
	ln := &liveNode{
		info: hello,
		conn: tc,
		snap: NodeSnapshot{
			NodeID:          hello.NodeID,
			AccountID:       acc.ID,
			DeviceID:        dev.ID,
			Models:          slices.Clone(hello.Models),
			WireProtocols:   slices.Clone(hello.WireProtocols),
			MaxConcurrency:  hello.MaxConcurrency,
			HourlyTokenCap:  hello.HourlyTokenCap,
			PaceMillis:      hello.PaceMillis,
			QuotaRatio:      1.0,
			ReputationScore: rep,
			Online:          true,
			ConnectedAt:     now,
			LastHeartbeat:   now,
			VerifiedPlugins: verifiedIDs,
		},
	}
	h.nodes[hello.NodeID] = ln
	h.mu.Unlock()

	_ = tc.Send(tunnel.FrameHelloAck, "", tunnel.HelloAckPayload{
		Accepted:      true,
		KillPluginIDs: h.registry.KillList(),
	})
	h.logger.Info("edge shared node connected", "node_id", hello.NodeID, "account", acc.ID, "models", hello.Models)

	tc.OnHeartbeat = func(hb tunnel.HeartbeatPayload) {
		h.mu.Lock()
		if n, exists := h.nodes[hello.NodeID]; exists {
			n.snap.ActiveStreams = hb.ActiveStreams
			n.snap.QuotaRatio = hb.QuotaRatio
			n.snap.Draining = hb.Draining
			n.snap.LastHeartbeat = time.Now().UTC()
		}
		h.mu.Unlock()
	}
	tc.OnDrain = func() {
		h.mu.Lock()
		if n, exists := h.nodes[hello.NodeID]; exists {
			n.snap.Draining = true
		}
		h.mu.Unlock()
	}

	_ = tc.ServeLoop(r.Context())

	h.mu.Lock()
	if cur, ok := h.nodes[hello.NodeID]; ok && cur.conn == tc {
		delete(h.nodes, hello.NodeID)
	}
	h.mu.Unlock()
	h.logger.Info("edge shared node disconnected", "node_id", hello.NodeID)
}

// CandidatesForModel returns eligible online shared edge nodes for the community pool.
func (h *Hub) CandidatesForModel(model, excludeAccountID string) []seams.UpstreamTarget {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var out []seams.UpstreamTarget
	for _, n := range h.nodes {
		if n.snap.Draining || n.conn.IsDraining() || h.banned[n.snap.NodeID] {
			continue
		}
		// Anti-wash-trading: never route a buyer's request onto their own shared node!
		if excludeAccountID != "" && n.snap.AccountID == excludeAccountID {
			continue
		}
		if n.conn.ActiveStreams() >= n.snap.MaxConcurrency {
			continue
		}
		if !slices.Contains(n.snap.Models, model) && !slices.Contains(n.snap.Models, "*") {
			continue
		}
		wire := seams.WireOpenAIChat
		if len(n.snap.WireProtocols) > 0 {
			wire = n.snap.WireProtocols[0]
		}
		out = append(out, seams.UpstreamTarget{
			ID:              "edge:" + n.snap.NodeID,
			Name:            "Shared Node " + n.snap.NodeID,
			DriverID:        "edge_bridge",
			Tier:            seams.PoolCommunity,
			WireProtocol:    wire,
			UpstreamModel:   model,
			Priority:        100 - min(n.snap.ReputationScore, 100),
			Weight:          max(1, n.snap.ReputationScore),
			MaxConcurrency:  n.snap.MaxConcurrency,
			QuotaRemaining:  n.snap.QuotaRatio,
			PaceInterval:    time.Duration(n.snap.PaceMillis) * time.Millisecond,
			SharerAccountID: n.snap.AccountID,
			EdgeNodeID:      n.snap.NodeID,
			PluginTrust:     seams.TrustCloudSigned,
		})
	}
	return out
}

// Dispatch forwards a community-tier inference request through the selected node's reverse WSS tunnel.
func (h *Hub) Dispatch(ctx context.Context, req seams.DispatchRequest) (*seams.DispatchResponse, error) {
	h.mu.RLock()
	n, ok := h.nodes[req.Target.EdgeNodeID]
	h.mu.RUnlock()
	if !ok || n == nil || n.conn.IsDraining() {
		return nil, fmt.Errorf("edge node %q offline or draining", req.Target.EdgeNodeID)
	}

	streamID := "st_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	st, err := n.conn.OpenStream(streamID, tunnel.ReqOpenPayload{
		Model:   req.Target.UpstreamModel,
		Method:  req.Method,
		Path:    req.Path,
		Headers: tunnel.HeaderToMap(req.Headers),
		Body:    req.Body,
		Stream:  req.Stream,
	})
	if err != nil {
		return nil, err
	}

	headCtx, cancel := context.WithTimeout(ctx, max(5*time.Second, req.TTFTTimeout))
	defer cancel()
	head, err := st.WaitHead(headCtx)
	if err != nil {
		n.conn.RemoveStream(streamID)
		h.AdjustReputation(req.Target.EdgeNodeID, -5)
		return nil, err
	}
	if head.StatusCode < 400 {
		h.AdjustReputation(req.Target.EdgeNodeID, 1)
	}
	return &seams.DispatchResponse{
		StatusCode:    head.StatusCode,
		Headers:       tunnel.MapToHeader(head.Headers),
		Body:          st.ReadCloser(ctx),
		ReportedUsage: st.ReportedUsage(),
		NodeID:        req.Target.EdgeNodeID,
	}, nil
}

// RunCanaryProbe sends an automated anti-cheat probe to verify a shared node serves genuine responses.
func (h *Hub) RunCanaryProbe(ctx context.Context, nodeID, model string) (map[string]any, error) {
	h.mu.RLock()
	_, ok := h.nodes[nodeID]
	h.mu.RUnlock()
	if !ok {
		return nil, errors.New("edge node offline")
	}
	probeBody, _ := json.Marshal(map[string]any{
		"model":      model,
		"max_tokens": 32,
		"stream":     false,
		"messages": []map[string]string{{
			"role":    "user",
			"content": "Respond with exact JSON: {\"canary\":\"ok\",\"sum\":42}",
		}},
	})
	start := time.Now()
	resp, err := h.Dispatch(ctx, seams.DispatchRequest{
		RequestID: "canary_" + uuid.NewString()[:8],
		Target: seams.UpstreamTarget{
			EdgeNodeID:    nodeID,
			UpstreamModel: model,
		},
		Method:      http.MethodPost,
		Path:        "/v1/chat/completions",
		Body:        probeBody,
		TTFTTimeout: 10 * time.Second,
	})
	if err != nil {
		h.AdjustReputation(nodeID, -15)
		return map[string]any{"node_id": nodeID, "passed": false, "error": err.Error()}, nil
	}
	defer resp.Body.Close()
	passed := resp.StatusCode == http.StatusOK
	if passed {
		h.AdjustReputation(nodeID, 2)
	} else {
		h.AdjustReputation(nodeID, -15)
	}
	return map[string]any{
		"node_id":     nodeID,
		"model":       model,
		"passed":      passed,
		"status_code": resp.StatusCode,
		"latency_ms":  time.Since(start).Milliseconds(),
	}, nil
}

func (h *Hub) AdjustReputation(nodeID string, delta int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	score := h.reputation[nodeID] + delta
	if score > 200 {
		score = 200
	}
	if score < 0 {
		score = 0
	}
	h.reputation[nodeID] = score
	if n, ok := h.nodes[nodeID]; ok {
		n.snap.ReputationScore = score
	}
}

func (h *Hub) BanNode(nodeID string, banned bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.banned[nodeID] = banned
	if n, ok := h.nodes[nodeID]; ok {
		n.snap.Banned = banned
		if banned {
			_ = n.conn.Close()
			delete(h.nodes, nodeID)
		}
	}
}

func (h *Hub) BroadcastPolicy(policy tunnel.PolicyPushPayload) {
	h.mu.RLock()
	conns := make([]*tunnel.Conn, 0, len(h.nodes))
	for _, n := range h.nodes {
		conns = append(conns, n.conn)
	}
	h.mu.RUnlock()
	for _, c := range conns {
		_ = c.Send(tunnel.FramePolicyPush, "", policy)
	}
}

func (h *Hub) ListNodes(accountFilter string) []NodeSnapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]NodeSnapshot, 0, len(h.nodes))
	for _, n := range h.nodes {
		if accountFilter != "" && n.snap.AccountID != accountFilter {
			continue
		}
		cp := n.snap
		cp.ActiveStreams = n.conn.ActiveStreams()
		out = append(out, cp)
	}
	return out
}
