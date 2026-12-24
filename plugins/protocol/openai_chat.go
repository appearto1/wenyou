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

const ServiceProtocolCodec host.ServiceID = "seams.protocol_codec"

// OpenAIChatPlugin provides /v1/chat/completions, /v1/models, /v1/embeddings as a Tier 1 native plugin.
type OpenAIChatPlugin struct{}

func NewOpenAIChatPlugin() *OpenAIChatPlugin { return &OpenAIChatPlugin{} }

func (p *OpenAIChatPlugin) ID() string              { return "proto-openai-chat" }
func (p *OpenAIChatPlugin) Kind() host.PluginKind   { return host.KindProtocol }
func (p *OpenAIChatPlugin) Requires() []host.ServiceID { return nil }
func (p *OpenAIChatPlugin) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceProtocolCodec, seams.ProtocolCodec(p))
	return nil
}
func (p *OpenAIChatPlugin) Start(context.Context) error { return nil }
func (p *OpenAIChatPlugin) Stop(context.Context) error  { return nil }

func (p *OpenAIChatPlugin) Protocol() seams.WireProtocol { return seams.WireOpenAIChat }
func (p *OpenAIChatPlugin) CanTranslate() bool           { return true }

func (p *OpenAIChatPlugin) Routes() []seams.RouteBinding {
	return []seams.RouteBinding{
		{Method: http.MethodPost, Path: "/v1/chat/completions", Kind: "inference"},
		{Method: http.MethodPost, Path: "/v1/embeddings", Kind: "inference"},
		{Method: http.MethodGet, Path: "/v1/models", Kind: "models"},
	}
}

func (p *OpenAIChatPlugin) ExtractAPIKey(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

func (p *OpenAIChatPlugin) ExtractMeta(r *http.Request, body []byte) (seams.RequestMeta, error) {
	var probe struct {
		Model               string            `json:"model"`
		Stream              bool              `json:"stream"`
		MaxTokens           int64             `json:"max_tokens"`
		MaxCompletionTokens int64             `json:"max_completion_tokens"`
		Tools               []json.RawMessage `json:"tools"`
		User                string            `json:"user"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return seams.RequestMeta{}, fmt.Errorf("invalid openai json: %w", err)
	}
	if strings.TrimSpace(probe.Model) == "" {
		return seams.RequestMeta{}, errors.New("missing required field: model")
	}
	maxOut := probe.MaxCompletionTokens
	if maxOut == 0 {
		maxOut = probe.MaxTokens
	}
	sessionKey := r.Header.Get("X-Session-Id")
	if sessionKey == "" {
		sessionKey = probe.User
	}
	hdr := make(http.Header)
	if v := r.Header.Get("OpenAI-Beta"); v != "" {
		hdr.Set("OpenAI-Beta", v)
	}
	return seams.RequestMeta{
		Protocol:          seams.WireOpenAIChat,
		Model:             strings.TrimSpace(probe.Model),
		Stream:            probe.Stream,
		SessionKey:        sessionKey,
		EstimatedInputTok: tokenizer.EstimateTokens(body),
		MaxOutputTokens:   maxOut,
		HasTools:          len(probe.Tools) > 0,
		PassThroughHeader: hdr,
	}, nil
}

func (p *OpenAIChatPlugin) RewriteModel(body []byte, targetModel string) ([]byte, error) {
	return rewriteTopLevelModel(body, targetModel)
}

func (p *OpenAIChatPlugin) SniffUsage(data []byte, isStream bool) seams.Usage {
	if isStream {
		data = stripSSEDataPrefix(data)
		if len(data) == 0 || bytes.Equal(data, []byte("[DONE]")) {
			return seams.Usage{}
		}
	}
	var env struct {
		Choices []struct {
			Delta struct {
				ToolCalls []json.RawMessage `json:"tool_calls"`
			} `json:"delta"`
			Message struct {
				ToolCalls []json.RawMessage `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens        int64 `json:"prompt_tokens"`
			CompletionTokens    int64 `json:"completion_tokens"`
			PromptTokensDetails *struct {
				CachedTokens int64 `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			CompletionTokensDetails *struct {
				ReasoningTokens int64 `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return seams.Usage{}
	}
	var u seams.Usage
	if env.Usage != nil {
		u.InputTokens = env.Usage.PromptTokens
		u.OutputTokens = env.Usage.CompletionTokens
		if env.Usage.PromptTokensDetails != nil {
			u.CacheReadTokens = env.Usage.PromptTokensDetails.CachedTokens
		}
		if env.Usage.CompletionTokensDetails != nil {
			u.ReasoningTokens = env.Usage.CompletionTokensDetails.ReasoningTokens
		}
	}
	for _, ch := range env.Choices {
		if !isStream && len(ch.Message.ToolCalls) > 0 {
			u.ToolCalls += int64(len(ch.Message.ToolCalls))
		}
	}
	return u
}

func (p *OpenAIChatPlugin) FormatError(statusCode int, code, message string) (string, []byte) {
	b, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"message": message,
			"type":    code,
			"code":    code,
			"status":  statusCode,
		},
	})
	return "application/json", b
}

func (p *OpenAIChatPlugin) ToCanonical(body []byte) (seams.CanonicalRequest, error) {
	var req struct {
		Model       string   `json:"model"`
		Stream      bool     `json:"stream"`
		MaxTokens   int64    `json:"max_tokens"`
		Temperature *float64 `json:"temperature"`
		Messages    []struct {
			Role       string `json:"role"`
			Content    any    `json:"content"`
			ToolCallID string `json:"tool_call_id"`
			ToolCalls  []struct {
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				Parameters  map[string]any `json:"parameters"`
			} `json:"function"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return seams.CanonicalRequest{}, err
	}
	out := seams.CanonicalRequest{
		Model:       req.Model,
		Stream:      req.Stream,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
	}
	for _, m := range req.Messages {
		text := flattenTextContent(m.Content)
		if m.Role == "system" {
			if out.System != "" {
				out.System += "\n"
			}
			out.System += text
			continue
		}
		cm := seams.CanonicalMessage{
			Role:       m.Role,
			Content:    text,
			ToolCallID: m.ToolCallID,
		}
		for _, tc := range m.ToolCalls {
			cm.ToolCalls = append(cm.ToolCalls, seams.CanonicalToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			})
		}
		out.Messages = append(out.Messages, cm)
	}
	for _, t := range req.Tools {
		out.Tools = append(out.Tools, seams.CanonicalTool{
			Name:        t.Function.Name,
			Description: t.Function.Description,
			InputSchema: t.Function.Parameters,
		})
	}
	return out, nil
}

func (p *OpenAIChatPlugin) FromCanonical(req seams.CanonicalRequest) ([]byte, error) {
	msgs := make([]map[string]any, 0, len(req.Messages)+1)
	if req.System != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": req.System})
	}
	for _, m := range req.Messages {
		entry := map[string]any{"role": m.Role, "content": m.Content}
		if m.ToolCallID != "" {
			entry["tool_call_id"] = m.ToolCallID
		}
		if len(m.ToolCalls) > 0 {
			var tcs []map[string]any
			for _, tc := range m.ToolCalls {
				tcs = append(tcs, map[string]any{
					"id":   tc.ID,
					"type": "function",
					"function": map[string]any{
						"name":      tc.Name,
						"arguments": tc.Arguments,
					},
				})
			}
			entry["tool_calls"] = tcs
		}
		msgs = append(msgs, entry)
	}
	payload := map[string]any{
		"model":    req.Model,
		"messages": msgs,
		"stream":   req.Stream,
	}
	if req.Stream {
		payload["stream_options"] = map[string]any{"include_usage": true}
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			tools = append(tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        t.Name,
					"description": t.Description,
					"parameters":  t.InputSchema,
				},
			})
		}
		payload["tools"] = tools
	}
	return json.Marshal(payload)
}

func (p *OpenAIChatPlugin) ResponseToCanonical(body []byte) (seams.CanonicalResponse, error) {
	var r struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				ToolCalls        []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return seams.CanonicalResponse{}, err
	}
	out := seams.CanonicalResponse{
		ID:    r.ID,
		Model: r.Model,
		Usage: p.SniffUsage(body, false),
	}
	if len(r.Choices) > 0 {
		c := r.Choices[0]
		out.Content = c.Message.Content
		out.Thinking = c.Message.ReasoningContent
		out.StopReason = c.FinishReason
		for _, tc := range c.Message.ToolCalls {
			out.ToolCalls = append(out.ToolCalls, seams.CanonicalToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			})
		}
	}
	return out, nil
}

func (p *OpenAIChatPlugin) ResponseFromCanonical(resp seams.CanonicalResponse) ([]byte, error) {
	msg := map[string]any{
		"role":    "assistant",
		"content": resp.Content,
	}
	if len(resp.ToolCalls) > 0 {
		tcs := make([]map[string]any, 0, len(resp.ToolCalls))
		for _, tc := range resp.ToolCalls {
			tcs = append(tcs, map[string]any{
				"id":   tc.ID,
				"type": "function",
				"function": map[string]any{
					"name":      tc.Name,
					"arguments": tc.Arguments,
				},
			})
		}
		msg["tool_calls"] = tcs
	}
	stop := resp.StopReason
	if stop == "" || stop == "end_turn" {
		stop = "stop"
	}
	return json.Marshal(map[string]any{
		"id":     resp.ID,
		"object": "chat.completion",
		"model":  resp.Model,
		"choices": []map[string]any{{
			"index":         0,
			"message":       msg,
			"finish_reason": stop,
		}},
		"usage": map[string]any{
			"prompt_tokens":     resp.Usage.InputTokens,
			"completion_tokens": resp.Usage.OutputTokens,
			"total_tokens":      resp.Usage.InputTokens + resp.Usage.OutputTokens,
		},
	})
}

func (p *OpenAIChatPlugin) StreamChunkToCanonical(chunk []byte) ([]seams.CanonicalStreamDelta, error) {
	raw := stripSSEDataPrefix(chunk)
	if len(raw) == 0 {
		return nil, nil
	}
	if bytes.Equal(raw, []byte("[DONE]")) {
		return []seams.CanonicalStreamDelta{{Done: true}}, nil
	}
	var ev struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Choices []struct {
			Delta struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				ToolCalls        []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		return nil, err
	}
	u := p.SniffUsage(raw, false)
	var uPtr *seams.Usage
	if u.InputTokens > 0 || u.OutputTokens > 0 || u.CacheReadTokens > 0 {
		uPtr = &u
	}
	d := seams.CanonicalStreamDelta{
		ID:    ev.ID,
		Model: ev.Model,
		Usage: uPtr,
	}
	if len(ev.Choices) > 0 {
		c := ev.Choices[0]
		d.TextDelta = c.Delta.Content
		d.Thinking = c.Delta.ReasoningContent
		d.FinishReason = c.FinishReason
		if len(c.Delta.ToolCalls) > 0 {
			d.ToolCallID = c.Delta.ToolCalls[0].ID
			d.ToolName = c.Delta.ToolCalls[0].Function.Name
			d.ToolArgsPart = c.Delta.ToolCalls[0].Function.Arguments
		}
	}
	return []seams.CanonicalStreamDelta{d}, nil
}

func (p *OpenAIChatPlugin) StreamDeltaFromCanonical(delta seams.CanonicalStreamDelta, _ map[string]any) ([][]byte, error) {
	if delta.Done {
		return [][]byte{[]byte("data: [DONE]\n\n")}, nil
	}
	chunk := map[string]any{
		"id":     delta.ID,
		"object": "chat.completion.chunk",
		"model":  delta.Model,
		"choices": []map[string]any{{
			"index": 0,
			"delta": map[string]any{
				"content": delta.TextDelta,
			},
			"finish_reason": nilIfEmpty(delta.FinishReason),
		}},
	}
	if delta.Usage != nil {
		chunk["usage"] = map[string]any{
			"prompt_tokens":     delta.Usage.InputTokens,
			"completion_tokens": delta.Usage.OutputTokens,
			"total_tokens":      delta.Usage.InputTokens + delta.Usage.OutputTokens,
		}
	}
	b, err := json.Marshal(chunk)
	if err != nil {
		return nil, err
	}
	return [][]byte{append(append([]byte("data: "), b...), '\n', '\n')}, nil
}

// Shared helpers used across protocol codecs.
func rewriteTopLevelModel(body []byte, targetModel string) ([]byte, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return body, err
	}
	encoded, err := json.Marshal(targetModel)
	if err != nil {
		return body, err
	}
	raw["model"] = encoded
	return json.Marshal(raw)
}

func stripSSEDataPrefix(line []byte) []byte {
	trimmed := bytes.TrimSpace(line)
	if bytes.HasPrefix(trimmed, []byte("data:")) {
		return bytes.TrimSpace(trimmed[5:])
	}
	return nil
}

func flattenTextContent(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case []any:
		var sb strings.Builder
		for _, part := range c {
			if m, ok := part.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					sb.WriteString(t)
				}
			}
		}
		return sb.String()
	default:
		return ""
	}
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
