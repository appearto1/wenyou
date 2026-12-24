package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

// MediaPlugin registers standard image & async video generation routes on the microkernel.
type MediaPlugin struct{}

func NewMediaPlugin() *MediaPlugin { return &MediaPlugin{} }

func (p *MediaPlugin) ID() string              { return "proto-media" }
func (p *MediaPlugin) Kind() host.PluginKind   { return host.KindProtocol }
func (p *MediaPlugin) Requires() []host.ServiceID { return nil }
func (p *MediaPlugin) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceProtocolCodec, seams.ProtocolCodec(p))
	return nil
}
func (p *MediaPlugin) Start(context.Context) error { return nil }
func (p *MediaPlugin) Stop(context.Context) error  { return nil }

func (p *MediaPlugin) Protocol() seams.WireProtocol { return seams.WireMediaImage }
func (p *MediaPlugin) CanTranslate() bool           { return false }

func (p *MediaPlugin) Routes() []seams.RouteBinding {
	return []seams.RouteBinding{
		{Method: http.MethodPost, Path: "/v1/images/generations", Kind: "inference"},
		{Method: http.MethodPost, Path: "/v1/images/edits", Kind: "inference"},
		{Method: http.MethodPost, Path: "/v1/videos/generations", Kind: "media_async"},
		{Method: http.MethodGet, Path: "/v1/videos/generations/:id", Kind: "media_status"},
	}
}

func (p *MediaPlugin) ExtractAPIKey(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

func (p *MediaPlugin) ExtractMeta(_ *http.Request, body []byte) (seams.RequestMeta, error) {
	var probe struct {
		Model string `json:"model"`
		N     int64  `json:"n"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return seams.RequestMeta{}, err
	}
	if probe.Model == "" {
		probe.Model = "gpt-image-1"
	}
	return seams.RequestMeta{
		Protocol:          seams.WireMediaImage,
		Model:             probe.Model,
		PassThroughHeader: make(http.Header),
	}, nil
}

func (p *MediaPlugin) RewriteModel(body []byte, targetModel string) ([]byte, error) {
	return rewriteTopLevelModel(body, targetModel)
}

func (p *MediaPlugin) SniffUsage(data []byte, _ bool) seams.Usage {
	var r struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &r); err == nil && len(r.Data) > 0 {
		return seams.Usage{ImageCount: int64(len(r.Data))}
	}
	return seams.Usage{ImageCount: 1}
}

func (p *MediaPlugin) FormatError(statusCode int, code, message string) (string, []byte) {
	b, _ := json.Marshal(map[string]any{
		"error": map[string]any{"code": code, "message": message, "status": statusCode},
	})
	return "application/json", b
}

func (p *MediaPlugin) ToCanonical([]byte) (seams.CanonicalRequest, error) {
	return seams.CanonicalRequest{}, errors.New("media does not translate")
}
func (p *MediaPlugin) FromCanonical(seams.CanonicalRequest) ([]byte, error) {
	return nil, errors.New("media does not translate")
}
func (p *MediaPlugin) ResponseToCanonical([]byte) (seams.CanonicalResponse, error) {
	return seams.CanonicalResponse{}, errors.New("media does not translate")
}
func (p *MediaPlugin) ResponseFromCanonical(seams.CanonicalResponse) ([]byte, error) {
	return nil, errors.New("media does not translate")
}
func (p *MediaPlugin) StreamChunkToCanonical([]byte) ([]seams.CanonicalStreamDelta, error) {
	return nil, errors.New("media does not stream")
}
func (p *MediaPlugin) StreamDeltaFromCanonical(seams.CanonicalStreamDelta, map[string]any) ([][]byte, error) {
	return nil, errors.New("media does not stream")
}
