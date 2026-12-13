package calc

import (
	"math"
	"strings"
	"time"
)

// rateStaleAfter is how old a cached quote may be before it counts as stale. Stale quotes still answer; the result
// is marked so the view can say so, and a refresh is queued.
const rateStaleAfter = 24 * time.Hour

// calculateRateResult prices a parsed currency question with a quote. The quote's age decides whether the result is
// stale and what its subtitle says.
func calculateRateResult(query string, parsed RateExpression, quote Quote, now time.Time) (Result, bool) {
	value := normalizeFloatingPoint(parsed.Amount * quote.Rate)
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return Result{}, false
	}
	digits := 4
	if isCrypto(parsed.TargetCurrency) {
		digits = 8
	}
	rawAmount := formatRawNumber(value, digits)
	perUnit := ""
	if parsed.RateUnit != "" {
		perUnit = "/" + parsed.RateUnit
	}
	raw := rawAmount + " " + parsed.TargetCurrency + perUnit
	display := formatCurrencyAmount(value, parsed.TargetCurrency) + perUnit
	subtitle := "Copy converted result to clipboard · " + quote.Provider
	var age time.Duration
	if !quote.FetchedAt.IsZero() {
		age = now.Sub(quote.FetchedAt)
		label := ageLabel(age)
		if involvesCrypto(parsed.SourceCurrency, parsed.TargetCurrency) {
			label = cryptoAgeLabel(age)
		}
		if label != "" {
			subtitle += " · " + label
		}
	}
	r := newResult(KindRate, strings.TrimSpace(query), parsed.Expression, value, raw, display, subtitle)
	r.Unit = parsed.SourceCurrency
	r.TargetUnit = parsed.TargetCurrency
	r.RateUnit = parsed.RateUnit
	r.Source = quote.Provider
	r.SwapQuery = rawAmount + " " + parsed.TargetCurrency + perUnit + " to " + parsed.SourceCurrency
	r.CacheAge = age
	window := staleWindowFor(parsed.SourceCurrency, parsed.TargetCurrency)
	r.Stale = quoteIsStaleWithin(quote, now, window)
	r.StaleWindow = window
	return describe(r), true
}

// quoteIsStale reports whether a quote is older than the refresh window, or undated.
func quoteIsStale(quote Quote, now time.Time) bool {
	return quoteIsStaleWithin(quote, now, rateStaleAfter)
}

// quoteIsStaleWithin reports whether a quote is older than window, or undated.
func quoteIsStaleWithin(quote Quote, now time.Time, window time.Duration) bool {
	return quote.FetchedAt.IsZero() || now.Sub(quote.FetchedAt) >= window
}

// formatCurrencyAmount renders an amount in a currency the way money is written: the symbol, grouped thousands
// and exactly the currency's minor units (two decimals, none for yen). The raw text keeps four decimals.
func formatCurrencyAmount(value float64, code string) string {
	if isCrypto(code) {
		return formatCryptoAmount(value, code)
	}
	digits := currencyFractionDigits(code)
	body := formatDecimal(math.Abs(value), digits, digits, true)
	text := currencyText(code, body)
	if value < 0 {
		return "-" + text
	}
	return text
}
