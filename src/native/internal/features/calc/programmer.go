package calc

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// baseConversionPattern matches "255 in hex", "0xff to dec" and "convert 0b1010 as octal".
var baseConversionPattern = regexp.MustCompile(`(?i)^(?:convert\s+)?(.+?)\s+(?:in|to|as|into)\s+(hex(?:adecimal)?|bin(?:ary)?|oct(?:al)?|dec(?:imal)?)$`)

// numberBase is a base the calculator writes integers in.
type numberBase struct {
	radix  int
	prefix string
	label  string
	swap   string
}

// basesByWord maps the first three letters of a base word to the base.
var basesByWord = map[string]numberBase{
	"hex": {radix: 16, prefix: "0x", label: "Hexadecimal", swap: "hex"},
	"bin": {radix: 2, prefix: "0b", label: "Binary", swap: "bin"},
	"oct": {radix: 8, prefix: "0o", label: "Octal", swap: "oct"},
	"dec": {radix: 10, prefix: "", label: "Decimal", swap: "dec"},
}

// maxExactInteger is the largest integer a float64 holds exactly. Integer math refuses anything larger rather than
// show digits it has rounded away.
const maxExactInteger = 1<<53 - 1

// isExactInteger reports whether value is a whole number a float64 holds without rounding.
func isExactInteger(value float64) bool {
	return value == math.Trunc(value) && math.Abs(value) <= maxExactInteger
}

// integerTexts renders an exact integer: plain digits for copying and grouped digits for display.
func integerTexts(value float64) (raw, display string) {
	raw = strconv.FormatInt(int64(value), 10)
	digits := strings.TrimPrefix(raw, "-")
	display = groupThousands(digits)
	if value < 0 {
		display = "-" + display
	}
	return raw, display
}

// baseText writes an integer in a base with its prefix, in lower case for copying and upper case for display.
func baseText(value float64, base numberBase, upper bool) string {
	text := strconv.FormatInt(int64(math.Abs(value)), base.radix)
	if upper {
		text = strings.ToUpper(text)
	}
	sign := ""
	if value < 0 {
		sign = "-"
	}
	return sign + base.prefix + text
}

// groupedBinary writes an integer in binary, in groups of four digits, so long values stay readable.
func groupedBinary(value float64) string {
	digits := strconv.FormatInt(int64(math.Abs(value)), 2)
	if pad := len(digits) % 4; pad != 0 {
		digits = strings.Repeat("0", 4-pad) + digits
	}
	var groups []string
	for i := 0; i < len(digits); i += 4 {
		groups = append(groups, digits[i:i+4])
	}
	sign := ""
	if value < 0 {
		sign = "-"
	}
	return sign + "0b" + strings.Join(groups, " ")
}

// baseLines lists an integer in every base, plus its 64-bit two's complement when it is negative.
func baseLines(value float64) []DetailLine {
	lines := []DetailLine{
		{Label: "Hexadecimal", Value: baseText(value, basesByWord["hex"], true)},
		{Label: "Binary", Value: groupedBinary(value)},
		{Label: "Octal", Value: baseText(value, basesByWord["oct"], false)},
	}
	if value < 0 {
		twos := strconv.FormatUint(uint64(int64(value)), 16)
		lines = append(lines, DetailLine{Label: "Two's complement (64-bit)", Value: "0x" + strings.ToUpper(twos)})
	}
	return lines
}

// integerMathResult builds the answer of an expression made of integer math: exact digits and the other bases.
func integerMathResult(query, expression, natural string, value float64) (Result, bool) {
	if !isExactInteger(value) {
		return Result{}, false
	}
	raw, display := integerTexts(value)
	r := newResult(KindMath, strings.TrimSpace(query), expression, value, raw, display, "Copy result to clipboard")
	r.Expression = natural
	r.Extra = baseLines(value)
	return describe(r), true
}

// looksLikeBaseConversion reports whether an expression asks for a number in another base.
func looksLikeBaseConversion(expression string) bool {
	return baseConversionPattern.MatchString(strings.TrimSpace(expression))
}

// calculateBaseConversion answers "255 in hex": the left side is any integer expression, the right side the base.
func calculateBaseConversion(expression, query string) (Result, bool) {
	groups := baseConversionPattern.FindStringSubmatch(strings.TrimSpace(expression))
	if groups == nil {
		return Result{}, false
	}
	value, _, ok := evaluateExpression(normalizeNaturalMath(groups[1]))
	if !ok || !isExactInteger(value) {
		return Result{}, false
	}
	base := basesByWord[strings.ToLower(groups[2])[:3]]
	raw, display := baseText(value, base, false), baseText(value, base, true)
	if base.radix == 10 {
		raw, display = integerTexts(value)
	}
	r := newResult(KindBase, strings.TrimSpace(query), strings.TrimSpace(expression), value, raw, display, "Copy converted result to clipboard")
	r.TargetUnit = base.label
	if base.radix != 10 {
		r.SwapQuery = raw + " in dec"
	}
	r.Extra = baseLines(value)
	return describe(r), true
}
