package calc

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

// physicalConstant is a named value with the symbol and unit a person knows it by. Its names are lower-case words
// that need no spaces; phrases such as "speed of light" are rewritten to the first name before parsing.
type physicalConstant struct {
	title   string
	symbol  string
	value   float64
	unit    string
	names   []string
	phrases []string
	// symbols are case-sensitive one-letter names such as c, g and G, which a person writes in physics. Lower-case
	// letters that are also units (g gram) only mean a constant inside an arithmetic expression, where units never
	// appear, because a conversion is recognized first.
	symbols []string
	// bare lets a spelled-out phrase of the name alone, with no "=" or "calc" before it, answer as a lookup.
	bare bool
}

// constantTable lists the constants. The values are the 2019 SI definitions and CODATA 2018 measurements.
var constantTable = []physicalConstant{
	{title: "Pi", symbol: "π", value: math.Pi, names: []string{"pi", "π"}},
	{title: "Tau", symbol: "τ", value: 2 * math.Pi, names: []string{"tau", "τ"}},
	{title: "Euler's number", symbol: "e", value: math.E, names: []string{"e"}},
	{title: "Golden ratio", symbol: "φ", value: (1 + math.Sqrt(5)) / 2, names: []string{"phi", "φ", "goldenratio"}, phrases: []string{"golden ratio"}, bare: true},
	{title: "Speed of light", symbol: "c", value: 299792458, unit: "m/s", names: []string{"speedoflight", "lightspeed"}, phrases: []string{"speed of light"}, symbols: []string{"c"}, bare: true},
	{title: "Standard gravity", symbol: "g", value: 9.80665, unit: "m/s²", names: []string{"gravity", "stdgravity"}, phrases: []string{"standard gravity", "gravitational acceleration", "earth gravity"}, symbols: []string{"g"}},
	{title: "Gravitational constant", symbol: "G", value: 6.6743e-11, unit: "m³/(kg·s²)", names: []string{"gravitationalconstant", "newtonconstant"}, phrases: []string{"gravitational constant", "newton constant"}, symbols: []string{"G"}, bare: true},
	{title: "Planck constant", symbol: "h", value: 6.62607015e-34, unit: "J·s", names: []string{"planck", "planckconstant"}, phrases: []string{"planck constant", "planck's constant"}, symbols: []string{"h"}, bare: true},
	{title: "Reduced Planck constant", symbol: "ħ", value: 6.62607015e-34 / (2 * math.Pi), unit: "J·s", names: []string{"hbar", "ħ", "reducedplanck"}, phrases: []string{"reduced planck constant"}},
	{title: "Boltzmann constant", symbol: "k_B", value: 1.380649e-23, unit: "J/K", names: []string{"boltzmann", "boltzmannconstant"}, phrases: []string{"boltzmann constant"}, bare: true},
	{title: "Avogadro constant", symbol: "N_A", value: 6.02214076e23, unit: "1/mol", names: []string{"avogadro", "avogadronumber", "avogadroconstant"}, phrases: []string{"avogadro number", "avogadro constant", "avogadro's number"}, bare: true},
	{title: "Elementary charge", symbol: "e", value: 1.602176634e-19, unit: "C", names: []string{"elementarycharge", "electroncharge"}, phrases: []string{"elementary charge", "electron charge"}, bare: true},
	{title: "Electron mass", symbol: "mₑ", value: 9.1093837015e-31, unit: "kg", names: []string{"electronmass"}, phrases: []string{"electron mass"}, bare: true},
	{title: "Proton mass", symbol: "mₚ", value: 1.67262192369e-27, unit: "kg", names: []string{"protonmass"}, phrases: []string{"proton mass"}, bare: true},
	{title: "Molar gas constant", symbol: "R", value: 8.314462618, unit: "J/(mol·K)", names: []string{"gasconstant"}, phrases: []string{"gas constant", "molar gas constant"}, symbols: []string{"R"}, bare: true},
	{title: "Vacuum permittivity", symbol: "ε₀", value: 8.8541878128e-12, unit: "F/m", names: []string{"epsilon", "permittivity"}, phrases: []string{"vacuum permittivity"}},
}

// constantsByName indexes the constants by every lower-case name, and constantsBySymbol by case-sensitive symbol.
var (
	constantsByName   = map[string]*physicalConstant{}
	constantsBySymbol = map[string]*physicalConstant{}
	constantPhrases   = buildConstantPhrases()
)

// phraseRewrite replaces one spelled-out constant name with the single word the tokenizer reads.
type phraseRewrite struct {
	pattern *regexp.Regexp
	word    string
}

// buildConstantPhrases fills the lookup tables from constantTable and returns the phrase rewrites, longest first.
func buildConstantPhrases() []phraseRewrite {
	var rewrites []phraseRewrite
	for i := range constantTable {
		c := &constantTable[i]
		for _, name := range c.names {
			constantsByName[name] = c
		}
		for _, symbol := range c.symbols {
			constantsBySymbol[symbol] = c
		}
		for _, phrase := range c.phrases {
			word := strings.NewReplacer(" ", "", "'", "").Replace(phrase)
			constantsByName[word] = c
			rewrites = append(rewrites, phraseRewrite{pattern: regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(phrase) + `\b`), word: word})
		}
	}
	sort.SliceStable(rewrites, func(i, j int) bool { return len(rewrites[i].word) > len(rewrites[j].word) })
	return rewrites
}

// replaceConstantPhrases rewrites "speed of light" and the other spelled-out names into words.
func replaceConstantPhrases(expression string) string {
	for _, rewrite := range constantPhrases {
		expression = rewrite.pattern.ReplaceAllString(expression, rewrite.word)
	}
	return expression
}

// constantValue returns the value of a constant written as raw. One-letter symbols are case-sensitive; every other
// name is not.
func constantValue(raw string) (float64, bool) {
	if c, ok := constantsBySymbol[raw]; ok {
		return c.value, true
	}
	if c, ok := constantsByName[strings.ToLower(raw)]; ok {
		return c.value, true
	}
	return 0, false
}

// bareConstant finds the constant a whole expression names, when the name may stand alone as a lookup. Only
// spelled-out phrases such as "planck constant" count: a single word such as "planck" stays free for app and file
// searches and answers only inside arithmetic or after "=".
func bareConstant(expression string) (*physicalConstant, bool) {
	trimmed := strings.TrimSpace(expression)
	if !strings.ContainsAny(trimmed, " \t") {
		return nil, false
	}
	word := strings.ReplaceAll(strings.ToLower(replaceConstantPhrases(trimmed)), " ", "")
	c, ok := constantsByName[word]
	return c, ok && c.bare
}

// looksLikeConstantName reports whether an expression is just the name of a constant that may be looked up.
func looksLikeConstantName(expression string) bool {
	_, ok := bareConstant(expression)
	return ok
}

// calculateConstant answers a lookup such as "speed of light" with the value, symbol and unit.
func calculateConstant(expression, query string) (Result, bool) {
	c, ok := bareConstant(expression)
	if !ok {
		return Result{}, false
	}
	raw := formatRawNumber(c.value, 12)
	if magnitude := math.Abs(c.value); magnitude < 1e-4 || magnitude >= 1e9 {
		raw = strings.ReplaceAll(scientificText(c.value), "e+", "e")
	}
	display := raw
	if c.unit != "" {
		display += " " + c.unit
	}
	r := newResult(KindMath, strings.TrimSpace(query), c.title, c.value, raw, display, "Copy constant to clipboard")
	r.Extra = []DetailLine{{Label: "Constant", Value: c.title}, {Label: "Symbol", Value: c.symbol}}
	if c.unit != "" {
		r.Extra = append(r.Extra, DetailLine{Label: "Unit", Value: c.unit})
	}
	return describe(r), true
}
