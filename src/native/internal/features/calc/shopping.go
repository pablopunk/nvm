package calc

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The pieces of a bill question: an amount with an optional currency symbol, a percentage, and the surcharge words.
const (
	billAmount    = `([$€£¥₹]?\s*(?:\d+(?:,\d{3})*(?:\.\d+)?|\.\d+))`
	billPercent   = `(\d+(?:\.\d+)?)\s*%`
	billSurcharge = `(tip|tax|vat|fee|gratuity|service)`
	billPeople    = `(?:\s+(?:ways|people|persons|pax|friends|guests))?`
)

// The bill question shapes, matched after a trailing "split 3" has been taken off. Each leaves the percentage and the
// amount (and for the surcharge shapes the surcharge word) in its groups.
var (
	surchargeOnPattern   = regexp.MustCompile(`(?i)^` + billPercent + `\s+` + billSurcharge + `\s+(?:on|of|for)\s+` + billAmount + `$`)
	surchargeAddPattern  = regexp.MustCompile(`(?i)^` + billAmount + `\s*(?:\+|plus|with)\s*` + billPercent + `\s+` + billSurcharge + `$`)
	discountOffPattern   = regexp.MustCompile(`(?i)^` + billPercent + `\s+(?:off|discount)\s+(?:(?:on|of|for|from)\s+)?` + billAmount + `$`)
	discountMinusPattern = regexp.MustCompile(`(?i)^` + billAmount + `\s*(?:-|minus|less|with)\s*` + billPercent + `\s+(?:off|discount)$`)
	plainAmountPattern   = regexp.MustCompile(`^` + billAmount + `$`)
	splitSuffixPattern   = regexp.MustCompile(`(?i)^(.+?)\s+(?:split(?:\s+(?:between|by|in|among))?|between)\s+(\d+)` + billPeople + `$`)
	splitDivideSuffix    = regexp.MustCompile(`(?i)^(.+?)\s*/\s*(\d+)\s+(?:ways|people|persons|pax|friends|guests)$`)
	splitLeadingPattern  = regexp.MustCompile(`(?i)^split\s+(.+?)\s+(?:(?:between|by|in|among)\s+)?(\d+)` + billPeople + `$`)
)

// maxBillSplit caps how many people a bill is split between.
const maxBillSplit = 1000

// billSurchargeLabelFor names a surcharge word in the breakdown.
var billSurchargeLabelFor = map[string]string{"tip": "Tip", "gratuity": "Tip", "tax": "Tax", "vat": "VAT", "fee": "Fee", "service": "Service"}

// bill is a parsed bill question: the amount, an adjustment of it, and how many people share the total.
type bill struct {
	amount            float64
	symbol            string
	percent           float64
	label             string
	discount          bool
	hasAdjust         bool
	asksForAdjustment bool
	people            int
	expression        string
}

// looksLikeBillQuestion reports whether an expression is a tip, tax, discount or split question.
func looksLikeBillQuestion(expression string) bool {
	_, ok := parseBill(expression)
	return ok
}

// parseBill reads a bill question. A bare amount is a bill question only when it is split between people.
func parseBill(expression string) (bill, bool) {
	trimmed := strings.TrimSpace(expression)
	parsed := bill{expression: trimmed, people: 1}
	core := trimmed
	for _, pattern := range []*regexp.Regexp{splitLeadingPattern, splitSuffixPattern, splitDivideSuffix} {
		if groups := pattern.FindStringSubmatch(trimmed); groups != nil {
			core, parsed.people = groups[1], atoiOrZero(groups[2])
			break
		}
	}
	if parsed.people < 1 || parsed.people > maxBillSplit {
		return bill{}, false
	}
	if !parsed.readAdjustment(strings.TrimSpace(core)) {
		if core == trimmed || !parsed.readAmount(core) {
			return bill{}, false
		}
	}
	return parsed, true
}

// readAdjustment reads a tip, tax or discount question into b.
func (b *bill) readAdjustment(core string) bool {
	switch {
	case surchargeOnPattern.MatchString(core):
		g := surchargeOnPattern.FindStringSubmatch(core)
		b.asksForAdjustment = strings.EqualFold(g[2], "tip") || strings.EqualFold(g[2], "gratuity")
		return b.setAdjustment(g[3], g[1], g[2], false)
	case surchargeAddPattern.MatchString(core):
		g := surchargeAddPattern.FindStringSubmatch(core)
		return b.setAdjustment(g[1], g[2], g[3], false)
	case discountOffPattern.MatchString(core):
		g := discountOffPattern.FindStringSubmatch(core)
		return b.setAdjustment(g[2], g[1], "discount", true)
	case discountMinusPattern.MatchString(core):
		g := discountMinusPattern.FindStringSubmatch(core)
		return b.setAdjustment(g[1], g[2], "discount", true)
	}
	return false
}

// setAdjustment stores the amount and the percentage of an adjustment.
func (b *bill) setAdjustment(amount, percent, word string, discount bool) bool {
	if !b.readAmount(amount) {
		return false
	}
	value, err := strconv.ParseFloat(percent, 64)
	if err != nil || value > 1000 {
		return false
	}
	b.percent, b.discount, b.hasAdjust = value, discount, true
	b.label = billSurchargeLabelFor[strings.ToLower(word)]
	if discount {
		b.label = "Discount"
	}
	return true
}

// readAmount reads an amount with its currency symbol into b.
func (b *bill) readAmount(text string) bool {
	groups := plainAmountPattern.FindStringSubmatch(strings.TrimSpace(text))
	if groups == nil {
		return false
	}
	digits := strings.TrimSpace(groups[1])
	for _, symbol := range []string{"$", "€", "£", "¥", "₹"} {
		if strings.HasPrefix(digits, symbol) {
			b.symbol = symbol
			digits = strings.TrimSpace(strings.TrimPrefix(digits, symbol))
		}
	}
	value, ok := parseNumberLiteral(digits)
	b.amount = value
	return ok
}

// atoiOrZero reads digits as an int, and yields zero past the int range.
func atoiOrZero(digits string) int {
	value, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return value
}

// money writes an amount with two decimals, behind the bill's currency symbol when it had one.
func (b bill) money(value float64) string {
	text := formatDecimal(math.Abs(value), 2, 2, true)
	if value < 0 {
		text = "-" + text
	}
	if b.symbol == "" {
		return text
	}
	if value < 0 {
		return "-" + b.symbol + text[1:]
	}
	return b.symbol + text
}

// calculateBill answers a tip, tax, discount or split question.
func calculateBill(expression, query string) (Result, bool) {
	b, ok := parseBill(expression)
	if !ok {
		return Result{}, false
	}
	adjustment := b.amount * b.percent / 100
	total := b.amount
	switch {
	case b.discount:
		total -= adjustment
	case b.hasAdjust:
		total += adjustment
	}
	headline := total
	if b.hasAdjust && !b.discount && b.asksForAdjustment && b.people == 1 {
		headline = adjustment
	}
	perPerson := total / float64(b.people)
	if b.people > 1 {
		headline = perPerson
	}
	if math.IsNaN(headline) || math.IsInf(headline, 0) {
		return Result{}, false
	}
	kind := KindPercent
	if !b.hasAdjust {
		kind = KindMath
	}
	value := math.Round(headline*100) / 100
	r := newResult(kind, strings.TrimSpace(query), b.expression, value, formatRawNumber(value, 2), b.money(value), b.subtitle(adjustment, total, perPerson))
	r.Extra = b.breakdown(adjustment, total, perPerson)
	return describe(r), true
}

// subtitle summarizes the answer on one line, ahead of the copy hint.
func (b bill) subtitle(adjustment, total, perPerson float64) string {
	parts := []string{}
	if b.hasAdjust {
		parts = append(parts, b.label+" "+b.money(adjustment))
	}
	if b.people > 1 {
		parts = append(parts, "Total "+b.money(total), strconv.Itoa(b.people)+" people")
	} else if b.hasAdjust && b.asksForAdjustment {
		parts = append(parts, "Total "+b.money(total))
	}
	parts = append(parts, "Copy result to clipboard")
	return strings.Join(parts, " · ")
}

// breakdown lists the figures behind the headline: the base, the adjustment, the total and each person's share.
func (b bill) breakdown(adjustment, total, perPerson float64) []DetailLine {
	lines := []DetailLine{}
	if b.hasAdjust {
		lines = append(lines,
			DetailLine{Label: "Amount", Value: b.money(b.amount)},
			DetailLine{Label: b.label + " (" + formatDisplayNumber(b.percent, 4) + "%)", Value: b.money(adjustment)})
	}
	lines = append(lines, DetailLine{Label: "Total", Value: b.money(total)})
	if b.people > 1 {
		lines = append(lines,
			DetailLine{Label: "People", Value: strconv.Itoa(b.people)},
			DetailLine{Label: "Per person", Value: b.money(perPerson)})
	}
	return lines
}
