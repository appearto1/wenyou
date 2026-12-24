package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"mtsec/kernel/seams"
)

// FrameType defines multiplexed control and stream frames carried over a single WSS connection.
type FrameType string

const (
	FrameHello        FrameType = "hello"
	FrameHelloAck     FrameType = "hello_ack"
	FrameHeartbeat    FrameType = "heartbeat"
	FrameHeartbeatAck FrameType = "heartbeat_ack"
	FrameDrain        FrameType = "drain"
	FramePolicyPush   FrameType = "policy_push"
	FrameReqOpen      FrameType = "req_open"
	FrameReqCancel    FrameType = "req_cancel"
	FrameResHead      FrameType = "res_head"
	FrameResChunk     FrameType = "res_chunk"
	FrameResEnd       FrameType = "res_end"
	FrameResErr       FrameType = "res_err"
)

type Frame struct {
	Type     FrameType       `json:"type"`
	StreamID string          `json:"stream_id,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}

type HelloPayload struct {
	NodeID          string                 `json:"node_id"`
	AccountID       string                 `json:"account_id"`
	DeviceID        string                 `json:"device_id"`
	LinkVersion     string                 `json:"link_version"`
	Models          []string               `json:"models"`
	WireProtocols   []seams.WireProtocol   `json:"wire_protocols"`
	MaxConcurrency  int                    `json:"max_concurrency"`
	HourlyTokenCap  int64                  `json:"hourly_token_cap"`
	PaceMillis      int64                  `json:"pace_millis"`
	VerifiedPlugins []seams.PluginManifest `json:"verified_plugins"`
}

type HelloAckPayload struct {
	Accepted      bool     `json:"accepted"`
	Reason        string   `json:"reason,omitempty"`
	KillPluginIDs []string `json:"kill_plugin_ids,omitempty"`
}

type HeartbeatPayload struct {
	ActiveStreams int     `json:"active_streams"`
	QuotaRatio    float64 `json:"quota_ratio"`
	Draining      bool    `json:"draining"`
	OnBattery     bool    `json:"on_battery"`
}

type PolicyPushPayload struct {
	KillPluginIDs  []string `json:"kill_plugin_ids,omitempty"`
	EnterpriseLock bool     `json:"enterprise_lock"`
	Message        string   `json:"message,omitempty"`
}

type ReqOpenPayload struct {
	Model   string            `json:"model"`
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    []byte            `json:"body"`
	Stream  bool              `json:"stream"`
}

type ResHeadPayload struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers,omitempty"`
}

type ResChunkPayload struct {
	Data []byte `json:"data"`
}

type ResEndPayload struct {
	ReportedUsage *seams.Usage `json:"reported_usage,omitempty"`
}

type ResErrPayload struct {
	StatusCode int    `json:"status_code"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

// Stream represents one multiplexed request/response channel over a Conn.
type Stream struct {
	ID       string
	conn     *Conn
	headCh   chan ResHeadPayload
	chunkCh  chan []byte
	endUsage atomic.Pointer[seams.Usage]
	errCh    chan ResErrPayload
	done     chan struct{}
	once     sync.Once
}

func newStream(id string, c *Conn) *Stream {
	return &Stream{
		ID:      id,
		conn:    c,
		headCh:  make(chan ResHeadPayload, 1),
		chunkCh: make(chan []byte, 64),
		errCh:   make(chan ResErrPayload, 1),
		done:    make(chan struct{}),
	}
}

func (s *Stream) closeDone() {
	s.once.Do(func() {
		close(s.done)
	})
}

func (s *Stream) WaitHead(ctx context.Context) (ResHeadPayload, error) {
	select {
	case h := <-s.headCh:
		return h, nil
	case e := <-s.errCh:
		return ResHeadPayload{StatusCode: e.StatusCode}, errors.New(e.Message)
	case <-s.done:
		return ResHeadPayload{}, io.EOF
	case <-ctx.Done():
		_ = s.conn.Send(FrameReqCancel, s.ID, nil)
		return ResHeadPayload{}, ctx.Err()
	}
}

func (s *Stream) ReportedUsage() *seams.Usage {
	return s.endUsage.Load()
}

// ReadCloser turns the multiplexed chunk stream into a standard io.ReadCloser for zero-copy SSE forwarding.
func (s *Stream) ReadCloser(ctx context.Context) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		for {
			select {
			case chunk, ok := <-s.chunkCh:
				if !ok {
					return
				}
				if _, err := pw.Write(chunk); err != nil {
					_ = s.conn.Send(FrameReqCancel, s.ID, nil)
					return
				}
			case e := <-s.errCh:
				_ = pw.CloseWithError(errors.New(e.Message))
				return
			case <-s.done:
				// Drain buffered chunks before EOF.
				for {
					select {
					case chunk := <-s.chunkCh:
						_, _ = pw.Write(chunk)
					default:
						return
					}
				}
			case <-ctx.Done():
				_ = s.conn.Send(FrameReqCancel, s.ID, nil)
				_ = pw.CloseWithError(ctx.Err())
				return
			}
		}
	}()
	return pr
}

// Conn manages a concurrency-safe multiplexed WebSocket reverse tunnel.
type Conn struct {
	ws        *websocket.Conn
	writeMu   sync.Mutex
	mu        sync.RWMutex
	streams   map[string]*Stream
	closed    chan struct{}
	closeOnce sync.Once
	draining  atomic.Bool

	OnRequest    func(ctx context.Context, streamID string, req ReqOpenPayload)
	OnCancel     func(streamID string)
	OnHeartbeat  func(hb HeartbeatPayload)
	OnDrain      func()
	OnPolicyPush func(p PolicyPushPayload)
}

func NewConn(ws *websocket.Conn) *Conn {
	return &Conn{
		ws:      ws,
		streams: make(map[string]*Stream),
		closed:  make(chan struct{}),
	}
}

func (c *Conn) Send(ft FrameType, streamID string, payload any) error {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		raw = b
	}
	f := Frame{Type: ft, StreamID: streamID, Payload: raw}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(15 * time.Second))
	return c.ws.WriteJSON(f)
}

func (c *Conn) ReadFrame() (Frame, error) {
	var f Frame
	err := c.ws.ReadJSON(&f)
	return f, err
}

func (c *Conn) OpenStream(streamID string, req ReqOpenPayload) (*Stream, error) {
	if c.draining.Load() {
		return nil, errors.New("edge node is draining")
	}
	st := newStream(streamID, c)
	c.mu.Lock()
	c.streams[streamID] = st
	c.mu.Unlock()
	if err := c.Send(FrameReqOpen, streamID, req); err != nil {
		c.RemoveStream(streamID)
		return nil, err
	}
	return st, nil
}

func (c *Conn) RemoveStream(streamID string) {
	c.mu.Lock()
	if st, ok := c.streams[streamID]; ok {
		st.closeDone()
		delete(c.streams, streamID)
	}
	c.mu.Unlock()
}

func (c *Conn) ActiveStreams() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.streams)
}

func (c *Conn) IsDraining() bool {
	return c.draining.Load()
}

func (c *Conn) SignalDrain() error {
	c.draining.Store(true)
	return c.Send(FrameDrain, "", nil)
}

func (c *Conn) Close() error {
	c.closeOnce.Do(func() {
		close(c.closed)
		c.mu.Lock()
		for id, st := range c.streams {
			st.closeDone()
			delete(c.streams, id)
		}
		c.mu.Unlock()
	})
	return c.ws.Close()
}

func (c *Conn) Done() <-chan struct{} {
	return c.closed
}

// ServeLoop pumps incoming multiplexed frames until connection close or context cancellation.
func (c *Conn) ServeLoop(ctx context.Context) error {
	defer c.Close()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		f, err := c.ReadFrame()
		if err != nil {
			return err
		}
		switch f.Type {
		case FrameHeartbeat:
			var hb HeartbeatPayload
			_ = json.Unmarshal(f.Payload, &hb)
			if hb.Draining {
				c.draining.Store(true)
			}
			if c.OnHeartbeat != nil {
				c.OnHeartbeat(hb)
			}
			_ = c.Send(FrameHeartbeatAck, "", nil)
		case FrameDrain:
			c.draining.Store(true)
			if c.OnDrain != nil {
				c.OnDrain()
			}
		case FramePolicyPush:
			var p PolicyPushPayload
			_ = json.Unmarshal(f.Payload, &p)
			if c.OnPolicyPush != nil {
				c.OnPolicyPush(p)
			}
		case FrameReqOpen:
			var req ReqOpenPayload
			if err := json.Unmarshal(f.Payload, &req); err == nil && c.OnRequest != nil {
				go c.OnRequest(ctx, f.StreamID, req)
			}
		case FrameReqCancel:
			if c.OnCancel != nil {
				c.OnCancel(f.StreamID)
			}
		case FrameResHead:
			var h ResHeadPayload
			_ = json.Unmarshal(f.Payload, &h)
			c.mu.RLock()
			st := c.streams[f.StreamID]
			c.mu.RUnlock()
			if st != nil {
				select {
				case st.headCh <- h:
				default:
				}
			}
		case FrameResChunk:
			var ck ResChunkPayload
			_ = json.Unmarshal(f.Payload, &ck)
			c.mu.RLock()
			st := c.streams[f.StreamID]
			c.mu.RUnlock()
			if st != nil {
				select {
				case st.chunkCh <- ck.Data:
				case <-st.done:
				}
			}
		case FrameResEnd:
			var end ResEndPayload
			_ = json.Unmarshal(f.Payload, &end)
			c.mu.Lock()
			st := c.streams[f.StreamID]
			if st != nil {
				if end.ReportedUsage != nil {
					st.endUsage.Store(end.ReportedUsage)
				}
				st.closeDone()
				delete(c.streams, f.StreamID)
			}
			c.mu.Unlock()
		case FrameResErr:
			var re ResErrPayload
			_ = json.Unmarshal(f.Payload, &re)
			c.mu.Lock()
			st := c.streams[f.StreamID]
			if st != nil {
				select {
				case st.errCh <- re:
				default:
				}
				st.closeDone()
				delete(c.streams, f.StreamID)
			}
			c.mu.Unlock()
		}
	}
}

// HeaderToMap flattens selected HTTP headers for compact tunnel frames.
func HeaderToMap(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, vals := range h {
		if len(vals) > 0 {
			out[k] = vals[0]
		}
	}
	return out
}

func MapToHeader(m map[string]string) http.Header {
	h := make(http.Header, len(m))
	for k, v := range m {
		h.Set(k, v)
	}
	return h
}
