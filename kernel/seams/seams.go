package seams

import (
	"context"
	"io"
	"net/http"
	"time"
)

// TrustLevel classifies the provenance and privilege boundary of a plugin.
type TrustLevel string

const (
	TrustBuiltin     TrustLevel = "builtin"
	TrustCloudSigned TrustLevel = "cloud_signed"
	TrustDevUnsigned TrustLevel = "dev_unsigned"
)

// PoolTier separates high-stability official/enterprise pools from shared community nodes.
type PoolTier string

const (
	PoolOfficial   PoolTier = "official"
	PoolEconomy    PoolTier = "economy"
	PoolEnterprise PoolTier = "enterprise"
	PoolCommunity  PoolTier = "community"
)

// WireProtocol identifies the native wire format spoken on ingress or upstream.
type WireProtocol string

const (
	WireOpenAIChat      WireProtocol = "openai_chat"
	WireOpenAIResponses WireProtocol = "openai_responses"
	WireAnthropic       WireProtocol = "anthropic_messages"
	WireGemini          WireProtocol = "gemini"
	WireMediaImage      WireProtocol = "media_image"
	WireMediaVideo      WireProtocol = "media_video"
)

// RequestMeta is extracted cheaply from ingress requests without full-body deserialization.
type RequestMeta struct {
	Protocol          WireProtocol
	Model             string
	Stream            bool
	SessionKey        string
	EstimatedInputTok int64
	MaxOutputTokens   int64
	HasThinking       bool
	HasTools          bool
	HasCacheControl   bool
	PassThroughHeader http.Header
}

// Usage captures normalized token and tool accounting extracted from upstream responses.
type Usage struct {
	InputTokens           int64 `json:"input_tokens"`
	CacheCreation5mTokens int64 `json:"cache_creation_5m_tokens"`
	CacheCreation1hTokens int64 `json:"cache_creation_1h_tokens"`
	CacheReadTokens       int64 `json:"cache_read_tokens"`
	OutputTokens          int64 `json:"output_tokens"`
	ReasoningTokens       int64 `json:"reasoning_tokens"`
	ToolCalls             int64 `json:"tool_calls"`
	ImageCount            int64 `json:"image_count"`
	VideoSeconds          int64 `json:"video_seconds"`
	GeneratedTextBytes    int64 `json:"generated_text_bytes"`
}

// CanonicalMessage is used ONLY on the Translate Path when ingress != upstream wire protocol.
type CanonicalMessage struct {
	Role       string              `json:"role"`
	Content    string              `json:"content,omitempty"`
	ToolCallID string              `json:"tool_call_id,omitempty"`
	ToolCalls  []CanonicalToolCall `json:"tool_calls,omitempty"`
}

type CanonicalToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type CanonicalTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"input_schema,omitempty"`
}

type CanonicalRequest struct {
	Model       string             `json:"model"`
	System      string             `json:"system,omitempty"`
	Messages    []CanonicalMessage `json:"messages"`
	Tools       []CanonicalTool    `json:"tools,omitempty"`
	MaxTokens   int64              `json:"max_tokens,omitempty"`
	Temperature *float64           `json:"temperature,omitempty"`
	Stream      bool               `json:"stream"`
}

type CanonicalResponse struct {
	ID         string              `json:"id"`
	Model      string              `json:"model"`
	Content    string              `json:"content,omitempty"`
	Thinking   string              `json:"thinking,omitempty"`
	ToolCalls  []CanonicalToolCall `json:"tool_calls,omitempty"`
	StopReason string              `json:"stop_reason,omitempty"`
	Usage      Usage               `json:"usage"`
}

type CanonicalStreamDelta struct {
	ID           string
	Model        string
	TextDelta    string
	Thinking     string
	ToolCallID   string
	ToolName     string
	ToolArgsPart string
	FinishReason string
	Usage        *Usage
	Done         bool
}

// RouteBinding exposes HTTP routes registered by a Tier 1 ProtocolCodec plugin.
type RouteBinding struct {
	Method string
	Path   string
	Kind   string // "inference", "models", "count_tokens", "media_status"
}

// ProtocolCodec is the Seam implemented by OpenAI Chat, OpenAI Responses, Anthropic, Gemini, Media plugins.
type ProtocolCodec interface {
	Protocol() WireProtocol
	Routes() []RouteBinding
	ExtractAPIKey(r *http.Request) string
	ExtractMeta(r *http.Request, body []byte) (RequestMeta, error)
	RewriteModel(body []byte, targetModel string) ([]byte, error)
	SniffUsage(body []byte, isStream bool) Usage
	FormatError(statusCode int, code, message string) (contentType string, payload []byte)

	// Optional cross-protocol translation methods (used only when ingress != upstream protocol).
	CanTranslate() bool
	ToCanonical(body []byte) (CanonicalRequest, error)
	FromCanonical(req CanonicalRequest) ([]byte, error)
	ResponseToCanonical(body []byte) (CanonicalResponse, error)
	ResponseFromCanonical(resp CanonicalResponse) ([]byte, error)
	StreamChunkToCanonical(chunk []byte) ([]CanonicalStreamDelta, error)
	StreamDeltaFromCanonical(delta CanonicalStreamDelta, state map[string]any) ([][]byte, error)
}

// UpstreamTarget represents one concrete upstream candidate (native provider, cloud plugin, or shared edge node).
type UpstreamTarget struct {
	ID               string
	Name             string
	DriverID         string // "native_http", "magpie_bridge", "edge_bridge", "cloud_connector"
	Tier             PoolTier
	WireProtocol     WireProtocol
	BaseURL          string
	APIKey           string
	UpstreamModel    string
	Priority         int
	Weight           int
	MaxConcurrency   int
	QuotaRemaining   float64 // 0..1 normalized for smart/usage strategies
	QuotaResetAt     time.Time
	PaceInterval     time.Duration
	SharerAccountID  string // non-empty for community edge shared nodes
	EdgeNodeID       string
	PluginID         string
	PluginTrust      TrustLevel
	CostInputMicro   int64 // upstream procurement cost per 1M tokens in micro-credits
	CostOutputMicro  int64
	ExtraHeaders     map[string]string
	Metadata         map[string]string
}

type DispatchRequest struct {
	RequestID      string
	Target         UpstreamTarget
	IngressProto   WireProtocol
	Method         string
	Path           string
	Headers        http.Header
	Body           []byte
	Stream         bool
	TTFTTimeout    time.Duration
	IdleTimeout    time.Duration
}

type DispatchResponse struct {
	StatusCode    int
	Headers       http.Header
	Body          io.ReadCloser
	ReportedUsage *Usage
	NodeID        string
}

// UpstreamDriver executes an outbound inference call via native HTTP, isolated plugin-host, or edge tunnel.
type UpstreamDriver interface {
	DriverID() string
	Dispatch(ctx context.Context, req DispatchRequest) (*DispatchResponse, error)
}

// RoutingStrategy selects the ordered candidate list for a request.
type RoutingStrategy string

const (
	StrategySmart  RoutingStrategy = "smart"
	StrategyOrder  RoutingStrategy = "order"
	StrategyPace   RoutingStrategy = "pace"
	StrategyRotate RoutingStrategy = "rotate"
	StrategyUsage  RoutingStrategy = "usage"
	StrategySticky RoutingStrategy = "sticky"
)

type RouteRequest struct {
	Model          string
	Tier           PoolTier
	Strategy       RoutingStrategy
	SessionKey     string
	ExcludeIDs     map[string]bool
	EnterpriseLock bool
}

// RoutingPolicy ranks targets, manages prompt-cache sticky bindings, and tracks circuit breakers.
type RoutingPolicy interface {
	Select(ctx context.Context, req RouteRequest, candidates []UpstreamTarget) ([]UpstreamTarget, error)
	RecordSuccess(targetID, sessionKey, model string, ttft time.Duration)
	RecordFailure(targetID string, statusCode int, retryAfter time.Duration)
}

// HookContext carries mutable request/response state across middleware hooks (e.g., Secret Masking).
type HookContext struct {
	RequestID      string
	AccountID      string
	WorkspaceID    string
	Tier           PoolTier
	EnterpriseLock bool
	State          map[string]any
}

// RequestHook implements Magpie-style lifecycle middleware (onRequest / onEvent / onResponse).
type RequestHook interface {
	HookID() string
	Priority() int
	OnRequest(ctx context.Context, hctx *HookContext, body []byte) ([]byte, error)
	OnStreamChunk(ctx context.Context, hctx *HookContext, chunk []byte) ([]byte, error)
	OnResponse(ctx context.Context, hctx *HookContext, body []byte) ([]byte, error)
}

// PricingRule defines multi-dimensional tariffs in micro-credits (1 credit = 1,000,000 micro).
type PricingRule struct {
	ModelID                string  `json:"model_id"`
	Tier                   PoolTier `json:"tier"`
	InputMicroPerM         int64   `json:"input_micro_per_m"`
	CacheWrite5mMicroPerM  int64   `json:"cache_write_5m_micro_per_m"`
	CacheWrite1hMicroPerM  int64   `json:"cache_write_1h_micro_per_m"`
	CacheReadMicroPerM     int64   `json:"cache_read_micro_per_m"`
	OutputMicroPerM        int64   `json:"output_micro_per_m"`
	ReasoningMicroPerM     int64   `json:"reasoning_micro_per_m"`
	ToolCallMicro          int64   `json:"tool_call_micro"`
	ImageMicroEach         int64   `json:"image_micro_each"`
	VideoMicroPerSec       int64   `json:"video_micro_per_sec"`
	LongContextThreshold   int64   `json:"long_context_threshold"`    // e.g. 200_000
	LongContextMultiplier  float64 `json:"long_context_multiplier"`   // e.g. 2.0
	PeakMultiplier         float64 `json:"peak_multiplier"`           // e.g. 1.0
	ValleyMultiplier       float64 `json:"valley_multiplier"`         // e.g. 0.75
	SharerCommissionBPS    int64   `json:"sharer_commission_bps"`     // e.g. 8000 = 80% to sharer, 20% platform fee
	UpstreamCostInputMicro int64   `json:"upstream_cost_input_micro"` // procurement floor
	UpstreamCostOutMicro   int64   `json:"upstream_cost_out_micro"`
}

type PriceBreakdown struct {
	TotalMicro         int64 `json:"total_micro"`
	InputMicro         int64 `json:"input_micro"`
	CacheWriteMicro    int64 `json:"cache_write_micro"`
	CacheReadMicro     int64 `json:"cache_read_micro"`
	OutputMicro        int64 `json:"output_micro"`
	ToolMicro          int64 `json:"tool_micro"`
	MediaMicro         int64 `json:"media_micro"`
	UpstreamCostMicro  int64 `json:"upstream_cost_micro"`
	SharerEarningMicro int64 `json:"sharer_earning_micro"`
	PlatformFeeMicro   int64 `json:"platform_fee_micro"`
	PeriodLabel        string `json:"period_label"` // "peak" or "valley"
	LongContextApplied bool   `json:"long_context_applied"`
}

type PricingCalculator interface {
	Calculate(rule PricingRule, usage Usage, at time.Time, isSharedNode bool) PriceBreakdown
	ValidateMargin(rule PricingRule, maxDiscountRate, maxDealerRebateRate float64) error
}

// Principal describes an authenticated caller (API Key or Link Device Session).
type Principal struct {
	AccountID          string
	WorkspaceID        string
	WorkspaceType      string // "personal" or "enterprise"
	APIKeyID           string
	LinkDeviceID       string
	AuthSource         string // "api_key", "link_device", "local"
	AllowedTier        PoolTier
	AllowedModels      map[string]bool
	AllowCommunityPool bool
	EnterpriseLock     bool
	IsFreeCreditOnly   bool
	KeyRPM             int
	KeyTPM             int
	KeyMaxConcurrent   int
}

type RateLimitCheck struct {
	IP              string
	AccountID       string
	APIKeyID        string
	Tier            PoolTier
	UpstreamID      string
	EstimatedTokens int64
	KeyRPM          int
	KeyTPM          int
	KeyMaxConc      int
}

type RateLimitResult struct {
	Allowed    bool
	Layer      string
	RetryAfter time.Duration
	Release    func()
}

type RateLimiter interface {
	Acquire(ctx context.Context, check RateLimitCheck) (RateLimitResult, error)
}

type Reservation struct {
	ID            string
	AccountID     string
	WorkspaceID   string
	ReservedMicro int64
}

type SettlementRecord struct {
	RequestID        string
	ReservationID    string
	AccountID        string
	WorkspaceID      string
	APIKeyID         string
	LinkDeviceID     string
	Model            string
	IngressProtocol  WireProtocol
	Tier             PoolTier
	UpstreamID       string
	EdgeNodeID       string
	SharerAccountID  string
	Usage            Usage
	Breakdown        PriceBreakdown
	StatusCode       int
	TTFTMillis       int64
	DurationMillis   int64
	AntiCheatFlagged bool
	CreatedAt        time.Time
}

// BillingLedger enforces trusted atomic reservation, settlement, and tri-party earnings split.
type BillingLedger interface {
	PreReserve(ctx context.Context, principal Principal, estimatedMicro int64, tier PoolTier) (Reservation, error)
	Settle(ctx context.Context, rec SettlementRecord) error
	Release(ctx context.Context, reservation Reservation) error
}

// PluginManifest defines a Cloud Registry or local developer Magpie/OpenCode v1 plugin package.
type PluginManifest struct {
	ID             string         `json:"id"`
	Package        string         `json:"package,omitempty"`          // real npm package e.g. "@magpie-community/..." or "magpie-builtin/..."
	Name           string         `json:"name"`
	Version        string         `json:"version"`
	Description    string         `json:"description"`
	Author         string         `json:"author"`
	Kind           string         `json:"kind"`               // "provider", "middleware", "hybrid"
	Category       string         `json:"category,omitempty"` // "provider", "official_vendor", "middleware", ...
	AuthMode       string         `json:"auth_mode,omitempty"` // "oauth", "api_key", "local", "middleware"
	TargetScope    string         `json:"target_scope"`       // "cloud_only", "client_only", "universal"
	Sharable       bool           `json:"sharable"`
	Entrypoint     string         `json:"entrypoint"`
	Providers      []string       `json:"providers,omitempty"`
	DefaultBaseURL string         `json:"default_base_url,omitempty"`
	DefaultWire    WireProtocol   `json:"default_wire,omitempty"`
	DefaultDriver  string         `json:"default_driver,omitempty"` // "magpie_bridge" | "native_http"
	Icon           string         `json:"icon,omitempty"`
	Models         []string       `json:"models,omitempty"`
	ConfigSchema   map[string]any `json:"config_schema,omitempty"`
	ArtifactSHA    string         `json:"artifact_sha256"`
	DownloadURL    string         `json:"download_url,omitempty"`
	Signature      string         `json:"signature"` // base64 Ed25519 signature over canonical manifest
	SignedBy       string         `json:"signed_by,omitempty"`
	Killed         bool           `json:"killed,omitempty"`
	Trust          TrustLevel     `json:"trust"`
	PublishedAt    time.Time      `json:"published_at"`
}

// AgentWiringStatus describes a coding agent's configuration status on the local machine.
type AgentWiringStatus struct {
	AgentID     string `json:"agent_id"`
	DisplayName string `json:"display_name"`
	ConfigPath  string `json:"config_path"`
	Installed   bool   `json:"installed"`
	Wired       bool   `json:"wired"`
	HasBackup   bool   `json:"has_backup"`
	ActiveModel string `json:"active_model,omitempty"`
	Drifted     bool   `json:"drifted"`
}

// AgentModelEntry describes one selectable model exposed by OwlayAI Link to Coding Agents.
type AgentModelEntry struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	GroupID      string `json:"group_id"`
	GroupName    string `json:"group_name"`
	ProviderName string `json:"provider_name"`
	Free         bool   `json:"free,omitempty"`
	ContextLimit int    `json:"context_limit,omitempty"`
	OutputLimit  int    `json:"output_limit,omitempty"`
	SupportsImg  bool   `json:"supports_img,omitempty"`
}

// AgentModelGroup groups Link's available models by provider/source (e.g. WorkBuddy, ZCode, OwlayAI Cloud)
// so Coding Agents like OpenCode render crisp provider-grouped model pickers.
type AgentModelGroup struct {
	ID         string            `json:"id"`          // e.g. "owlay_workbuddy"
	Name       string            `json:"name"`        // e.g. "OwlayAI · WorkBuddy"
	SourceKind string            `json:"source_kind"` // "magpie_plugin" | "api_provider" | "local_provider" | "cloud"
	Models     []AgentModelEntry `json:"models"`
}

// AgentAdapter surgically updates and restores coding agent config files (Magpie pattern).
type AgentAdapter interface {
	AgentID() string
	DisplayName() string
	Detect(homeDir string) AgentWiringStatus
	Wire(homeDir, gatewayURL, apiKey, model string) error
	Disconnect(homeDir string) error
}

// AgentCatalogAdapter is an optional extension implemented by adapters (such as OpenCode and DSH)
// that support publishing OwlayAI Link's full grouped model catalog directly into the agent's config.
type AgentCatalogAdapter interface {
	AgentAdapter
	WireWithCatalog(homeDir, gatewayURL, apiKey, model string, groups []AgentModelGroup) error
}
