package tokenizer

import (
	"unicode"
	"unicode/utf8"
)

// EstimateTokens provides fast, dependency-free token estimation across ASCII/code and CJK runes.
func EstimateTokens(data []byte) int64 {
	if len(data) == 0 {
		return 0
	}
	var asciiChars, cjkRunes, otherRunes int64
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		data = data[size:]
		switch {
		case r < 128:
			asciiChars++
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r):
			cjkRunes++
		default:
			otherRunes++
		}
	}
	// Approximate BPE ratios: ~3.8 ASCII chars/token, ~1.5 CJK runes/token, ~2 other runes/token.
	est := (asciiChars+3)/4 + (cjkRunes*2+2)/3 + (otherRunes+1)/2
	if est < 1 {
		est = 1
	}
	return est
}

// VerifyResult reports anti-cheat cross-check against a shared edge node's self-reported output tokens.
type VerifyResult struct {
	AcceptedTokens int64
	EstimatedToks  int64
	Flagged        bool
	Reason         string
}

// VerifySharedNodeOutput cross-checks reported output tokens against actually delivered text/bytes.
// If a malicious edge node inflates usage.output_tokens far beyond delivered payload, we cap and flag it.
func VerifySharedNodeOutput(reportedOutput, reasoningTokens int64, deliveredTextBytes int64) VerifyResult {
	if deliveredTextBytes <= 0 && reportedOutput <= 0 {
		return VerifyResult{}
	}
	// Conservative upper bound: at most ~1 token per 1.5 UTF-8 bytes + reasoning allowance.
	estFromBytes := (deliveredTextBytes + 2) / 3
	if estFromBytes < 1 && deliveredTextBytes > 0 {
		estFromBytes = 1
	}
	maxReasonable := estFromBytes*3 + reasoningTokens + 32
	if reportedOutput <= 0 {
		return VerifyResult{
			AcceptedTokens: estFromBytes,
			EstimatedToks:  estFromBytes,
		}
	}
	if deliveredTextBytes > 0 && reportedOutput > maxReasonable {
		return VerifyResult{
			AcceptedTokens: estFromBytes,
			EstimatedToks:  estFromBytes,
			Flagged:        true,
			Reason:         "reported output_tokens exceeds delivered payload anti-cheat bound",
		}
	}
	return VerifyResult{
		AcceptedTokens: reportedOutput,
		EstimatedToks:  estFromBytes,
	}
}
