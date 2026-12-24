package pipeline

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/seams"
	"mtsec/kernel/tokenizer"
)

// TargetResolver provides candidate upstreams and pricing rules for a logical model + tier.
type TargetResolver interface {
	ResolveTargets(ctx context.Context, principal seams.Principal, model string, tier seams.PoolTier) ([]seams.UpstreamTarget, seams.RoutingStrategy, seams.PricingRule, error)
}

// ExecuteReport captures normalized invocation telemetry for local/cloud dashboards and quota deduction.
type ExecuteReport struct {
	RequestID      string
	Model          string
	IngressProto   seams.WireProtocol
	Headers        http.Header
	TargetID       string
	TargetName     string
	StatusCode     int
	Success        bool
	ErrorMsg       string
	Usage          seams.Usage
	TTFTMillis     int64
	DurationMillis int64
	CreatedAt      time.Time
}

// Engine is the unified high-concurrency inference pipeline shared by Cloud Gateway and Link daemon.
type Engine struct {
	Codecs     map[seams.WireProtocol]seams.ProtocolCodec
	Drivers    map[string]seams.UpstreamDriver
	Router     seams.RoutingPolicy
	Hooks      []seams.RequestHook
	Limiter    seams.RateLimiter
	Pricing    seams.PricingCalculator
	Ledger     seams.BillingLedger
	Resolver   TargetResolver
	OnComplete func(ExecuteReport)

	bufPool sync.Pool
}

func NewEngine() *Engine {
	return &Engine{
		Codecs:  make(map[seams.WireProtocol]seams.ProtocolCodec),
		Drivers: make(map[string]seams.UpstreamDriver),
		bufPool: sync.Pool{
			New: func() any {
				b := make([]byte, 32*1024)
				return &b
			},
		},
	}
}

func (e *Engine) SortHooks() {
	slices.SortFunc(e.Hooks, func(a, b seams.RequestHook) int {
		if a.Priority() < b.Priority() {
			return -1
		}
		if a.Priority() > b.Priority() {
			return 1
		}
		return 0
	})
}

type ExecuteInput struct {
	Principal    seams.Principal
	IngressProto seams.WireProtocol
	Method       string
	Path         string
	ClientIP     string
	Headers      http.Header
	Body         []byte
	TierOverride seams.PoolTier
}

// Execute runs the complete high-concurrency pipeline with Fast Path pass-through,
// automatic Cross-Protocol translation, Pre-TTFT instant failover, and zero-copy SSE streaming.
func (e *Engine) Execute(ctx context.Context, w http.ResponseWriter, in ExecuteInput) error {
	start := time.Now()
	reqID := "req_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	w.Header().Set("X-Request-Id", reqID)

	codec, ok := e.Codecs[in.IngressProto]
	if !ok {
		http.Error(w, "unsupported protocol", http.StatusNotFound)
		return fmt.Errorf("codec %q not mounted", in.IngressProto)
	}

	writeErr := func(status int, code, msg string) error {
		ct, payload := codec.FormatError(status, code, msg)
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(status)
		_, _ = w.Write(payload)
		return errors.New(msg)
	}

	meta, err := codec.ExtractMeta(&http.Request{Method: in.Method, Header: in.Headers}, in.Body)
	if err != nil {
		return writeErr(http.StatusBadRequest, "invalid_request", err.Error())
	}
	if len(in.Principal.AllowedModels) > 0 && !in.Principal.AllowedModels[meta.Model] {
		return writeErr(http.StatusForbidden, "model_not_allowed", fmt.Sprintf("model %q is not enabled for this credential", meta.Model))
	}

	tier := in.Principal.AllowedTier
	if in.TierOverride != "" {
		tier = in.TierOverride
	}
	if tier == "" {
		tier = seams.PoolOfficial
	}
	// Anti-arbitrage & compliance invariants:
	if tier == seams.PoolCommunity {
		if in.Principal.IsFreeCreditOnly {
			return writeErr(http.StatusForbidden, "community_pool_restricted", "promotional or free credits cannot be spent on community shared nodes")
		}
		if in.Principal.EnterpriseLock || !in.Principal.AllowCommunityPool {
			return writeErr(http.StatusForbidden, "community_pool_blocked", "community shared pool is disabled by workspace policy")
		}
	}

	// 1. 6-Layer Rate Limit & Concurrency Semaphore
	var releaseLimit func()
	if e.Limiter != nil {
		rl, err := e.Limiter.Acquire(ctx, seams.RateLimitCheck{
			IP:              in.ClientIP,
			AccountID:       in.Principal.AccountID,
			APIKeyID:        in.Principal.APIKeyID,
			Tier:            tier,
			EstimatedTokens: meta.EstimatedInputTok,
			KeyRPM:          in.Principal.KeyRPM,
			KeyTPM:          in.Principal.KeyTPM,
			KeyMaxConc:      in.Principal.KeyMaxConcurrent,
		})
		if err != nil {
			return writeErr(http.StatusInternalServerError, "rate_limit_error", err.Error())
		}
		if !rl.Allowed {
			if rl.RetryAfter > 0 {
				w.Header().Set("Retry-After", fmt.Sprintf("%d", max(1, int(rl.RetryAfter.Seconds()))))
			}
			return writeErr(http.StatusTooManyRequests, "rate_limit_exceeded", "rate limit exceeded at layer "+rl.Layer)
		}
		releaseLimit = rl.Release
		if releaseLimit != nil {
			defer releaseLimit()
		}
	}

	// 2. Resolve Upstream Candidates & Tariff
	candidates, strategy, rule, err := e.Resolver.ResolveTargets(ctx, in.Principal, meta.Model, tier)
	if err != nil || len(candidates) == 0 {
		msg := "no healthy upstream available for model " + meta.Model
		if err != nil {
			msg = err.Error()
		}
		return writeErr(http.StatusServiceUnavailable, "no_upstream", msg)
	}

	// 3. Hot Balance Pre-Reservation (prevents overdraft under high concurrency)
	var reservation seams.Reservation
	if e.Ledger != nil && e.Pricing != nil {
		estUsage := seams.Usage{
			InputTokens:  meta.EstimatedInputTok,
			OutputTokens: max(int64(256), meta.MaxOutputTokens/4),
		}
		estCost := e.Pricing.Calculate(rule, estUsage, start, tier == seams.PoolCommunity)
		res, err := e.Ledger.PreReserve(ctx, in.Principal, max(int64(1), estCost.TotalMicro), tier)
		if err != nil {
			return writeErr(http.StatusPaymentRequired, "insufficient_balance", err.Error())
		}
		reservation = res
	}
	settled := false
	defer func() {
		if !settled && e.Ledger != nil && reservation.ID != "" {
			_ = e.Ledger.Release(context.Background(), reservation)
		}
	}()

	// 4. Run OnRequest Hooks (e.g., Bidirectional Secret Masking / Middleware)
	hctx := &seams.HookContext{
		RequestID:      reqID,
		AccountID:      in.Principal.AccountID,
		WorkspaceID:    in.Principal.WorkspaceID,
		Tier:           tier,
		EnterpriseLock: in.Principal.EnterpriseLock,
		State:          make(map[string]any),
	}
	workingBody := in.Body
	for _, h := range e.Hooks {
		var hookErr error
		workingBody, hookErr = h.OnRequest(ctx, hctx, workingBody)
		if hookErr != nil {
			return writeErr(http.StatusBadRequest, "middleware_rejected", hookErr.Error())
		}
	}

	// 5. Rank Candidates via RoutingPolicy (Sticky Cache / Smart / Order / Pace / Rotate / Usage)
	ordered := candidates
	if e.Router != nil {
		ordered, err = e.Router.Select(ctx, seams.RouteRequest{
			Model:          meta.Model,
			Tier:           tier,
			Strategy:       strategy,
			SessionKey:     meta.SessionKey,
			EnterpriseLock: in.Principal.EnterpriseLock,
		}, candidates)
		if err != nil || len(ordered) == 0 {
			return writeErr(http.StatusServiceUnavailable, "routing_unavailable", "all upstream channels are cooling down")
		}
	}

	// 6. Attempt Candidates with Pre-TTFT Instant Failover (429 / 5xx / transport error)
	var (
		chosenTarget seams.UpstreamTarget
		upstreamResp *seams.DispatchResponse
		translated   bool
		upCodec      seams.ProtocolCodec
		lastStatus   = http.StatusBadGateway
		lastErrMsg   = "upstream call failed"
	)

	for _, cand := range ordered {
		driver, ok := e.Drivers[cand.DriverID]
		if !ok {
			continue
		}
		outBody := workingBody
		outPath := in.Path
		isTranslated := false
		var targetCodec seams.ProtocolCodec

		if cand.WireProtocol == in.IngressProto || cand.WireProtocol == "" {
			// FAST PATH: Zero-loss native pass-through! Only rewrite model alias if needed.
			if cand.UpstreamModel != "" && cand.UpstreamModel != meta.Model {
				if rewritten, err := codec.RewriteModel(outBody, cand.UpstreamModel); err == nil {
					outBody = rewritten
				}
			}
		} else {
			// TRANSLATE PATH: Cross-protocol canonical conversion (e.g., Anthropic -> OpenAI Chat).
			tc, ok := e.Codecs[cand.WireProtocol]
			if !ok || !codec.CanTranslate() || !tc.CanTranslate() {
				continue
			}
			canon, err := codec.ToCanonical(outBody)
			if err != nil {
				continue
			}
			if cand.UpstreamModel != "" {
				canon.Model = cand.UpstreamModel
			}
			encoded, err := tc.FromCanonical(canon)
			if err != nil {
				continue
			}
			outBody = encoded
			isTranslated = true
			targetCodec = tc
			switch cand.WireProtocol {
			case seams.WireOpenAIChat:
				outPath = "/v1/chat/completions"
			case seams.WireOpenAIResponses:
				outPath = "/v1/responses"
			case seams.WireAnthropic:
				outPath = "/v1/messages"
			}
		}

		resp, err := driver.Dispatch(ctx, seams.DispatchRequest{
			RequestID:    reqID,
			Target:       cand,
			IngressProto: in.IngressProto,
			Method:       in.Method,
			Path:         outPath,
			Headers:      meta.PassThroughHeader,
			Body:         outBody,
			Stream:       meta.Stream,
			TTFTTimeout:  30 * time.Second,
			IdleTimeout:  90 * time.Second,
		})
		if err != nil {
			lastErrMsg = err.Error()
			if e.Router != nil {
				e.Router.RecordFailure(cand.ID, http.StatusBadGateway, 10*time.Second)
			}
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode == http.StatusPaymentRequired ||
			resp.StatusCode == http.StatusUnauthorized ||
			resp.StatusCode == http.StatusForbidden ||
			resp.StatusCode >= 500 {
			errSnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			lastStatus = resp.StatusCode
			if len(errSnippet) > 0 {
				lastErrMsg = string(errSnippet)
			}
			if e.Router != nil {
				e.Router.RecordFailure(cand.ID, resp.StatusCode, 15*time.Second)
			}
			if e.OnComplete != nil {
				e.OnComplete(ExecuteReport{
					RequestID:      reqID,
					Model:          meta.Model,
					IngressProto:   in.IngressProto,
					Headers:        in.Headers,
					TargetID:       cand.ID,
					TargetName:     cand.Name,
					StatusCode:     resp.StatusCode,
					Success:        false,
					ErrorMsg:       lastErrMsg,
					TTFTMillis:     time.Since(start).Milliseconds(),
					DurationMillis: time.Since(start).Milliseconds(),
					CreatedAt:      start.UTC(),
				})
			}
			// Pre-TTFT instant failover: buyer has received 0 bytes so far!
			continue
		}

		chosenTarget = cand
		upstreamResp = resp
		translated = isTranslated
		upCodec = targetCodec
		break
	}

	if upstreamResp == nil {
		return writeErr(lastStatus, "upstream_failed", lastErrMsg)
	}
	defer upstreamResp.Body.Close()

	ttft := time.Since(start)
	if e.Router != nil && upstreamResp.StatusCode < 400 {
		e.Router.RecordSuccess(chosenTarget.ID, meta.SessionKey, meta.Model, ttft)
	}

	// Copy safe response headers
	for k, vals := range upstreamResp.Headers {
		kl := strings.ToLower(k)
		if kl == "content-length" || kl == "transfer-encoding" || kl == "connection" {
			continue
		}
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("X-Mtsec-Pool", string(chosenTarget.Tier))
	w.Header().Set("X-Mtsec-Channel", chosenTarget.ID)
	if translated {
		w.Header().Set("X-Mtsec-Translated", "true")
	}

	var usage seams.Usage
	var deliveredBytes int64

	if meta.Stream && upstreamResp.StatusCode < 400 {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(upstreamResp.StatusCode)

		rc := http.NewResponseController(w)
		if translated {
			usage, deliveredBytes = e.streamTranslated(ctx, w, rc, upstreamResp.Body, upCodec, codec, hctx)
		} else {
			usage, deliveredBytes = e.streamFastPath(ctx, w, rc, upstreamResp.Body, codec, hctx)
		}
	} else {
		rawResp, _ := io.ReadAll(upstreamResp.Body)
		if translated && upstreamResp.StatusCode < 400 {
			if canonResp, err := upCodec.ResponseToCanonical(rawResp); err == nil {
				usage = canonResp.Usage
				if chosenTarget.UpstreamModel != "" && chosenTarget.UpstreamModel != meta.Model {
					canonResp.Model = meta.Model
				}
				if outResp, err := codec.ResponseFromCanonical(canonResp); err == nil {
					rawResp = outResp
				}
			}
		} else {
			usage = codec.SniffUsage(rawResp, false)
		}
		for i := len(e.Hooks) - 1; i >= 0; i-- {
			if restored, err := e.Hooks[i].OnResponse(ctx, hctx, rawResp); err == nil {
				rawResp = restored
			}
		}
		deliveredBytes = int64(len(rawResp))
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(upstreamResp.StatusCode)
		_, _ = w.Write(rawResp)
	}

	// Merge edge-reported usage fallback & run anti-cheat tokenizer cross-check for community shared nodes.
	if usage.OutputTokens == 0 && upstreamResp.ReportedUsage != nil {
		usage = *upstreamResp.ReportedUsage
	}
	if usage.InputTokens == 0 && upstreamResp.StatusCode < 400 {
		usage.InputTokens = meta.EstimatedInputTok
	}
	antiCheatFlagged := false
	if chosenTarget.Tier == seams.PoolCommunity && upstreamResp.StatusCode < 400 {
		check := tokenizer.VerifySharedNodeOutput(usage.OutputTokens, usage.ReasoningTokens, deliveredBytes)
		usage.OutputTokens = check.AcceptedTokens
		antiCheatFlagged = check.Flagged
	}
	usage.GeneratedTextBytes = deliveredBytes

	if e.OnComplete != nil {
		e.OnComplete(ExecuteReport{
			RequestID:      reqID,
			Model:          meta.Model,
			IngressProto:   in.IngressProto,
			Headers:        in.Headers,
			TargetID:       chosenTarget.ID,
			TargetName:     chosenTarget.Name,
			StatusCode:     upstreamResp.StatusCode,
			Success:        upstreamResp.StatusCode < 400,
			Usage:          usage,
			TTFTMillis:     ttft.Milliseconds(),
			DurationMillis: time.Since(start).Milliseconds(),
			CreatedAt:      start.UTC(),
		})
	}

	// 7. Final Precision Billing & Tri-Party Settlement
	if e.Ledger != nil && e.Pricing != nil {
		var breakdown seams.PriceBreakdown
		if upstreamResp.StatusCode < 400 {
			breakdown = e.Pricing.Calculate(rule, usage, start, chosenTarget.Tier == seams.PoolCommunity)
		}
		_ = e.Ledger.Settle(context.Background(), seams.SettlementRecord{
			RequestID:        reqID,
			ReservationID:    reservation.ID,
			AccountID:        in.Principal.AccountID,
			WorkspaceID:      in.Principal.WorkspaceID,
			APIKeyID:         in.Principal.APIKeyID,
			LinkDeviceID:     in.Principal.LinkDeviceID,
			Model:            meta.Model,
			IngressProtocol:  in.IngressProto,
			Tier:             chosenTarget.Tier,
			UpstreamID:       chosenTarget.ID,
			EdgeNodeID:       chosenTarget.EdgeNodeID,
			SharerAccountID:  chosenTarget.SharerAccountID,
			Usage:            usage,
			Breakdown:        breakdown,
			StatusCode:       upstreamResp.StatusCode,
			TTFTMillis:       ttft.Milliseconds(),
			DurationMillis:   time.Since(start).Milliseconds(),
			AntiCheatFlagged: antiCheatFlagged,
			CreatedAt:        start.UTC(),
		})
		settled = true
	}

	return nil
}

func (e *Engine) streamFastPath(ctx context.Context, w io.Writer, rc *http.ResponseController, body io.Reader, codec seams.ProtocolCodec, hctx *seams.HookContext) (seams.Usage, int64) {
	var totalUsage seams.Usage
	var delivered int64
	scanner := bufio.NewScanner(body)
	bufPtr := e.bufPool.Get().(*[]byte)
	defer e.bufPool.Put(bufPtr)
	scanner.Buffer(*bufPtr, 2*1024*1024)

	for scanner.Scan() {
		line := append(scanner.Bytes(), '\n')
		for i := len(e.Hooks) - 1; i >= 0; i-- {
			if restored, err := e.Hooks[i].OnStreamChunk(ctx, hctx, line); err == nil {
				line = restored
			}
		}
		if u := codec.SniffUsage(line, true); u.InputTokens > 0 || u.OutputTokens > 0 || u.CacheReadTokens > 0 || u.CacheCreation5mTokens > 0 || u.CacheCreation1hTokens > 0 {
			mergeUsage(&totalUsage, u)
		}
		n, err := w.Write(line)
		delivered += int64(n)
		_ = rc.Flush()
		if err != nil {
			break
		}
	}
	return totalUsage, delivered
}

func (e *Engine) streamTranslated(ctx context.Context, w io.Writer, rc *http.ResponseController, body io.Reader, upCodec, inCodec seams.ProtocolCodec, hctx *seams.HookContext) (seams.Usage, int64) {
	var totalUsage seams.Usage
	var delivered int64
	state := make(map[string]any)
	scanner := bufio.NewScanner(body)
	bufPtr := e.bufPool.Get().(*[]byte)
	defer e.bufPool.Put(bufPtr)
	scanner.Buffer(*bufPtr, 2*1024*1024)

	for scanner.Scan() {
		raw := bytes.TrimSpace(scanner.Bytes())
		if len(raw) == 0 {
			continue
		}
		deltas, err := upCodec.StreamChunkToCanonical(raw)
		if err != nil {
			continue
		}
		for _, delta := range deltas {
			if delta.Usage != nil {
				mergeUsage(&totalUsage, *delta.Usage)
			}
			outChunks, err := inCodec.StreamDeltaFromCanonical(delta, state)
			if err != nil {
				continue
			}
			for _, chunk := range outChunks {
				for i := len(e.Hooks) - 1; i >= 0; i-- {
					if restored, err := e.Hooks[i].OnStreamChunk(ctx, hctx, chunk); err == nil {
						chunk = restored
					}
				}
				n, err := w.Write(chunk)
				delivered += int64(n)
				_ = rc.Flush()
				if err != nil {
					return totalUsage, delivered
				}
			}
		}
	}
	return totalUsage, delivered
}

func mergeUsage(dst *seams.Usage, src seams.Usage) {
	if src.InputTokens > dst.InputTokens {
		dst.InputTokens = src.InputTokens
	}
	if src.CacheCreation5mTokens > dst.CacheCreation5mTokens {
		dst.CacheCreation5mTokens = src.CacheCreation5mTokens
	}
	if src.CacheCreation1hTokens > dst.CacheCreation1hTokens {
		dst.CacheCreation1hTokens = src.CacheCreation1hTokens
	}
	if src.CacheReadTokens > dst.CacheReadTokens {
		dst.CacheReadTokens = src.CacheReadTokens
	}
	if src.OutputTokens > dst.OutputTokens {
		dst.OutputTokens = src.OutputTokens
	}
	if src.ReasoningTokens > dst.ReasoningTokens {
		dst.ReasoningTokens = src.ReasoningTokens
	}
	if src.ToolCalls > dst.ToolCalls {
		dst.ToolCalls = src.ToolCalls
	}
}
