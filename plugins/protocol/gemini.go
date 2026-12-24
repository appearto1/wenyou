package protocol

import (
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

// GeminiPlugin implements native Google Gemini /v1beta/models/:modelAction ingress & translation,
// completing full 4-protocol parity with Magpie (OpenAI Chat, OpenAI Responses, Anthropic, Gemini).
type GeminiPlugin struct{}

func NewGeminiPlugin() *GeminiPlugin { return &GeminiPlugin{} }

func (p *GeminiPlugin) ID() string               { return "proto-gemini" }
func (p *GeminiPlugin) Kind() host.PluginKind    { return host.KindProtocol }
func (p *GeminiPlugin) Requires() []host.ServiceID { return nil }
func (p *GeminiPlugin) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceProtocolCodec, seams.ProtocolCodec(p))
	return nil
}
func (p *GeminiPlugin) Start(context.Context) error { return nil }
func (p *GeminiPlugin) Stop(context.Context) error  { return nil }

func (p *GeminiPlugin) Protocol() seams.WireProtocol { return seams.WireGemini }
func (p *GeminiPlugin) CanTranslate() bool           { return true }

func (p *GeminiPlugin) Routes() []seams.RouteBinding {
	return []seams.RouteBinding{
		{Method: http.MethodPost, Path: "/v1beta/models/:modelAction", Kind: "inference"},
	}
}

func (p *GeminiPlugin) ExtractAPIKey(r *http.Request) string {
	if k := strings.TrimSpace(r.Header.Get("x-goog-api-key")); k != "" {
		return k
	}
	if r.URL != nil {
		if k := strings.TrimSpace(r.URL.Query().Get("key")); k != "" {
			return k
		}
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (p *GeminiPlugin) ExtractMeta(r *http.Request, body []byte) (seams.RequestMeta, error) {
	model := ""
	stream := false
	if r.URL != nil {
		// Parse /v1beta/models/{model}:generateContent or :streamGenerateContent
		pStr := r.URL.Path
		if idx := strings.Index(pStr, "/models/"); idx >= 0 {
			rest := pStr[idx+len("/models/"):]
			if colon := strings.Index(rest, ":"); colon >= 0 {
				model = rest[:colon]
				action := rest[colon+1:]
				stream = strings.Contains(strings.ToLower(action), "stream")
			} else {
				model = rest
			}
		}
	}
	var probe struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(body, &probe)
	if model == "" {
		model = strings.TrimSpace(probe.Model)
	}
	if model == "" {
		return seams.RequestMeta{}, errors.New("missing gemini model in path or body")
	}
	return seams.RequestMeta{
		Protocol:          seams.WireGemini,
		Model:             model,
		Stream:            stream,
		SessionKey:        r.Header.Get("X-Session-Id"),
		EstimatedInputTok: tokenizer.EstimateTokens(body),
		PassThroughHeader: http.Header{},
	}, nil
}

func (p *GeminiPlugin) RewriteModel(body []byte, _ string) ([]byte, error) {
	return body, nil
}

func (p *GeminiPlugin) SniffUsage(data []byte, isStream bool) seams.Usage {
	if isStream {
		data = stripSSEDataPrefix(data)
		if len(data) == 0 {
			return seams.Usage{}
		}
	}
	var env struct {
		UsageMetadata *struct {
			PromptTokenCount        int64 `json:"promptTokenCount"`
			CandidatesTokenCount    int64 `json:"candidatesTokenCount"`
			CachedContentTokenCount int64 `json:"cachedContentTokenCount"`
		} `json:"usageMetadata"`
	}
	if json.Unmarshal(data, &env) == nil && env.UsageMetadata != nil {
		return seams.Usage{
			InputTokens:     env.UsageMetadata.PromptTokenCount,
			OutputTokens:    env.UsageMetadata.CandidatesTokenCount,
			CacheReadTokens: env.UsageMetadata.CachedContentTokenCount,
		}
	}
	return seams.Usage{}
}

func (p *GeminiPlugin) FormatError(statusCode int, code, message string) (string, []byte) {
	raw, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"code":    statusCode,
			"status":  strings.ToUpper(code),
			"message": message,
		},
	})
	return "application/json", raw
}

func (p *GeminiPlugin) ToCanonical(body []byte) (seams.CanonicalRequest, error) {
	var raw struct {
		Model             string `json:"model"`
		SystemInstruction *struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"systemInstruction"`
		Contents []struct {
			Role  string `json:"role"`
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"contents"`
		GenerationConfig *struct {
			MaxOutputTokens int64    `json:"maxOutputTokens"`
			Temperature     *float64 `json:"temperature"`
		} `json:"generationConfig"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return seams.CanonicalRequest{}, err
	}
	out := seams.CanonicalRequest{Model: raw.Model}
	if raw.SystemInstruction != nil {
		var sb strings.Builder
		for _, pt := range raw.SystemInstruction.Parts {
			sb.WriteString(pt.Text)
		}
		out.System = sb.String()
	}
	for _, c := range raw.Contents {
		role := c.Role
		if role == "model" {
			role = "assistant"
		}
		var sb strings.Builder
		for _, pt := range c.Parts {
			sb.WriteString(pt.Text)
		}
		out.Messages = append(out.Messages, seams.CanonicalMessage{Role: role, Content: sb.String()})
	}
	if raw.GenerationConfig != nil {
		out.MaxTokens = raw.GenerationConfig.MaxOutputTokens
		out.Temperature = raw.GenerationConfig.Temperature
	}
	return out, nil
}

func (p *GeminiPlugin) FromCanonical(req seams.CanonicalRequest) ([]byte, error) {
	contents := make([]map[string]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		role := m.Role
		if role == "assistant" {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role":  role,
			"parts": []map[string]any{{"text": m.Content}},
		})
	}
	payload := map[string]any{"contents": contents}
	if req.System != "" {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": req.System}},
		}
	}
	return json.Marshal(payload)
}

func (p *GeminiPlugin) ResponseToCanonical(body []byte) (seams.CanonicalResponse, error) {
	var raw struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return seams.CanonicalResponse{}, err
	}
	text := ""
	finish := "stop"
	if len(raw.Candidates) > 0 {
		for _, pt := range raw.Candidates[0].Content.Parts {
			text += pt.Text
		}
		if raw.Candidates[0].FinishReason != "" {
			finish = strings.ToLower(raw.Candidates[0].FinishReason)
		}
	}
	return seams.CanonicalResponse{
		Content:    text,
		StopReason: finish,
		Usage:      p.SniffUsage(body, false),
	}, nil
}

func (p *GeminiPlugin) ResponseFromCanonical(resp seams.CanonicalResponse) ([]byte, error) {
	return json.Marshal(map[string]any{
		"candidates": []map[string]any{
			{
				"index":        0,
				"finishReason": "STOP",
				"content": map[string]any{
					"role":  "model",
					"parts": []map[string]any{{"text": resp.Content}},
				},
			},
		},
		"usageMetadata": map[string]any{
			"promptTokenCount":        resp.Usage.InputTokens,
			"candidatesTokenCount":    resp.Usage.OutputTokens,
			"cachedContentTokenCount": resp.Usage.CacheReadTokens,
		},
	})
}

func (p *GeminiPlugin) StreamChunkToCanonical(chunk []byte) ([]seams.CanonicalStreamDelta, error) {
	data := stripSSEDataPrefix(chunk)
	if len(data) == 0 {
		return nil, nil
	}
	resp, err := p.ResponseToCanonical(data)
	if err != nil {
		return nil, nil
	}
	u := resp.Usage
	return []seams.CanonicalStreamDelta{{
		TextDelta: resp.Content,
		Usage:     &u,
	}}, nil
}

func (p *GeminiPlugin) StreamDeltaFromCanonical(delta seams.CanonicalStreamDelta, _ map[string]any) ([][]byte, error) {
	if delta.TextDelta == "" && delta.Usage == nil {
		return nil, nil
	}
	payload, _ := p.ResponseFromCanonical(seams.CanonicalResponse{
		Content: delta.TextDelta,
		Usage: func() seams.Usage {
			if delta.Usage != nil {
				return *delta.Usage
			}
			return seams.Usage{}
		}(),
	})
	return [][]byte{[]byte(fmt.Sprintf("data: %s\n\n", payload))}, nil
}
