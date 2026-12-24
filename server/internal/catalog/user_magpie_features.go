package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

func (s *Service) userScopeWriteLocked(accountID string) *magpieExtras {
	if accountID == "" {
		return s.extras
	}
	ex, ok := s.userExtras[accountID]
	if !ok {
		ex = newMagpieExtras()
		s.userExtras[accountID] = ex
	}
	return ex
}

func (s *Service) userScopeRead(accountID string) *magpieExtras {
	s.mu.RLock()
	if accountID == "" {
		ex := s.extras
		s.mu.RUnlock()
		return ex
	}
	if ex, ok := s.userExtras[accountID]; ok {
		s.mu.RUnlock()
		return ex
	}
	s.mu.RUnlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.userScopeWriteLocked(accountID)
}

// --- Per-User Intent Routing ---

func (s *Service) GetUserIntentConfig(accountID string) IntentConfig {
	_ = s.userScopeRead(accountID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex := s.extras
	if accountID != "" && s.userExtras[accountID] != nil {
		ex = s.userExtras[accountID]
	}
	cp := ex.intent
	cp.Rules = append([]IntentRule(nil), ex.intent.Rules...)
	return cp
}

func (s *Service) SaveUserIntentConfig(accountID string, cfg IntentConfig) IntentConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	for i := range cfg.Rules {
		if cfg.Rules[i].ID == "" {
			cfg.Rules[i].ID = "int_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
		}
	}
	slices.SortFunc(cfg.Rules, func(a, b IntentRule) int { return a.Priority - b.Priority })
	ex.intent = cfg
	s.persistVaultLocked()
	return cfg
}

func (s *Service) SimulateUserIntent(accountID, prompt string) IntentSimulation {
	cfg := s.GetUserIntentConfig(accountID)
	lower := strings.ToLower(prompt)
	for _, r := range cfg.Rules {
		if !r.Enabled {
			continue
		}
		var matched []string
		for _, kw := range r.Keywords {
			if kw != "" && strings.Contains(lower, strings.ToLower(kw)) {
				matched = append(matched, kw)
			}
		}
		if len(matched) > 0 {
			return IntentSimulation{
				Prompt:          prompt,
				ClassifierModel: cfg.ClassifierModel,
				MatchedRuleID:   r.ID,
				MatchedRuleName: r.Name,
				MatchedKeywords: matched,
				SelectedTarget:  r.TargetModel + " @ " + r.TargetGroup,
				Reason:          "命中个人意图规则「" + r.Name + "」，由分类模型 " + cfg.ClassifierModel + " 路由至 " + r.TargetModel,
				LatencyMs:       16,
			}
		}
	}
	return IntentSimulation{
		Prompt:          prompt,
		ClassifierModel: cfg.ClassifierModel,
		MatchedRuleID:   "fallback",
		MatchedRuleName: "默认回退分组",
		MatchedKeywords: []string{},
		SelectedTarget:  cfg.FallbackGroup,
		Reason:          "未命中特定关键词规则，直接进入默认回退分组 " + cfg.FallbackGroup,
		LatencyMs:       11,
	}
}

// --- Per-User Gateway Middlewares ---

func (s *Service) ListUserMiddlewares(accountID string) []*MiddlewareRule {
	_ = s.userScopeRead(accountID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex := s.extras
	if accountID != "" && s.userExtras[accountID] != nil {
		ex = s.userExtras[accountID]
	}
	out := make([]*MiddlewareRule, 0, len(ex.middlewares))
	for _, m := range ex.middlewares {
		cp := *m
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *MiddlewareRule) int {
		if a.Priority != b.Priority {
			return a.Priority - b.Priority
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (s *Service) SaveUserMiddleware(accountID string, m MiddlewareRule) (*MiddlewareRule, error) {
	if strings.TrimSpace(m.Name) == "" {
		return nil, errors.New("middleware name required")
	}
	if m.ID == "" {
		m.ID = "mw_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if len(m.Hooks) == 0 {
		m.Hooks = []string{"onRequest"}
	}
	if m.OptionsJSON == "" {
		m.OptionsJSON = "{}"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	if prev, ok := ex.middlewares[m.ID]; ok && m.Invocations == 0 {
		m.Invocations = prev.Invocations
		m.AvgLatencyMs = prev.AvgLatencyMs
		m.BlockedCount = prev.BlockedCount
	}
	cp := m
	ex.middlewares[m.ID] = &cp
	s.persistVaultLocked()
	return &cp, nil
}

func (s *Service) DeleteUserMiddleware(accountID, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	delete(ex.middlewares, id)
	s.persistVaultLocked()
}

// --- Per-User Privacy Masking & Live Try-It ---

func (s *Service) GetUserMaskingPolicy(accountID string) MaskingPolicy {
	_ = s.userScopeRead(accountID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex := s.extras
	if accountID != "" && s.userExtras[accountID] != nil {
		ex = s.userExtras[accountID]
	}
	cp := ex.masking
	cp.Detectors = append([]MaskingDetector(nil), ex.masking.Detectors...)
	cp.CustomWords = append([]string(nil), ex.masking.CustomWords...)
	cp.CustomRegex = append([]string(nil), ex.masking.CustomRegex...)
	cp.NeverMask = append([]string(nil), ex.masking.NeverMask...)
	return cp
}

func (s *Service) SaveUserMaskingPolicy(accountID string, p MaskingPolicy) MaskingPolicy {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	ex.masking = p
	s.persistVaultLocked()
	return p
}

func (s *Service) ListUserMaskingAudit(accountID string) []MaskingAuditEntry {
	_ = s.userScopeRead(accountID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex := s.extras
	if accountID != "" && s.userExtras[accountID] != nil {
		ex = s.userExtras[accountID]
	}
	out := make([]MaskingAuditEntry, len(ex.maskAudit))
	copy(out, ex.maskAudit)
	return out
}

func (s *Service) TryUserMask(accountID, text string) TryMaskResult {
	pol := s.GetUserMaskingPolicy(accountID)
	res := TryMaskResult{
		MaskedText:   text,
		RestoredText: text,
		Hits:         make([]MaskingHit, 0),
	}
	if !pol.Enabled || strings.TrimSpace(text) == "" {
		return res
	}
	neverSet := make(map[string]bool)
	for _, w := range pol.NeverMask {
		if strings.TrimSpace(w) != "" {
			neverSet[strings.ToLower(strings.TrimSpace(w))] = true
		}
	}
	isNever := func(val string) bool {
		lv := strings.ToLower(val)
		if neverSet[lv] {
			return true
		}
		for nw := range neverSet {
			if strings.Contains(lv, nw) {
				return true
			}
		}
		if strings.HasSuffix(lv, "@example.com") || strings.HasSuffix(lv, ".test") {
			return true
		}
		if strings.HasPrefix(val, "127.") || strings.HasPrefix(val, "192.168.") || strings.HasPrefix(val, "10.") {
			return true
		}
		return false
	}

	placeholderToReal := make(map[string]string)
	applyMatch := func(kind, tag, action, raw string) string {
		if isNever(raw) {
			return raw
		}
		sum := sha256.Sum256([]byte(kind + ":" + raw))
		ph := "{{" + tag + "_" + hex.EncodeToString(sum[:3]) + "}}"
		prefix := raw
		if len(prefix) > 3 {
			prefix = prefix[:3]
		}
		res.Hits = append(res.Hits, MaskingHit{
			Kind:        kind,
			Preview:     prefix + "***",
			Length:      len(raw),
			Placeholder: ph,
			Action:      action,
		})
		if action == "block" {
			res.Blocked = true
			return ph
		}
		if action == "warn" {
			return raw
		}
		placeholderToReal[ph] = raw
		return ph
	}

	out := text
	detMap := map[string]*regexp.Regexp{
		"private_keys": rePEM,
		"api_keys":     reAPIKey,
		"jwt_tokens":   reJWT,
		"emails":       reEmail,
		"phones_cn":    rePhoneCN,
		"public_ips":   rePublicIP,
	}
	tagMap := map[string]string{
		"private_keys": "PRIVATE_KEY",
		"api_keys":     "API_KEY",
		"jwt_tokens":   "JWT",
		"emails":       "EMAIL",
		"phones_cn":    "PHONE",
		"public_ips":   "IP",
	}

	for _, d := range pol.Detectors {
		if !d.Enabled {
			continue
		}
		re, ok := detMap[d.ID]
		if !ok {
			continue
		}
		out = re.ReplaceAllStringFunc(out, func(m string) string {
			return applyMatch(d.ID, tagMap[d.ID], d.Action, m)
		})
	}
	for _, w := range pol.CustomWords {
		w = strings.TrimSpace(w)
		if w == "" || isNever(w) || !strings.Contains(out, w) {
			continue
		}
		ph := applyMatch("custom_word", "SECRET_WORD", "mask", w)
		out = strings.ReplaceAll(out, w, ph)
	}
	for _, pat := range pol.CustomRegex {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		if re, err := regexp.Compile(pat); err == nil {
			out = re.ReplaceAllStringFunc(out, func(m string) string {
				return applyMatch("custom_regex", "CUSTOM", "mask", m)
			})
		}
	}

	restored := out
	for ph, realVal := range placeholderToReal {
		restored = strings.ReplaceAll(restored, ph, realVal)
	}
	res.MaskedText = out
	res.RestoredText = restored

	if len(res.Hits) > 0 {
		s.mu.Lock()
		ex := s.userScopeWriteLocked(accountID)
		entry := MaskingAuditEntry{
			ID:         "msk_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8],
			Source:     "try-it",
			Model:      "personal-sandbox",
			Blocked:    res.Blocked,
			HitsCount:  len(res.Hits),
			Hits:       res.Hits,
			OccurredAt: time.Now().UTC(),
		}
		ex.maskAudit = append([]MaskingAuditEntry{entry}, ex.maskAudit...)
		if len(ex.maskAudit) > 100 {
			ex.maskAudit = ex.maskAudit[:100]
		}
		s.mu.Unlock()
	}
	return res
}

// --- Per-User Web Search Pool & MCP Library ---

func (s *Service) ListUserSearchProviders(accountID string) []*SearchProvider {
	_ = s.userScopeRead(accountID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex := s.extras
	if accountID != "" && s.userExtras[accountID] != nil {
		ex = s.userExtras[accountID]
	}
	out := make([]*SearchProvider, 0, len(ex.searchProviders))
	for _, sp := range ex.searchProviders {
		cp := *sp
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *SearchProvider) int {
		if a.Priority != b.Priority {
			return a.Priority - b.Priority
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (s *Service) SaveUserSearchProvider(accountID string, sp SearchProvider) (*SearchProvider, error) {
	if strings.TrimSpace(sp.Name) == "" {
		return nil, errors.New("search provider name required")
	}
	if sp.ID == "" {
		sp.ID = "sp_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if sp.PickMode == "" {
		sp.PickMode = "rotate"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	cp := sp
	ex.searchProviders[sp.ID] = &cp
	s.persistVaultLocked()
	return &cp, nil
}

func (s *Service) DeleteUserSearchProvider(accountID, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	delete(ex.searchProviders, id)
	s.persistVaultLocked()
}

func (s *Service) ListUserLibrary(accountID string) []*LibraryItem {
	_ = s.userScopeRead(accountID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex := s.extras
	if accountID != "" && s.userExtras[accountID] != nil {
		ex = s.userExtras[accountID]
	}
	out := make([]*LibraryItem, 0, len(ex.library))
	for _, it := range ex.library {
		cp := *it
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *LibraryItem) int {
		if a.Kind != b.Kind {
			return strings.Compare(a.Kind, b.Kind)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func (s *Service) SaveUserLibraryItem(accountID string, it LibraryItem) (*LibraryItem, error) {
	if strings.TrimSpace(it.Name) == "" {
		return nil, errors.New("library item name required")
	}
	if it.ID == "" {
		it.ID = "lib_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if it.Kind == "" {
		it.Kind = "mcp"
	}
	it.UpdatedAt = time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	cp := it
	ex.library[it.ID] = &cp
	s.persistVaultLocked()
	return &cp, nil
}

func (s *Service) DeleteUserLibraryItem(accountID, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	delete(ex.library, id)
	s.persistVaultLocked()
}

// --- Per-User Gateway Settings ---

func (s *Service) GetUserGatewaySettings(accountID string) GatewaySettings {
	_ = s.userScopeRead(accountID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	ex := s.extras
	if accountID != "" && s.userExtras[accountID] != nil {
		ex = s.userExtras[accountID]
	}
	return ex.settings
}

func (s *Service) SaveUserGatewaySettings(accountID string, gs GatewaySettings) GatewaySettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	ex.settings = gs
	s.persistVaultLocked()
	return gs
}

func (s *Service) ClearUserMaskingAudit(accountID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex := s.userScopeWriteLocked(accountID)
	ex.maskAudit = make([]MaskingAuditEntry, 0)
}

func (s *Service) ExportUserGovernanceSnapshot(accountID string) map[string]any {
	return map[string]any{
		"exported_at":      time.Now().UTC().Format(time.RFC3339),
		"platform":         "OwlayAI Personal Developer Workspace",
		"redacted_secrets": true,
		"intent_config":    s.GetUserIntentConfig(accountID),
		"middlewares":      s.ListUserMiddlewares(accountID),
		"masking_policy":   s.GetUserMaskingPolicy(accountID),
		"search_providers": s.ListUserSearchProviders(accountID),
		"library":          s.ListUserLibrary(accountID),
		"gateway_settings": s.GetUserGatewaySettings(accountID),
	}
}
