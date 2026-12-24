package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
	"mtsec/kernel/tokenizer"
)

// AnthropicPlugin provides native /v1/messages (preserving thinking signatures & cache breakpoints)
// PLUS full Anthropic <-> Canonical SSE translation so Claude Code can invoke OpenAI/DeepSeek models.
type AnthropicPlugin struct{}

func NewAnthropicPlugin() *AnthropicPlugin { return &AnthropicPlugin{} }

func (p *AnthropicPlugin) ID() string              { return "proto-anthropic" }
func (p *AnthropicPlugin) Kind() host.PluginKind   { return host.KindProtocol }
func (p *AnthropicPlugin) Requires() []host.ServiceID { return nil }
func (p *AnthropicPlugin) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceProtocolCodec, seams.ProtocolCodec(p))
	return nil
}
func (p *AnthropicPlugin) Start(context.Context) error { return nil }
func (p *AnthropicPlugin) Stop(context.Context) error  { return nil }

func (p *AnthropicPlugin) Protocol() seams.WireProtocol { return seams.WireAnthropic }
func (p *AnthropicPlugin) CanTranslate() bool           { return true }

func (p *AnthropicPlugin) Routes() []seams.RouteBinding {
	return []seams.RouteBinding{
		{Method: http.MethodPost, Path: "/v1/messages", Kind: "inference"},
		{Method: http.MethodPost, Path: "/v1/messages/count_tokens", Kind: "count_tokens"},
	}
}

func (p *AnthropicPlugin) ExtractAPIKey(r *http.Request) string {
	if k := strings.TrimSpace(r.Header.Get("x-api-key")); k != "" {
		return k
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (p *AnthropicPlugin) ExtractMeta(r *http.Request, body []byte) (seams.RequestMeta, error) {
	var probe struct {
		Model     string            `json:"model"`
		Stream    bool              `json:"stream"`
		MaxTokens int64             `json:"max_tokens"`
		Tools     []json.RawMessage `json:"tools"`
		Thinking  json.RawMessage   `json:"thinking"`
		Metadata  struct {
			UserID string `json:"user_id"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return seams.RequestMeta{}, fmt.Errorf("invalid anthropic json: %w", err)
	}
	if strings.TrimSpace(probe.Model) == "" {
		return seams.RequestMeta{}, errors.New("missing required field: model")
	}
	session := r.Header.Get("X-Session-Id")
	if session == "" {
		session = probe.Metadata.UserID
	}
	hdr := make(http.Header)
	for _, k := range []string{"anthropic-version", "anthropic-beta"} {
		if v := r.Header.Get(k); v != "" {
			hdr.Set(k, v)
		}
	}
	if hdr.Get("anthropic-version") == "" {
		hdr.Set("anthropic-version", "2023-06-01")
	}
	return seams.RequestMeta{
		Protocol:          seams.WireAnthropic,
		Model:             strings.TrimSpace(probe.Model),
		Stream:            probe.Stream,
		SessionKey:        session,
		EstimatedInputTok: tokenizer.EstimateTokens(body),
		MaxOutputTokens:   probe.MaxTokens,
		HasTools:          len(probe.Tools) > 0,
		HasThinking:       len(probe.Thinking) > 0,
		HasCacheControl:   bytes.Contains(body, []byte(`"cache_control"`)),
		PassThroughHeader: hdr,
	}, nil
}

func (p *AnthropicPlugin) RewriteModel(body []byte, targetModel string) ([]byte, error) {
	return rewriteTopLevelModel(body, targetModel)
}

type anthropicUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreation            *struct {
		Ephemeral5mInputTokens int64 `json:"ephemeral_5m_input_tokens"`
		Ephemeral1hInputTokens int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

func (p *AnthropicPlugin) SniffUsage(data []byte, isStream bool) seams.Usage {
	if isStream {
		data = stripSSEDataPrefix(data)
		if len(data) == 0 {
			return seams.Usage{}
		}
	}
	var env struct {
		Type    string          `json:"type"`
		Usage   *anthropicUsage `json:"usage"`
		Message *struct {
			Usage *anthropicUsage `json:"usage"`
		} `json:"message"`
		Content []struct {
			Type string `json:"type"`
		} `json:"content"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return seams.Usage{}
	}
	au := env.Usage
	if au == nil && env.Message != nil {
		au = env.Message.Usage
	}
	var u seams.Usage
	if au != nil {
		u.InputTokens = au.InputTokens
		u.OutputTokens = au.OutputTokens
		u.CacheReadTokens = au.CacheReadInputTokens
		if au.CacheCreation != nil {
			u.CacheCreation5mTokens = au.CacheCreation.Ephemeral5mInputTokens
			u.CacheCreation1hTokens = au.CacheCreation.Ephemeral1hInputTokens
		} else if au.CacheCreationInputTokens > 0 {
			u.CacheCreation5mTokens = au.CacheCreationInputTokens
		}
	}
	for _, blk := range env.Content {
		if blk.Type == "tool_use" || blk.Type == "server_tool_use" {
			u.ToolCalls++
		}
	}
	return u
}

func (p *AnthropicPlugin) FormatError(statusCode int, code, message string) (string, []byte) {
	errType := "api_error"
	switch statusCode {
	case http.StatusBadRequest:
		errType = "invalid_request_error"
	case http.StatusUnauthorized:
		errType = "authentication_error"
	case http.StatusForbidden, http.StatusPaymentRequired:
		errType = "permission_error"
	case http.StatusTooManyRequests:
		errType = "rate_limit_error"
	case http.StatusServiceUnavailable:
		errType = "overloaded_error"
	}
	b, _ := json.Marshal(map[string]any{
		"type": "error",
		"error": map[string]any{
			"type":    errType,
			"message": fmt.Sprintf("[%s] %s", code, message),
		},
	})
	return "application/json", b
}

func (p *AnthropicPlugin) ToCanonical(body []byte) (seams.CanonicalRequest, error) {
	var req struct {
		Model       string   `json:"model"`
		System      any      `json:"system"`
		MaxTokens   int64    `json:"max_tokens"`
		Temperature *float64 `json:"temperature"`
		Stream      bool     `json:"stream"`
		Messages    []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"input_schema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return seams.CanonicalRequest{}, err
	}
	out := seams.CanonicalRequest{
		Model:       req.Model,
		System:      flattenTextContent(req.System),
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		Stream:      req.Stream,
	}
	for _, m := range req.Messages {
		cm := seams.CanonicalMessage{
			Role:    m.Role,
			Content: flattenTextContent(m.Content),
		}
		if blocks, ok := m.Content.([]any); ok {
			for _, raw := range blocks {
				blk, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				switch blk["type"] {
				case "tool_use":
					argsBytes, _ := json.Marshal(blk["input"])
					cm.ToolCalls = append(cm.ToolCalls, seams.CanonicalToolCall{
						ID:        fmt.Sprint(blk["id"]),
						Name:      fmt.Sprint(blk["name"]),
						Arguments: string(argsBytes),
					})
				case "tool_result":
					out.Messages = append(out.Messages, seams.CanonicalMessage{
						Role:       "tool",
						ToolCallID: fmt.Sprint(blk["tool_use_id"]),
						Content:    flattenTextContent(blk["content"]),
					})
				}
			}
		}
		if cm.Content != "" || len(cm.ToolCalls) > 0 {
			out.Messages = append(out.Messages, cm)
		}
	}
	for _, t := range req.Tools {
		out.Tools = append(out.Tools, seams.CanonicalTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return out, nil
}

func (p *AnthropicPlugin) FromCanonical(req seams.CanonicalRequest) ([]byte, error) {
	maxTok := req.MaxTokens
	if maxTok <= 0 {
		maxTok = 4096
	}
	msgs := make([]map[string]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		role := m.Role
		if role == "tool" {
			msgs = append(msgs, map[string]any{
				"role": "user",
				"content": []map[string]any{{
					"type":        "tool_result",
					"tool_use_id": m.ToolCallID,
					"content":     m.Content,
				}},
			})
			continue
		}
		msgs = append(msgs, map[string]any{"role": role, "content": m.Content})
	}
	payload := map[string]any{
		"model":      req.Model,
		"max_tokens": maxTok,
		"messages":   msgs,
		"stream":     req.Stream,
	}
	if req.System != "" {
		payload["system"] = req.System
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			tools = append(tools, map[string]any{
				"name":         t.Name,
				"description":  t.Description,
				"input_schema": t.InputSchema,
			})
		}
		payload["tools"] = tools
	}
	return json.Marshal(payload)
}

func (p *AnthropicPlugin) ResponseToCanonical(body []byte) (seams.CanonicalResponse, error) {
	var r struct {
		ID         string `json:"id"`
		Model      string `json:"model"`
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
			ID       string `json:"id"`
			Name     string `json:"name"`
			Input    any    `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return seams.CanonicalResponse{}, err
	}
	out := seams.CanonicalResponse{
		ID:         r.ID,
		Model:      r.Model,
		StopReason: r.StopReason,
		Usage:      p.SniffUsage(body, false),
	}
	var sb strings.Builder
	for _, c := range r.Content {
		switch c.Type {
		case "text":
			sb.WriteString(c.Text)
		case "thinking":
			out.Thinking += c.Thinking
		case "tool_use":
			args, _ := json.Marshal(c.Input)
			out.ToolCalls = append(out.ToolCalls, seams.CanonicalToolCall{
				ID:        c.ID,
				Name:      c.Name,
				Arguments: string(args),
			})
		}
	}
	out.Content = sb.String()
	return out, nil
}

func (p *AnthropicPlugin) ResponseFromCanonical(resp seams.CanonicalResponse) ([]byte, error) {
	blocks := make([]map[string]any, 0, 1+len(resp.ToolCalls))
	if resp.Content != "" || len(resp.ToolCalls) == 0 {
		blocks = append(blocks, map[string]any{"type": "text", "text": resp.Content})
	}
	for _, tc := range resp.ToolCalls {
		var inp any
		_ = json.Unmarshal([]byte(tc.Arguments), &inp)
		if inp == nil {
			inp = map[string]any{}
		}
		blocks = append(blocks, map[string]any{
			"type":  "tool_use",
			"id":    tc.ID,
			"name":  tc.Name,
			"input": inp,
		})
	}
	stop := "end_turn"
	if len(resp.ToolCalls) > 0 {
		stop = "tool_use"
	} else if resp.StopReason == "length" {
		stop = "max_tokens"
	}
	respID := resp.ID
	if respID == "" {
		respID = "msg_owlay_translated"
	}
	return json.Marshal(map[string]any{
		"id":          respID,
		"type":        "message",
		"role":        "assistant",
		"model":       resp.Model,
		"content":     blocks,
		"stop_reason": stop,
		"stop_sequence": nil,
		"usage": map[string]any{
			"input_tokens":                resp.Usage.InputTokens,
			"output_tokens":               resp.Usage.OutputTokens,
			"cache_read_input_tokens":     resp.Usage.CacheReadTokens,
			"cache_creation_input_tokens": resp.Usage.CacheCreation5mTokens + resp.Usage.CacheCreation1hTokens,
		},
	})
}

func (p *AnthropicPlugin) StreamChunkToCanonical(chunk []byte) ([]seams.CanonicalStreamDelta, error) {
	raw := stripSSEDataPrefix(chunk)
	if len(raw) == 0 {
		return nil, nil
	}
	var ev struct {
		Type  string `json:"type"`
		Delta struct {
			Type       string `json:"type"`
			Text       string `json:"text"`
			Thinking   string `json:"thinking"`
			StopReason string `json:"stop_reason"`
		} `json:"delta"`
		Message struct {
			ID    string `json:"id"`
			Model string `json:"model"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		return nil, err
	}
	u := p.SniffUsage(raw, false)
	var uPtr *seams.Usage
	if u.InputTokens > 0 || u.OutputTokens > 0 || u.CacheReadTokens > 0 {
		uPtr = &u
	}
	switch ev.Type {
	case "message_start":
		return []seams.CanonicalStreamDelta{{ID: ev.Message.ID, Model: ev.Message.Model, Usage: uPtr}}, nil
	case "content_block_delta":
		return []seams.CanonicalStreamDelta{{TextDelta: ev.Delta.Text, Thinking: ev.Delta.Thinking}}, nil
	case "message_delta":
		return []seams.CanonicalStreamDelta{{FinishReason: ev.Delta.StopReason, Usage: uPtr}}, nil
	case "message_stop":
		return []seams.CanonicalStreamDelta{{Done: true}}, nil
	default:
		return nil, nil
	}
}

// StreamDeltaFromCanonical emits a valid Anthropic SSE event sequence from canonical chunks.
func (p *AnthropicPlugin) StreamDeltaFromCanonical(delta seams.CanonicalStreamDelta, state map[string]any) ([][]byte, error) {
	var out [][]byte
	started, _ := state["started"].(bool)
	blockOpen, _ := state["block_open"].(bool)

	emit := func(event string, payload any) {
		b, _ := json.Marshal(payload)
		out = append(out, []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, b)))
	}

	if !started && !delta.Done {
		state["started"] = true
		id := delta.ID
		if id == "" {
			id = "msg_translated"
		}
		emit("message_start", map[string]any{
			"type": "message_start",
			"message": map[string]any{
				"id":      id,
				"type":    "message",
				"role":    "assistant",
				"model":   delta.Model,
				"content": []any{},
				"usage":   map[string]any{"input_tokens": 0, "output_tokens": 0},
			},
		})
	}

	if delta.TextDelta != "" {
		if !blockOpen {
			state["block_open"] = true
			emit("content_block_start", map[string]any{
				"type":          "content_block_start",
				"index":         0,
				"content_block": map[string]any{"type": "text", "text": ""},
			})
		}
		emit("content_block_delta", map[string]any{
			"type":  "content_block_delta",
			"index": 0,
			"delta": map[string]any{"type": "text_delta", "text": delta.TextDelta},
		})
	}

	if delta.Usage != nil {
		state["last_usage"] = *delta.Usage
	}

	if delta.Done {
		if blockOpen {
			emit("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		}
		u, _ := state["last_usage"].(seams.Usage)
		emit("message_delta", map[string]any{
			"type":  "message_delta",
			"delta": map[string]any{"stop_reason": "end_turn"},
			"usage": map[string]any{"output_tokens": u.OutputTokens},
		})
		emit("message_stop", map[string]any{"type": "message_stop"})
	}
	return out, nil
}
