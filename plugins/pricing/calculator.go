package pricing

import (
	"context"
	"fmt"
	"math"
	"time"

	"mtsec/kernel/host"
	"mtsec/kernel/seams"
)

const ServicePricingCalculator host.ServiceID = "seams.pricing_calculator"

// PeakSchedule configures peak/valley billing windows and holiday overrides.
type PeakSchedule struct {
	Location *time.Location
	Holidays map[string]bool // "YYYY-MM-DD" => always valley
	Workdays map[string]bool // "YYYY-MM-DD" => adjusted workday
}

func DefaultPeakSchedule() PeakSchedule {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return PeakSchedule{
		Location: loc,
		Holidays: map[string]bool{},
		Workdays: map[string]bool{},
	}
}

// PrecisionPricingPlugin computes integer micro-credit charges (1 credit = 1,000,000 micro)
// supporting 5m/1h cache creation, cache read, >200K long-context tiers, peak/valley schedules,
// tri-party sharer commission splits, and negative-margin protection.
type PrecisionPricingPlugin struct {
	Schedule PeakSchedule
}

func NewPrecisionPricingPlugin(sched PeakSchedule) *PrecisionPricingPlugin {
	if sched.Location == nil {
		sched = DefaultPeakSchedule()
	}
	return &PrecisionPricingPlugin{Schedule: sched}
}

func (p *PrecisionPricingPlugin) ID() string              { return "pricing-precision-micro" }
func (p *PrecisionPricingPlugin) Kind() host.PluginKind   { return host.KindPricing }
func (p *PrecisionPricingPlugin) Requires() []host.ServiceID { return nil }
func (p *PrecisionPricingPlugin) Provide(reg *host.Registry) error {
	return reg.ProvideService(ServicePricingCalculator, seams.PricingCalculator(p))
}
func (p *PrecisionPricingPlugin) Start(context.Context) error { return nil }
func (p *PrecisionPricingPlugin) Stop(context.Context) error  { return nil }

func (p *PrecisionPricingPlugin) IsPeak(at time.Time) bool {
	local := at.In(p.Schedule.Location)
	dayKey := local.Format("2006-01-02")
	if p.Schedule.Holidays[dayKey] {
		return false
	}
	wd := local.Weekday()
	isWorkday := (wd >= time.Monday && wd <= time.Friday) || p.Schedule.Workdays[dayKey]
	if !isWorkday {
		return false
	}
	hour := local.Hour()
	return (hour >= 9 && hour < 12) || (hour >= 14 && hour < 18)
}

func (p *PrecisionPricingPlugin) Calculate(rule seams.PricingRule, u seams.Usage, at time.Time, isSharedNode bool) seams.PriceBreakdown {
	periodMult := rule.ValleyMultiplier
	periodLabel := "valley"
	if p.IsPeak(at) {
		periodMult = rule.PeakMultiplier
		periodLabel = "peak"
	}
	if periodMult <= 0 {
		periodMult = 1.0
	}

	totalContext := u.InputTokens + u.CacheReadTokens + u.CacheCreation5mTokens + u.CacheCreation1hTokens
	ctxMult := 1.0
	longCtxApplied := false
	if rule.LongContextThreshold > 0 && totalContext > rule.LongContextThreshold && rule.LongContextMultiplier > 1.0 {
		ctxMult = rule.LongContextMultiplier
		longCtxApplied = true
	}

	uncachedIn := max(int64(0), u.InputTokens-u.CacheReadTokens)
	scale := periodMult * ctxMult

	inMicro := ceilPerMillion(uncachedIn, rule.InputMicroPerM, scale)
	c5m := rule.CacheWrite5mMicroPerM
	if c5m == 0 {
		c5m = int64(math.Round(float64(rule.InputMicroPerM) * 1.25))
	}
	c1h := rule.CacheWrite1hMicroPerM
	if c1h == 0 {
		c1h = int64(math.Round(float64(rule.InputMicroPerM) * 2.0))
	}
	cwMicro := ceilPerMillion(u.CacheCreation5mTokens, c5m, scale) + ceilPerMillion(u.CacheCreation1hTokens, c1h, scale)
	crMicro := ceilPerMillion(u.CacheReadTokens, rule.CacheReadMicroPerM, scale)

	outRate := rule.OutputMicroPerM
	reasonRate := rule.ReasoningMicroPerM
	if reasonRate == 0 {
		reasonRate = outRate
	}
	outMicro := ceilPerMillion(u.OutputTokens, outRate, scale) + ceilPerMillion(u.ReasoningTokens, reasonRate, scale)
	toolMicro := u.ToolCalls * rule.ToolCallMicro
	mediaMicro := u.ImageCount*rule.ImageMicroEach + u.VideoSeconds*rule.VideoMicroPerSec

	total := inMicro + cwMicro + crMicro + outMicro + toolMicro + mediaMicro
	upCost := ceilPerMillion(uncachedIn, rule.UpstreamCostInputMicro, ctxMult) +
		ceilPerMillion(u.OutputTokens+u.ReasoningTokens, rule.UpstreamCostOutMicro, ctxMult)

	var sharerEarn, platformFee int64
	if isSharedNode && total > 0 {
		bps := rule.SharerCommissionBPS
		if bps <= 0 || bps > 9500 {
			bps = 8000 // default 80% to sharer, 20% platform fee
		}
		sharerEarn = (total * bps) / 10000
		platformFee = total - sharerEarn
		upCost = sharerEarn
	} else {
		platformFee = total - upCost
	}

	return seams.PriceBreakdown{
		TotalMicro:         total,
		InputMicro:         inMicro,
		CacheWriteMicro:    cwMicro,
		CacheReadMicro:     crMicro,
		OutputMicro:        outMicro,
		ToolMicro:          toolMicro,
		MediaMicro:         mediaMicro,
		UpstreamCostMicro:  upCost,
		SharerEarningMicro: sharerEarn,
		PlatformFeeMicro:   platformFee,
		PeriodLabel:        periodLabel,
		LongContextApplied: longCtxApplied,
	}
}

// ValidateMargin blocks negative-margin pricing configurations when valley + max discount + max dealer rebate stack.
func (p *PrecisionPricingPlugin) ValidateMargin(rule seams.PricingRule, maxDiscountRate, maxDealerRebateRate float64) error {
	valley := rule.ValleyMultiplier
	if valley <= 0 {
		valley = 1.0
	}
	netFactor := valley * (1.0 - maxDiscountRate) * (1.0 - maxDealerRebateRate)
	if rule.UpstreamCostInputMicro > 0 {
		netInput := float64(rule.InputMicroPerM) * netFactor
		if netInput < float64(rule.UpstreamCostInputMicro) {
			return fmt.Errorf("margin inversion on %s input: worst-case net %.2f micro/M < upstream cost %d micro/M",
				rule.ModelID, netInput, rule.UpstreamCostInputMicro)
		}
	}
	if rule.UpstreamCostOutMicro > 0 {
		netOut := float64(rule.OutputMicroPerM) * netFactor
		if netOut < float64(rule.UpstreamCostOutMicro) {
			return fmt.Errorf("margin inversion on %s output: worst-case net %.2f micro/M < upstream cost %d micro/M",
				rule.ModelID, netOut, rule.UpstreamCostOutMicro)
		}
	}
	return nil
}

func ceilPerMillion(tokens, ratePerM int64, multiplier float64) int64 {
	if tokens <= 0 || ratePerM <= 0 {
		return 0
	}
	val := (float64(tokens) * float64(ratePerM) * multiplier) / 1_000_000.0
	return int64(math.Ceil(val))
}
