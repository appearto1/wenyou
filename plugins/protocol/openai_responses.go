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

// OpenAIResponsesPlugin provides native /v1/responses pass-through for Codex CLI & modern OpenAI SDKs.
type OpenAIResponsesPlugin struct{}

func NewOpenAIResponsesPlugin() *OpenAIResponsesPlugin { return &OpenAIResponsesPlugin{} }

func (p *OpenAIResponsesPlugin) ID() string              { return "proto-openai-responses" }
func (p *OpenAIResponsesPlugin) Kind() host.PluginKind   { return host.KindProtocol }
func (p *OpenAIResponsesPlugin) Requires() []host.ServiceID { return nil }
func (p *OpenAIResponsesPlugin) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceProtocolCodec, seams.ProtocolCodec(p))
	return nil
}
func (p *OpenAIResponsesPlugin) Start(context.Context) error { return nil }
func (p *OpenAIResponsesPlugin) Stop(context.Context) error  { return nil }

func (p *OpenAIResponsesPlugin) Protocol() seams.WireProtocol { return seams.WireOpenAIResponses }
func (p *OpenAIResponsesPlugin) CanTranslate() bool           { return false }

func (p *OpenAIResponsesPlugin) Routes() []seams.RouteBinding {
	return []seams.RouteBinding{
		{Method: http.MethodPost, Path: "/v1/responses", Kind: "inference"},
	}
}

func (p *OpenAIResponsesPlugin) ExtractAPIKey(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

func (p *OpenAIResponsesPlugin) ExtractMeta(r *http.Request, body []byte) (seams.RequestMeta, error) {
	var probe struct {
		Model              string            `json:"model"`
		Stream             bool              `json:"stream"`
		MaxOutputTokens    int64             `json:"max_output_tokens"`
		PreviousResponseID string            `json:"previous_response_id"`
		Tools              []json.RawMessage `json:"tools"`
		Reasoning          json.RawMessage   `json:"reasoning"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return seams.RequestMeta{}, fmt.Errorf("invalid responses json: %w", err)
	}
	if strings.TrimSpace(probe.Model) == "" {
		return seams.RequestMeta{}, errors.New("missing required field: model")
	}
	session := r.Header.Get("X-Session-Id")
	if session == "" {
		session = probe.PreviousResponseID
	}
	hdr := make(http.Header)
	for _, k := range []string{"OpenAI-Beta", "X-Codex-Turn-Metadata"} {
		if v := r.Header.Get(k); v != "" {
			hdr.Set(k, v)
		}
	}
	return seams.RequestMeta{
		Protocol:          seams.WireOpenAIResponses,
		Model:             strings.TrimSpace(probe.Model),
		Stream:            probe.Stream,
		SessionKey:        session,
		EstimatedInputTok: tokenizer.EstimateTokens(body),
		MaxOutputTokens:   probe.MaxOutputTokens,
		HasTools:          len(probe.Tools) > 0,
		HasThinking:       len(probe.Reasoning) > 0,
		PassThroughHeader: hdr,
	}, nil
}

func (p *OpenAIResponsesPlugin) RewriteModel(body []byte, targetModel string) ([]byte, error) {
	return rewriteTopLevelModel(body, targetModel)
}

func (p *OpenAIResponsesPlugin) SniffUsage(data []byte, isStream bool) seams.Usage {
	if isStream {
		data = stripSSEDataPrefix(data)
		if len(data) == 0 || bytes.Equal(data, []byte("[DONE]")) {
			return seams.Usage{}
		}
	}
	var env struct {
		Type     string `json:"type"`
		Response *struct {
			Usage  *responsesUsage `json:"usage"`
			Output []struct {
				Type string `json:"type"`
			} `json:"output"`
		} `json:"response"`
		Usage  *responsesUsage `json:"usage"`
		Output []struct {
			Type string `json:"type"`
		} `json:"output"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return seams.Usage{}
	}
	ru := env.Usage
	outs := env.Output
	if env.Response != nil {
		if env.Response.Usage != nil {
			ru = env.Response.Usage
		}
		if len(env.Response.Output) > 0 {
			outs = env.Response.Output
		}
	}
	var u seams.Usage
	if ru != nil {
		u.InputTokens = ru.InputTokens
		u.OutputTokens = ru.OutputTokens
		if ru.InputTokensDetails != nil {
			u.CacheReadTokens = ru.InputTokensDetails.CachedTokens
		}
		if ru.OutputTokensDetails != nil {
			u.ReasoningTokens = ru.OutputTokensDetails.ReasoningTokens
		}
	}
	for _, item := range outs {
		if item.Type == "function_call" || item.Type == "custom_tool_call" || item.Type == "web_search_call" {
			u.ToolCalls++
		}
	}
	return u
}

type responsesUsage struct {
	InputTokens        int64 `json:"input_tokens"`
	OutputTokens       int64 `json:"output_tokens"`
	InputTokensDetails *struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"input_tokens_details"`
	OutputTokensDetails *struct {
		ReasoningTokens int64 `json:"reasoning_tokens"`
	} `json:"output_tokens_details"`
}

func (p *OpenAIResponsesPlugin) FormatError(statusCode int, code, message string) (string, []byte) {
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

func (p *OpenAIResponsesPlugin) ToCanonical([]byte) (seams.CanonicalRequest, error) {
	return seams.CanonicalRequest{}, errors.New("responses uses native pass-through")
}
func (p *OpenAIResponsesPlugin) FromCanonical(seams.CanonicalRequest) ([]byte, error) {
	return nil, errors.New("responses uses native pass-through")
}
func (p *OpenAIResponsesPlugin) ResponseToCanonical([]byte) (seams.CanonicalResponse, error) {
	return seams.CanonicalResponse{}, errors.New("responses uses native pass-through")
}
func (p *OpenAIResponsesPlugin) ResponseFromCanonical(seams.CanonicalResponse) ([]byte, error) {
	return nil, errors.New("responses uses native pass-through")
}
func (p *OpenAIResponsesPlugin) StreamChunkToCanonical([]byte) ([]seams.CanonicalStreamDelta, error) {
	return nil, errors.New("responses uses native pass-through")
}
func (p *OpenAIResponsesPlugin) StreamDeltaFromCanonical(seams.CanonicalStreamDelta, map[string]any) ([][]byte, error) {
	return nil, errors.New("responses uses native pass-through")
}
