package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const maxTelemetryRecords = 500

// TelemetryRecord captures one local/cloud AI inference invocation in the exact
// detail shown in the live Invocation Statistics table (input, output, cache hit %,
// estimated USD cost, TTFT, total latency, TPS, status).
type TelemetryRecord struct {
	ID             string    `json:"id"`
	Source         string    `json:"source"`
	Model          string    `json:"model"`
	ProviderName   string    `json:"provider_name,omitempty"`
	AccountID      string    `json:"account_id,omitempty"`
	AccountLabel   string    `json:"account_label,omitempty"`
	InputTokens    int64     `json:"input_tokens"`
	CacheReadTok   int64     `json:"cache_read_tokens"`
	CacheWriteTok  int64     `json:"cache_write_tokens"`
	OutputTokens   int64     `json:"output_tokens"`
	CacheHitRate   float64   `json:"cache_hit_rate"` // 0..100
	CostUSD        float64   `json:"cost_usd"`       // <0 means unknown / free
	TTFTMillis     int64     `json:"ttft_millis"`
	DurationMillis int64     `json:"duration_millis"`
	TokensPerSec   float64   `json:"tokens_per_sec"` // 0 means N/A ("—")
	StatusCode     int       `json:"status_code"`
	Success        bool      `json:"success"`
	ErrorMsg       string    `json:"error_msg,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// TelemetrySummary aggregates KPI metrics across recorded calls.
type TelemetrySummary struct {
	TotalRequests     int     `json:"total_requests"`
	SuccessRequests   int     `json:"success_requests"`
	SuccessRate       float64 `json:"success_rate"`
	TotalInputTokens  int64   `json:"total_input_tokens"`
	TotalOutputTokens int64   `json:"total_output_tokens"`
	AvgCacheHitRate   float64 `json:"avg_cache_hit_rate"`
	TotalCostUSD      float64 `json:"total_cost_usd"`
	AvgTTFTMillis     int64   `json:"avg_ttft_millis"`
	AvgDurationMillis int64   `json:"avg_duration_millis"`
	AvgTokensPerSec   float64 `json:"avg_tokens_per_sec"`
}

// TelemetryStore persists recent invocation telemetry atomically to telemetry.json.
type TelemetryStore struct {
	path    string
	mu      sync.RWMutex
	records []TelemetryRecord
}

func OpenTelemetry(dir string) *TelemetryStore {
	if dir == "" {
		dir = DefaultDir()
	}
	_ = os.MkdirAll(dir, 0o700)
	ts := &TelemetryStore{
		path: filepath.Join(dir, "telemetry.json"),
	}
	if raw, err := os.ReadFile(ts.path); err == nil {
		_ = json.Unmarshal(raw, &ts.records)
	}
	return ts
}

func (t *TelemetryStore) Append(rec TelemetryRecord) {
	t.mu.Lock()
	defer t.mu.Unlock()
	// Prepend newest first for instant dashboard display.
	t.records = append([]TelemetryRecord{rec}, t.records...)
	if len(t.records) > maxTelemetryRecords {
		t.records = t.records[:maxTelemetryRecords]
	}
	t.saveLocked()
}

func (t *TelemetryStore) List() []TelemetryRecord {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return slices.Clone(t.records)
}

func (t *TelemetryStore) Clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.records = nil
	t.saveLocked()
}

func (t *TelemetryStore) Summary() TelemetrySummary {
	t.mu.RLock()
	defer t.mu.RUnlock()
	var s TelemetrySummary
	s.TotalRequests = len(t.records)
	if s.TotalRequests == 0 {
		return s
	}
	var sumCache, sumTPS float64
	var cntCache, cntTPS int
	var sumTTFT, sumDur int64
	for _, r := range t.records {
		if r.Success {
			s.SuccessRequests++
		}
		s.TotalInputTokens += r.InputTokens
		s.TotalOutputTokens += r.OutputTokens
		if r.CacheHitRate > 0 {
			sumCache += r.CacheHitRate
			cntCache++
		}
		if r.CostUSD > 0 {
			s.TotalCostUSD += r.CostUSD
		}
		sumTTFT += r.TTFTMillis
		sumDur += r.DurationMillis
		if r.TokensPerSec > 0 {
			sumTPS += r.TokensPerSec
			cntTPS++
		}
	}
	s.SuccessRate = float64(s.SuccessRequests) * 100 / float64(s.TotalRequests)
	if cntCache > 0 {
		s.AvgCacheHitRate = sumCache / float64(cntCache)
	}
	if cntTPS > 0 {
		s.AvgTokensPerSec = sumTPS / float64(cntTPS)
	}
	s.AvgTTFTMillis = sumTTFT / int64(s.TotalRequests)
	s.AvgDurationMillis = sumDur / int64(s.TotalRequests)
	return s
}

func (t *TelemetryStore) saveLocked() {
	raw, err := json.MarshalIndent(t.records, "", "  ")
	if err != nil {
		return
	}
	tmp := t.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		_ = os.Rename(tmp, t.path)
	}
}

// EstimateModelCostUSD estimates invocation USD cost using mainstream model tariffs
// (prompt / cache-read / output per 1M tokens). Returns -1 for unknown/free local models.
func EstimateModelCostUSD(model string, inputTok, cacheReadTok, outputTok int64) float64 {
	m := strings.ToLower(strings.TrimSpace(model))
	var inPerM, cachePerM, outPerM float64
	switch {
	case strings.Contains(m, "claude-opus"):
		inPerM, cachePerM, outPerM = 15.0, 1.5, 75.0
	case strings.Contains(m, "claude-sonnet"):
		inPerM, cachePerM, outPerM = 3.0, 0.30, 15.0
	case strings.Contains(m, "claude-haiku"):
		inPerM, cachePerM, outPerM = 0.80, 0.08, 4.0
	case strings.Contains(m, "gpt-5") || strings.Contains(m, "o3") || strings.Contains(m, "codex"):
		inPerM, cachePerM, outPerM = 2.50, 0.25, 10.0
	case strings.Contains(m, "gpt-4o-mini"):
		inPerM, cachePerM, outPerM = 0.15, 0.075, 0.60
	case strings.Contains(m, "gpt-4"):
		inPerM, cachePerM, outPerM = 2.50, 1.25, 10.0
	case strings.Contains(m, "gemini-4-neon") || strings.Contains(m, "gemini-2.5-pro") || strings.Contains(m, "gemini-pro"):
		inPerM, cachePerM, outPerM = 1.25, 0.18, 10.0
	case strings.Contains(m, "gemini") && (strings.Contains(m, "flash") || strings.Contains(m, "helium")):
		return -1 // free / ultra-low tier shows "—" just like Magpie/T3
	case strings.Contains(m, "deepseek"):
		inPerM, cachePerM, outPerM = 0.27, 0.07, 1.10
	case strings.Contains(m, "kimi") || strings.Contains(m, "glm") || strings.Contains(m, "qwen"):
		inPerM, cachePerM, outPerM = 0.50, 0.10, 2.00
	default:
		if inputTok == 0 && outputTok == 0 {
			return -1
		}
		inPerM, cachePerM, outPerM = 1.0, 0.15, 4.0
	}
	uncachedIn := max(int64(0), inputTok-cacheReadTok)
	cost := (float64(uncachedIn)*inPerM + float64(cacheReadTok)*cachePerM + float64(outputTok)*outPerM) / 1_000_000.0
	return cost
}
