package ledger

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"mtsec/kernel/seams"
	"mtsec/server/internal/identity"
)

const MicroPerCredit int64 = 1_000_000

type Wallet struct {
	WorkspaceID            string    `json:"workspace_id"`
	PermanentMicro         int64     `json:"permanent_micro"`
	PromoMicro             int64     `json:"promo_micro"`
	ReservedMicro          int64     `json:"reserved_micro"`
	PendingEarningsMicro   int64     `json:"pending_earnings_micro"`
	AvailableEarningsMicro int64     `json:"available_earnings_micro"`
	UpdatedAt              time.Time `json:"updated_at"`
}

type TriPartySettlement struct {
	ID               string    `json:"id"`
	RequestID        string    `json:"request_id"`
	BuyerWorkspaceID string    `json:"buyer_workspace_id"`
	SharerAccountID  string    `json:"sharer_account_id"`
	EdgeNodeID       string    `json:"edge_node_id"`
	TotalMicro       int64     `json:"total_micro"`
	SharerMicro      int64     `json:"sharer_micro"`
	PlatformFeeMicro int64     `json:"platform_fee_micro"`
	Status           string    `json:"status"` // pending | matured | clawed_back | converted
	MaturesAt        time.Time `json:"matures_at"`
	CreatedAt        time.Time `json:"created_at"`
}

type MarginSummary struct {
	TotalRequests        int64 `json:"total_requests"`
	TotalRevenueMicro    int64 `json:"total_revenue_micro"`
	TotalCostMicro       int64 `json:"total_cost_micro"`
	TotalSharerMicro     int64 `json:"total_sharer_micro"`
	GrossMarginMicro     int64 `json:"gross_margin_micro"`
	AntiCheatFlaggedCnt  int64 `json:"anti_cheat_flagged_count"`
	CommunityPoolReqCnt  int64 `json:"community_pool_requests"`
}

// Service is the non-bypassable financial ledger kernel handling atomic pre-reservation,
// post-stream settlement, tri-party sharer payouts, credit swaps, and metadata-only audit logs.
type Service struct {
	identity     *identity.Service
	cooldown     time.Duration
	swapBonusBPS int64

	mu           sync.RWMutex
	wallets      map[string]*Wallet             // workspaceID -> wallet
	reservations map[string]seams.Reservation   // resID -> reservation
	usageLogs    []seams.SettlementRecord       // metadata-only (zero prompt bodies stored)
	settlements  map[string]*TriPartySettlement // id -> tri-party record
	redeemCodes  map[string]int64               // legacy index kept in sync
	redeemCards  map[string]*RedeemCard         // rich commercial redeem cards
	transactions []WalletTransaction            // immutable financial audit ledger
	traces       []TrafficTrace                 // site-wide zero-plaintext routing & context traces
	sharerWsMap  map[string]string              // accountID -> personal workspaceID for earnings
	onAntiCheat  func(nodeID string)
}

func NewService(idSvc *identity.Service, cooldown time.Duration) *Service {
	if cooldown <= 0 {
		cooldown = 72 * time.Hour // default T+3 anti-cheat cooldown
	}
	return &Service{
		identity:     idSvc,
		cooldown:     cooldown,
		swapBonusBPS: 500, // default +5% credit swap bonus
		wallets:      make(map[string]*Wallet),
		reservations: make(map[string]seams.Reservation),
		settlements:  make(map[string]*TriPartySettlement),
		redeemCodes:  make(map[string]int64),
		redeemCards:  make(map[string]*RedeemCard),
		transactions: make([]WalletTransaction, 0),
		traces:       make([]TrafficTrace, 0),
		sharerWsMap:  make(map[string]string),
	}
}

func (s *Service) UpdateSettlementPolicy(cooldownHours int, swapBonusBPS int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cooldownHours >= 0 {
		s.cooldown = time.Duration(cooldownHours) * time.Hour
	}
	if swapBonusBPS >= 0 && swapBonusBPS <= 3000 {
		s.swapBonusBPS = int64(swapBonusBPS)
	}
}

func (s *Service) SetAntiCheatCallback(fn func(nodeID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onAntiCheat = fn
}

func (s *Service) EnsureWallet(workspaceID, ownerAccountID string, initialPermanentMicro, initialPromoMicro int64) *Wallet {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.wallets[workspaceID]
	if !ok {
		w = &Wallet{
			WorkspaceID:    workspaceID,
			PermanentMicro: initialPermanentMicro,
			PromoMicro:     initialPromoMicro,
			UpdatedAt:      time.Now().UTC(),
		}
		s.wallets[workspaceID] = w
	}
	if ownerAccountID != "" {
		if _, exists := s.sharerWsMap[ownerAccountID]; !exists {
			s.sharerWsMap[ownerAccountID] = workspaceID
		}
	}
	cp := *w
	return &cp
}

func (s *Service) GetWallet(workspaceID string) Wallet {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if w, ok := s.wallets[workspaceID]; ok {
		return *w
	}
	return Wallet{WorkspaceID: workspaceID}
}

func (s *Service) Recharge(workspaceID string, permanentMicro, promoMicro int64) Wallet {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.getOrCreateLocked(workspaceID)
	w.PermanentMicro += permanentMicro
	w.PromoMicro += promoMicro
	w.UpdatedAt = time.Now().UTC()
	return *w
}

func (s *Service) CreateRedeemCode(code string, micro int64) {
	key := strings.ToUpper(strings.TrimSpace(code))
	if key == "" || micro <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.redeemCodes[key] = micro
	s.redeemCards[key] = &RedeemCard{
		Code:           key,
		BatchID:        "batch_single",
		BatchName:      "单张发行卡密",
		CardType:       "credits",
		PermanentMicro: micro,
		Status:         "active",
		CreatedAt:      time.Now().UTC(),
	}
}

func (s *Service) RedeemCode(workspaceID, code string) (Wallet, int64, error) {
	w, card, err := s.RedeemCardForAccount("", workspaceID, "", code)
	if err != nil {
		return Wallet{}, 0, err
	}
	return w, card.PermanentMicro + card.PromoMicro, nil
}

// PreReserve atomically holds estimated micro-credits before dispatching upstream.
// Promotional/free credits cannot be spent on community shared edge nodes (prevents wash-trading arbitrage).
func (s *Service) PreReserve(_ context.Context, p seams.Principal, estimatedMicro int64, tier seams.PoolTier) (seams.Reservation, error) {
	if estimatedMicro <= 0 {
		estimatedMicro = 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.getOrCreateLocked(p.WorkspaceID)
	spendable := w.PermanentMicro + w.PromoMicro - w.ReservedMicro
	if tier == seams.PoolCommunity {
		spendable = w.PermanentMicro - w.ReservedMicro
	}
	if spendable < estimatedMicro {
		return seams.Reservation{}, fmt.Errorf("insufficient balance in workspace %s (available=%d micro, required=%d micro)", p.WorkspaceID, max(int64(0), spendable), estimatedMicro)
	}
	w.ReservedMicro += estimatedMicro
	w.UpdatedAt = time.Now().UTC()

	res := seams.Reservation{
		ID:            "res_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
		AccountID:     p.AccountID,
		WorkspaceID:   p.WorkspaceID,
		ReservedMicro: estimatedMicro,
	}
	s.reservations[res.ID] = res
	return res, nil
}

func (s *Service) Release(_ context.Context, res seams.Reservation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, ok := s.reservations[res.ID]
	if !ok {
		return nil
	}
	delete(s.reservations, res.ID)
	if w, ok := s.wallets[stored.WorkspaceID]; ok {
		w.ReservedMicro = max(int64(0), w.ReservedMicro-stored.ReservedMicro)
		w.UpdatedAt = time.Now().UTC()
	}
	return nil
}

// Settle releases pre-reservation, deducts exact micro-credits (promo first on platform pools,
// permanent-only on community pool), records metadata-only usage log, and performs tri-party sharer payout.
func (s *Service) Settle(_ context.Context, rec seams.SettlementRecord) error {
	s.mu.Lock()
	var antiCheatCb func(string)
	var flaggedNode string

	// 1. Release pre-reserved hold.
	if stored, ok := s.reservations[rec.ReservationID]; ok {
		delete(s.reservations, rec.ReservationID)
		if w, ok := s.wallets[stored.WorkspaceID]; ok {
			w.ReservedMicro = max(int64(0), w.ReservedMicro-stored.ReservedMicro)
		}
	}

	// 2. Deduct actual micro-credit cost from buyer wallet.
	w := s.getOrCreateLocked(rec.WorkspaceID)
	charge := rec.Breakdown.TotalMicro
	if charge > 0 {
		if rec.Tier == seams.PoolCommunity {
			w.PermanentMicro = max(int64(0), w.PermanentMicro-charge)
		} else {
			fromPromo := min(w.PromoMicro, charge)
			w.PromoMicro -= fromPromo
			rem := charge - fromPromo
			w.PermanentMicro = max(int64(0), w.PermanentMicro-rem)
		}
		w.UpdatedAt = time.Now().UTC()
	}

	// 3. Tri-party settlement for shared community edge nodes.
	if rec.Tier == seams.PoolCommunity && rec.SharerAccountID != "" && rec.Breakdown.SharerEarningMicro > 0 {
		tpStatus := "pending"
		sharerMicro := rec.Breakdown.SharerEarningMicro
		if rec.AntiCheatFlagged {
			tpStatus = "clawed_back"
			sharerMicro = 0
			antiCheatCb = s.onAntiCheat
			flaggedNode = rec.EdgeNodeID
		} else if sharerWs := s.sharerWsMap[rec.SharerAccountID]; sharerWs != "" {
			sw := s.getOrCreateLocked(sharerWs)
			sw.PendingEarningsMicro += sharerMicro
			sw.UpdatedAt = time.Now().UTC()
		}
		tp := &TriPartySettlement{
			ID:               "tp_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
			RequestID:        rec.RequestID,
			BuyerWorkspaceID: rec.WorkspaceID,
			SharerAccountID:  rec.SharerAccountID,
			EdgeNodeID:       rec.EdgeNodeID,
			TotalMicro:       charge,
			SharerMicro:      sharerMicro,
			PlatformFeeMicro: rec.Breakdown.PlatformFeeMicro,
			Status:           tpStatus,
			MaturesAt:        rec.CreatedAt.Add(s.cooldown),
			CreatedAt:        rec.CreatedAt,
		}
		s.settlements[tp.ID] = tp
	}

	// 4. Append metadata-only usage log (zero prompt content persisted).
	s.usageLogs = append(s.usageLogs, rec)
	if len(s.usageLogs) > 50000 {
		s.usageLogs = s.usageLogs[len(s.usageLogs)-50000:]
	}
	s.appendLiveTraceLocked(rec)
	s.mu.Unlock()

	if s.identity != nil && rec.APIKeyID != "" && charge > 0 {
		s.identity.RecordKeySpend(rec.APIKeyID, charge)
	}
	if antiCheatCb != nil && flaggedNode != "" {
		antiCheatCb(flaggedNode)
	}
	return nil
}

// MaturePendingEarnings promotes matured T+N pending sharer earnings into available earnings.
func (s *Service) MaturePendingEarnings(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, tp := range s.settlements {
		if tp.Status == "pending" && !now.Before(tp.MaturesAt) {
			tp.Status = "matured"
			if wsID := s.sharerWsMap[tp.SharerAccountID]; wsID != "" {
				w := s.getOrCreateLocked(wsID)
				move := min(w.PendingEarningsMicro, tp.SharerMicro)
				w.PendingEarningsMicro -= move
				w.AvailableEarningsMicro += move
				w.UpdatedAt = now.UTC()
			}
			count++
		}
	}
	return count
}

// ConvertEarningsToCredits swaps sharer earnings into permanent platform credits (with optional 5% bonus incentive!).
func (s *Service) ConvertEarningsToCredits(workspaceID string, micro int64, includePending bool) (Wallet, int64, error) {
	if micro <= 0 {
		return Wallet{}, 0, errors.New("amount must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.getOrCreateLocked(workspaceID)
	avail := w.AvailableEarningsMicro
	if includePending {
		avail += w.PendingEarningsMicro
	}
	if avail < micro {
		return Wallet{}, 0, errors.New("insufficient sharer earnings")
	}
	fromAvail := min(w.AvailableEarningsMicro, micro)
	w.AvailableEarningsMicro -= fromAvail
	rem := micro - fromAvail
	if rem > 0 {
		w.PendingEarningsMicro -= rem
	}
	// Configurable credit-for-credit loyalty bonus (default +5%) keeps value inside the ecosystem.
	credited := micro + (micro * s.swapBonusBPS / 10000)
	w.PermanentMicro += credited
	w.UpdatedAt = time.Now().UTC()
	return *w, credited, nil
}

func (s *Service) ListUsageLogs(workspaceID string, limit int) []seams.SettlementRecord {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]seams.SettlementRecord, 0, min(limit, len(s.usageLogs)))
	for i := len(s.usageLogs) - 1; i >= 0 && len(out) < limit; i-- {
		rec := s.usageLogs[i]
		if workspaceID != "" && rec.WorkspaceID != workspaceID {
			continue
		}
		out = append(out, rec)
	}
	return out
}

func (s *Service) ListSharerSettlements(sharerAccountID string) []*TriPartySettlement {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*TriPartySettlement, 0)
	for _, tp := range s.settlements {
		if sharerAccountID == "" || tp.SharerAccountID == sharerAccountID {
			cp := *tp
			out = append(out, &cp)
		}
	}
	slices.SortFunc(out, func(a, b *TriPartySettlement) int {
		if a.CreatedAt.After(b.CreatedAt) {
			return -1
		}
		if a.CreatedAt.Before(b.CreatedAt) {
			return 1
		}
		return 0
	})
	return out
}

func (s *Service) MarginSummary() MarginSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var sum MarginSummary
	for _, r := range s.usageLogs {
		sum.TotalRequests++
		sum.TotalRevenueMicro += r.Breakdown.TotalMicro
		sum.TotalCostMicro += r.Breakdown.UpstreamCostMicro
		sum.TotalSharerMicro += r.Breakdown.SharerEarningMicro
		if r.AntiCheatFlagged {
			sum.AntiCheatFlaggedCnt++
		}
		if r.Tier == seams.PoolCommunity {
			sum.CommunityPoolReqCnt++
		}
	}
	sum.GrossMarginMicro = sum.TotalRevenueMicro - sum.TotalCostMicro
	return sum
}

func (s *Service) ListRedeemCodes() []map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]map[string]any, 0, len(s.redeemCodes))
	for code, micro := range s.redeemCodes {
		out = append(out, map[string]any{"code": code, "micro": micro})
	}
	slices.SortFunc(out, func(a, b map[string]any) int {
		return strings.Compare(a["code"].(string), b["code"].(string))
	})
	return out
}

func (s *Service) getOrCreateLocked(workspaceID string) *Wallet {
	w, ok := s.wallets[workspaceID]
	if !ok {
		w = &Wallet{WorkspaceID: workspaceID, UpdatedAt: time.Now().UTC()}
		s.wallets[workspaceID] = w
	}
	return w
}
