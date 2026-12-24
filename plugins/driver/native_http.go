package driver

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"strings"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

const ServiceUpstreamDriver host.ServiceID = "seams.upstream_driver"

// NativeHTTPDriver is the high-concurrency pooled HTTP/2 upstream driver for mainstream providers.
type NativeHTTPDriver struct {
	client *http.Client
}

func NewNativeHTTPDriver() *NativeHTTPDriver {
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 60 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          1024,
		MaxIdleConnsPerHost:   256,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	}
	return &NativeHTTPDriver{client: &http.Client{Transport: tr}}
}

func (d *NativeHTTPDriver) ID() string              { return "driver-native-http" }
func (d *NativeHTTPDriver) Kind() host.PluginKind   { return host.KindDriver }
func (d *NativeHTTPDriver) Requires() []host.ServiceID { return nil }
func (d *NativeHTTPDriver) Provide(reg *host.Registry) error {
	reg.RegisterExtension(ServiceUpstreamDriver, seams.UpstreamDriver(d))
	return nil
}
func (d *NativeHTTPDriver) Start(context.Context) error { return nil }
func (d *NativeHTTPDriver) Stop(context.Context) error {
	d.client.CloseIdleConnections()
	return nil
}

func (d *NativeHTTPDriver) DriverID() string { return "native_http" }

func (d *NativeHTTPDriver) Dispatch(ctx context.Context, req seams.DispatchRequest) (*seams.DispatchResponse, error) {
	targetURL := buildUpstreamURL(req.Target.BaseURL, req.Target.WireProtocol, req.Path)
	method := req.Method
	if method == "" {
		method = http.MethodPost
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, targetURL, bytes.NewReader(req.Body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	for k, vals := range req.Headers {
		for _, v := range vals {
			httpReq.Header.Add(k, v)
		}
	}
	for k, v := range req.Target.ExtraHeaders {
		httpReq.Header.Set(k, v)
	}
	if req.Target.APIKey != "" {
		if req.Target.WireProtocol == seams.WireAnthropic {
			httpReq.Header.Set("x-api-key", req.Target.APIKey)
			if httpReq.Header.Get("anthropic-version") == "" {
				httpReq.Header.Set("anthropic-version", "2023-06-01")
			}
		} else {
			httpReq.Header.Set("Authorization", "Bearer "+req.Target.APIKey)
		}
	}

	resp, err := d.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	return &seams.DispatchResponse{
		StatusCode: resp.StatusCode,
		Headers:    resp.Header,
		Body:       resp.Body,
	}, nil
}

func buildUpstreamURL(baseURL string, wire seams.WireProtocol, ingressPath string) string {
	base := strings.TrimRight(baseURL, "/")
	path := ingressPath
	switch wire {
	case seams.WireOpenAIChat:
		if !strings.HasSuffix(ingressPath, "/embeddings") {
			path = "/v1/chat/completions"
		}
	case seams.WireOpenAIResponses:
		path = "/v1/responses"
	case seams.WireAnthropic:
		path = "/v1/messages"
	}
	// Avoid double /v1 when baseURL already ends with /v1.
	if strings.HasSuffix(base, "/v1") && strings.HasPrefix(path, "/v1/") {
		path = strings.TrimPrefix(path, "/v1")
	}
	return base + path
}
