package calc

import (
	"math"
	"strconv"
	"strings"
)

// The bitwise operators, as the one-byte codes the tokenizer gives them. "xor" is a word because ^ is the power
// operator; the shifts are the two-character << and >>.
const (
	opOr         byte = '|'
	opXor        byte = 'x'
	opAnd        byte = '&'
	opShiftLeft  byte = '<'
	opShiftRight byte = '>'
	opNot        byte = '~'
)

// isBitwiseStart reports whether a bitwise operator begins at index: & | ~ << >>.
func isBitwiseStart(runes []rune, index int) bool {
	switch runes[index] {
	case '&', '|', '~':
		return true
	case '<', '>':
		return index+1 < len(runes) && runes[index+1] == runes[index]
	}
	return false
}

// readBitwiseOperator reads the operator at index and returns it with the index after it.
func readBitwiseOperator(runes []rune, index int) (token, int) {
	r := runes[index]
	width := 1
	if r == '<' || r == '>' {
		width = 2
	}
	return token{kind: tokenOperator, text: string(r), integer: true}, index + width
}

// identifierToken builds the token of a word. "xor" is the bitwise operator; every other word is an identifier.
func identifierToken(word string) token {
	lowered := strings.ToLower(word)
	if lowered == "xor" {
		return token{kind: tokenOperator, text: string(opXor), integer: true}
	}
	return token{kind: tokenIdentifier, text: lowered, raw: word}
}

// readBasePrefixed reads 0x, 0b and 0o literals and returns the value and the index after it.
func readBasePrefixed(runes []rune, start int) (float64, int, bool) {
	if start+2 >= len(runes) || runes[start] != '0' {
		return 0, 0, false
	}
	base := 0
	switch runes[start+1] {
	case 'x', 'X':
		base = 16
	case 'b', 'B':
		base = 2
	case 'o', 'O':
		base = 8
	default:
		return 0, 0, false
	}
	end := start + 2
	for end < len(runes) && isDigitInBase(runes[end], base) {
		end++
	}
	if end == start+2 {
		return 0, 0, false
	}
	value, err := strconv.ParseUint(string(runes[start+2:end]), base, 64)
	if err != nil || value > maxExactInteger {
		return 0, 0, false
	}
	return float64(value), end, true
}

// isDigitInBase reports whether r is a digit of base 2, 8 or 16.
func isDigitInBase(r rune, base int) bool {
	switch {
	case r >= '0' && r <= '9':
		return int(r-'0') < base
	case base == 16 && r >= 'a' && r <= 'f', base == 16 && r >= 'A' && r <= 'F':
		return true
	}
	return false
}

// bitInteger converts a value to the integer the bitwise operators work on. Fractions and values past the exact
// float64 range have no bits to operate on and are refused.
func bitInteger(value float64) (int64, bool) {
	if !isExactInteger(value) {
		return 0, false
	}
	return int64(value), true
}

// exactBits returns an integer result as a value, or NaN when it left the exact float64 range.
func exactBits(result int64) float64 {
	if result > maxExactInteger || result < -maxExactInteger {
		return math.NaN()
	}
	return float64(result)
}

// bitwiseNot is ~x.
func bitwiseNot(value float64) float64 {
	integer, ok := bitInteger(value)
	if !ok {
		return math.NaN()
	}
	return exactBits(^integer)
}

// bitwiseBinary applies a bitwise operator to two integers, or yields NaN when an operand is not an exact integer, a
// shift count is negative, or the result overflows the exact range.
func bitwiseBinary(op byte, left, right float64) float64 {
	a, okLeft := bitInteger(left)
	b, okRight := bitInteger(right)
	if !okLeft || !okRight {
		return math.NaN()
	}
	switch op {
	case opAnd:
		return float64(a & b)
	case opOr:
		return float64(a | b)
	case opXor:
		return float64(a ^ b)
	}
	if b < 0 || b > 63 {
		return math.NaN()
	}
	if op == opShiftRight {
		return float64(a >> uint(b))
	}
	shifted := a << uint(b)
	if shifted>>uint(b) != a {
		return math.NaN()
	}
	return exactBits(shifted)
}
