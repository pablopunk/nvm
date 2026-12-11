package calc

import (
	"context"
	"math"
	"strings"
	"time"
)

// Calculator answers calculator queries: arithmetic, percentages, unit conversions, calendar and clock questions,
// and currency conversions from cached rates. It reads the time only through its Clock, and it never blocks on the
// network. It is safe for concurrent use.
type Calculator struct {
	clock Clock
	zone  *time.Location
	rates *RateService
	zones *zoneCache
}

// Clock is the one thing the calculator reads from its host: the current time.
type Clock interface {
	Now() time.Time
}

// New returns a calculator. Calendar answers are computed in zone, or the machine's local zone when zone is nil.
// rates may be nil, which turns currency answers off.
func New(clock Clock, zone *time.Location, rates *RateService) *Calculator {
	if zone == nil {
		zone = time.Local
	}
	return &Calculator{clock: clock, zone: zone, rates: rates, zones: &zoneCache{}}
}

// WithClock returns a calculator that reads the time from clock and shares the zone lookups and the rates of c. A
// host that answers each query with its own clock uses it, so the zone database is still read once.
func (c *Calculator) WithClock(clock Clock) *Calculator {
	bound := *c
	bound.clock = clock
	return &bound
}

// Evaluate answers a query that is arithmetic, a percentage, a unit conversion, or a calendar or clock question. It
// never reads rates, so it is the offline core: a query it does not answer returns false.
func (c *Calculator) Evaluate(input string) (Result, bool) {
	query := strings.Trim(canonicalSpace(input), " ")
	normalized, ok := normalizeCalculationQuery(query)
	if !ok || !isLikelyCalculation(normalized.expression, normalized.explicit) {
		return Result{}, false
	}
	expression := normalized.expression
	if hasASCIILetter(expression) {
		if r, ok := c.calculateWords(expression, query); ok {
			return r, true
		}
	}
	return calculateMath(query, expression)
}

// calculateWords tries the answers that need letters: calendar questions, clock questions, conversions and
// percentage changes with units.
func (c *Calculator) calculateWords(expression, query string) (Result, bool) {
	if r, ok := calculateBaseConversion(expression, query); ok {
		return r, true
	}
	if r, ok := calculateBill(expression, query); ok {
		return r, true
	}
	if r, ok := calculateConstant(expression, query); ok {
		return r, true
	}
	if r, ok := c.calculateNowOrUnix(expression, query); ok {
		return r, true
	}
	now := c.clock.Now()
	if r, ok := calculateDate(expression, query, dateCalendar{now: now, zone: c.zone}); ok {
		return r, true
	}
	if r, ok := calculateTimezone(c.zones, expression, query, now); ok {
		return r, true
	}
	if r, ok := calculateCompound(expression, query); ok {
		return r, true
	}
	if r, ok := calculateConversion(expression, query); ok {
		return r, true
	}
	return calculateUnitPercent(expression, query)
}

// tinyMagnitude is the size below which a result is written with an exponent, since decimals would round it to zero.
const tinyMagnitude = 1e-9

// calculateMath evaluates arithmetic. The title keeps the expression as the user typed it; the result's expression
// is the rewritten form the evaluator read.
func calculateMath(query, expression string) (Result, bool) {
	natural := normalizeNaturalMath(expression)
	value, integer, ok := evaluateExpression(natural)
	if !ok {
		return Result{}, false
	}
	if integer {
		if r, ok := integerMathResult(query, expression, natural, value); ok {
			return r, true
		}
		value = normalizeFloatingPoint(value)
	}
	kind := KindMath
	if strings.Contains(natural, "%") {
		kind = KindPercent
	}
	raw, display := formatRawNumber(value, normalizedPrecision), formatDisplayNumber(value, normalizedPrecision)
	if math.Abs(value) < tinyMagnitude && value != 0 {
		raw = scientificText(value)
		display = raw
	}
	r := newResult(kind, strings.TrimSpace(query), expression, value, raw, display, "Copy result to clipboard")
	r.Expression = natural
	return describe(r), true
}

// Query answers a query in full: everything Evaluate answers, then currency conversions priced from the cached
// rates. A currency pair with no quote yet is queued for the next Refresh, and the query returns no answer until a
// quote arrives. Query never waits on the network.
func (c *Calculator) Query(input string) (Result, bool) {
	if r, ok := c.Evaluate(input); ok {
		return r, true
	}
	if c.rates == nil {
		return Result{}, false
	}
	query := strings.Trim(canonicalSpace(input), " ")
	parsed, ok := parseRateExpression(query)
	if !ok {
		return Result{}, false
	}
	c.rates.queue(parsed.SourceCurrency, parsed.TargetCurrency)
	quote, ok := c.rates.Quote(parsed.SourceCurrency, parsed.TargetCurrency)
	if !ok {
		return Result{}, false
	}
	return calculateRateResult(query, parsed, quote, c.clock.Now())
}

// RatesPending reports whether a currency query queued pairs that the next Refresh will fetch.
func (c *Calculator) RatesPending() bool {
	return c.rates != nil && c.rates.Pending()
}

// Refresh fetches the rate pairs that Query queued since the last call, through fetch, and stores them in the cache.
// Quotes are dated by clock.
// It is the background hook: call it from a goroutine after a currency query, and it returns the first error it met
// while keeping every quote it did get. It is a no-op when the calculator has no rate service.
func (c *Calculator) Refresh(ctx context.Context, clock Clock, fetch RateFetcher) error {
	if c.rates == nil {
		return nil
	}
	return c.rates.Refresh(ctx, clock, fetch)
}
