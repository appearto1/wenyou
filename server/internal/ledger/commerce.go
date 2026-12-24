package ledger

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// WalletTransaction is an immutable audit record for every balance mutation.
type WalletTransaction struct {
	ID                string    `json:"id"`
	AccountID         string    `json:"account_id"`
	WorkspaceID       string    `json:"workspace_id"`
	UserEmail         string    `json:"user_email"`
	Kind              string    `json:"kind"`   // "admin_credit" | "admin_debit" | "redeem_code" | "sharer_swap" | "usage_spend"
	Bucket            string    `json:"bucket"` // "permanent" | "promo" | "earnings"
	DeltaMicro        int64     `json:"delta_micro"`
	BalanceAfterMicro int64     `json:"balance_after_micro"`
	Reason            string    `json:"reason"`
	Operator          string    `json:"operator"`
	CreatedAt         time.Time `json:"created_at"`
}

// RedeemCard represents a commercial recharge or membership upgrade card.
type RedeemCard struct {
	Code            string     `json:"code"`
	BatchID         string     `json:"batch_id"`
	BatchName       string     `json:"batch_name"`
	CardType        string     `json:"card_type"` // "credits" | "promo" | "tier_upgrade"
	PermanentMicro  int64      `json:"permanent_micro"`
	PromoMicro      int64      `json:"promo_micro"`
	GrantTier       string     `json:"grant_tier,omitempty"` // "" | "vip" | "svip"
	Status          string     `json:"status"`               // "active" | "redeemed" | "voided"
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	RedeemedByEmail string     `json:"redeemed_by_email,omitempty"`
	RedeemedAt      *time.Time `json:"redeemed_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type CreateBatchInput struct {
	BatchName      string `json:"batch_name"`
	Prefix         string `json:"prefix"`
	CustomCode     string `json:"custom_code"`
	Count          int    `json:"count"` // 1..100
	CardType       string `json:"card_type"`
	PermanentMicro int64  `json:"permanent_micro"`
	PromoMicro     int64  `json:"promo_micro"`
	GrantTier      string `json:"grant_tier"` // "" | "vip" | "svip"
	ExpiresInDays  int    `json:"expires_in_days"`
}

func (s *Service) appendTxnLocked(tx WalletTransaction) {
	if tx.ID == "" {
		tx.ID = "tx_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	}
	if tx.CreatedAt.IsZero() {
		tx.CreatedAt = time.Now().UTC()
	}
	s.transactions = append([]WalletTransaction{tx}, s.transactions...)
	if len(s.transactions) > 5000 {
		s.transactions = s.transactions[:5000]
	}
}

// AdjustWalletWithAudit performs an audited credit or debit on permanent/promo balances.
func (s *Service) AdjustWalletWithAudit(accountID, workspaceID, userEmail string, permDelta, promoDelta int64, reason, operator string) (Wallet, []WalletTransaction, error) {
	if workspaceID == "" {
		return Wallet{}, nil, errors.New("workspace_id required")
	}
	if permDelta == 0 && promoDelta == 0 {
		return Wallet{}, nil, errors.New("adjustment delta cannot be zero")
	}
	if strings.TrimSpace(reason) == "" {
		reason = "后台手工调账"
	}
	if strings.TrimSpace(operator) == "" {
		operator = "admin"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.getOrCreateLocked(workspaceID)
	if w.PermanentMicro+permDelta < 0 {
		return Wallet{}, nil, errors.New("永久积分余额不足，无法扣减至负数")
	}
	if w.PromoMicro+promoDelta < 0 {
		return Wallet{}, nil, errors.New("活动积分余额不足，无法扣减至负数")
	}

	var created []WalletTransaction
	now := time.Now().UTC()
	if permDelta != 0 {
		w.PermanentMicro += permDelta
		kind := "admin_credit"
		if permDelta < 0 {
			kind = "admin_debit"
		}
		tx := WalletTransaction{
			AccountID:         accountID,
			WorkspaceID:       workspaceID,
			UserEmail:         userEmail,
			Kind:              kind,
			Bucket:            "permanent",
			DeltaMicro:        permDelta,
			BalanceAfterMicro: w.PermanentMicro,
			Reason:            reason,
			Operator:          operator,
			CreatedAt:         now,
		}
		s.appendTxnLocked(tx)
		created = append(created, tx)
	}
	if promoDelta != 0 {
		w.PromoMicro += promoDelta
		kind := "admin_credit"
		if promoDelta < 0 {
			kind = "admin_debit"
		}
		tx := WalletTransaction{
			AccountID:         accountID,
			WorkspaceID:       workspaceID,
			UserEmail:         userEmail,
			Kind:              kind,
			Bucket:            "promo",
			DeltaMicro:        promoDelta,
			BalanceAfterMicro: w.PromoMicro,
			Reason:            reason,
			Operator:          operator,
			CreatedAt:         now,
		}
		s.appendTxnLocked(tx)
		created = append(created, tx)
	}
	w.UpdatedAt = now
	return *w, created, nil
}

func (s *Service) ListTransactions(workspaceID string, limit int) []WalletTransaction {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]WalletTransaction, 0, min(limit, len(s.transactions)))
	for _, t := range s.transactions {
		if workspaceID != "" && t.WorkspaceID != workspaceID {
			continue
		}
		out = append(out, t)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Service) CreateRedeemBatch(in CreateBatchInput) ([]RedeemCard, error) {
	count := in.Count
	if count <= 0 {
		count = 1
	}
	if count > 100 {
		return nil, errors.New("单批次最多生成 100 张卡密")
	}
	cardType := strings.TrimSpace(in.CardType)
	if cardType == "" {
		cardType = "credits"
	}
	if cardType == "tier_upgrade" && in.GrantTier != "vip" && in.GrantTier != "svip" {
		return nil, errors.New("会员升级卡必须指定 VIP 或 SVIP 等级")
	}
	if cardType != "tier_upgrade" && in.PermanentMicro <= 0 && in.PromoMicro <= 0 {
		return nil, errors.New("积分充值卡面值必须大于 0")
	}
	batchName := strings.TrimSpace(in.BatchName)
	if batchName == "" {
		batchName = "默认卡密批次"
	}
	prefix := strings.ToUpper(strings.TrimSpace(in.Prefix))
	if prefix == "" {
		prefix = "OWLAY"
	}
	prefix = strings.TrimRight(prefix, "-")

	now := time.Now().UTC()
	var exp *time.Time
	if in.ExpiresInDays > 0 {
		t := now.Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour)
		exp = &t
	}
	batchID := "bat_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]

	s.mu.Lock()
	defer s.mu.Unlock()
	created := make([]RedeemCard, 0, count)
	for i := 0; i < count; i++ {
		var code string
		if count == 1 && strings.TrimSpace(in.CustomCode) != "" {
			code = strings.ToUpper(strings.TrimSpace(in.CustomCode))
		} else {
			code = fmt.Sprintf("%s-%s-%s", prefix, randomHexUpper(2), randomHexUpper(3))
		}
		if _, dup := s.redeemCards[code]; dup {
			code = fmt.Sprintf("%s-%s", code, randomHexUpper(2))
		}
		card := &RedeemCard{
			Code:           code,
			BatchID:        batchID,
			BatchName:      batchName,
			CardType:       cardType,
			PermanentMicro: in.PermanentMicro,
			PromoMicro:     in.PromoMicro,
			GrantTier:      in.GrantTier,
			Status:         "active",
			ExpiresAt:      exp,
			CreatedAt:      now,
		}
		s.redeemCards[code] = card
		if in.PermanentMicro > 0 {
			s.redeemCodes[code] = in.PermanentMicro
		}
		created = append(created, *card)
	}
	return created, nil
}

func (s *Service) ListRedeemCards(statusFilter string) []RedeemCard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]RedeemCard, 0, len(s.redeemCards))
	for _, c := range s.redeemCards {
		if statusFilter != "" && statusFilter != "all" && c.Status != statusFilter {
			continue
		}
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b RedeemCard) int {
		if a.CreatedAt.After(b.CreatedAt) {
			return -1
		}
		if a.CreatedAt.Before(b.CreatedAt) {
			return 1
		}
		return strings.Compare(a.Code, b.Code)
	})
	return out
}

func (s *Service) VoidRedeemCard(code string) (RedeemCard, error) {
	key := strings.ToUpper(strings.TrimSpace(code))
	s.mu.Lock()
	defer s.mu.Unlock()
	card, ok := s.redeemCards[key]
	if !ok {
		return RedeemCard{}, errors.New("卡密不存在")
	}
	if card.Status == "redeemed" {
		return RedeemCard{}, errors.New("已核销的卡密无法作废")
	}
	card.Status = "voided"
	delete(s.redeemCodes, key)
	return *card, nil
}

func (s *Service) RedeemCardForAccount(accountID, workspaceID, userEmail, code string) (Wallet, RedeemCard, error) {
	key := strings.ToUpper(strings.TrimSpace(code))
	now := time.Now().UTC()

	s.mu.Lock()
	card, ok := s.redeemCards[key]
	if !ok {
		s.mu.Unlock()
		return Wallet{}, RedeemCard{}, errors.New("卡密无效或不存在")
	}
	if card.Status != "active" {
		s.mu.Unlock()
		return Wallet{}, RedeemCard{}, errors.New("卡密已被核销或作废")
	}
	if card.ExpiresAt != nil && now.After(*card.ExpiresAt) {
		card.Status = "voided"
		s.mu.Unlock()
		return Wallet{}, RedeemCard{}, errors.New("卡密已过期")
	}

	card.Status = "redeemed"
	card.RedeemedByEmail = userEmail
	card.RedeemedAt = &now
	delete(s.redeemCodes, key)

	w := s.getOrCreateLocked(workspaceID)
	if card.PermanentMicro > 0 {
		w.PermanentMicro += card.PermanentMicro
		s.appendTxnLocked(WalletTransaction{
			AccountID:         accountID,
			WorkspaceID:       workspaceID,
			UserEmail:         userEmail,
			Kind:              "redeem_code",
			Bucket:            "permanent",
			DeltaMicro:        card.PermanentMicro,
			BalanceAfterMicro: w.PermanentMicro,
			Reason:            fmt.Sprintf("核销卡密 %s（%s）", card.Code, card.BatchName),
			Operator:          userEmail,
			CreatedAt:         now,
		})
	}
	if card.PromoMicro > 0 {
		w.PromoMicro += card.PromoMicro
		s.appendTxnLocked(WalletTransaction{
			AccountID:         accountID,
			WorkspaceID:       workspaceID,
			UserEmail:         userEmail,
			Kind:              "redeem_code",
			Bucket:            "promo",
			DeltaMicro:        card.PromoMicro,
			BalanceAfterMicro: w.PromoMicro,
			Reason:            fmt.Sprintf("核销活动卡 %s（%s）", card.Code, card.BatchName),
			Operator:          userEmail,
			CreatedAt:         now,
		})
	}
	w.UpdatedAt = now
	wcp := *w
	ccp := *card
	grantTier := card.GrantTier
	s.mu.Unlock()

	if grantTier != "" && accountID != "" && s.identity != nil {
		_, _ = s.identity.UpgradeAccountTier(accountID, grantTier)
	}
	return wcp, ccp, nil
}

func randomHexUpper(bytesLen int) string {
	b := make([]byte, bytesLen)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}
