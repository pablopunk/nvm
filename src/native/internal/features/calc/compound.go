package calc

import (
	"math"
	"regexp"
	"strings"
)

// compoundPattern matches two or more quantities added together, then a target: "5 ft 3 in in cm" and "1h 30m in
// minutes".
var compoundPattern = regexp.MustCompile(`(?i)^(?:convert\s+)?((?:` + numberPattern + `\s*` + unitPattern + `\s+)+` + numberPattern + `\s*` + unitPattern + `)\s+(?:in|to|as)\s+(` + unitPattern + `|timespan)$`)

// quantityPattern finds one amount and its unit inside the compound part.
var quantityPattern = regexp.MustCompile(`(` + numberPattern + `)\s*(` + unitPattern + `)`)

// compoundMatch is a compound quantity split into its parts and its target.
type compoundMatch struct {
	parts      [][2]string
	targetUnit string
}

// matchCompound splits an expression that sums quantities of one dimension.
func matchCompound(expression string) (compoundMatch, bool) {
	groups := compoundPattern.FindStringSubmatch(strings.TrimSpace(expression))
	if groups == nil {
		return compoundMatch{}, false
	}
	found := quantityPattern.FindAllStringSubmatch(groups[1], -1)
	match := compoundMatch{targetUnit: groups[2]}
	for _, part := range found {
		match.parts = append(match.parts, [2]string{part[1], part[2]})
	}
	return match, len(match.parts) >= 2
}

// calculateCompound adds the parts of a compound quantity in the base unit and converts the sum to the target. Every
// part must be a unit of one dimension that scales linearly.
func calculateCompound(expression, query string) (Result, bool) {
	match, ok := matchCompound(expression)
	if !ok {
		return Result{}, false
	}
	units, ok := compoundUnits(match.parts)
	if !ok {
		return Result{}, false
	}
	first := units[0]
	sum := 0.0
	for i, part := range match.parts {
		amount, ok := parseNumberLiteral(part[0])
		if !ok || units[i].dimension != first.dimension {
			return Result{}, false
		}
		sum += units[i].toBase(amount)
	}
	isTimespan := normalizeUnitAlias(match.targetUnit) == conversionTimespan
	var target unit
	value := sum
	if isTimespan {
		if first.dimension != dimensionTime {
			return Result{}, false
		}
	} else {
		target, ok = unitForAlias(match.targetUnit)
		if !ok || target.dimension != first.dimension {
			return Result{}, false
		}
		value = target.fromBase(sum)
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return Result{}, false
	}
	return conversionResult(query, strings.TrimSpace(expression), first, target, isTimespan, value), true
}

// compoundUnits resolves the unit of every part. A bare "m" is metres unless the other parts are times, as in
// "1h 30m", where it is minutes. Temperatures and fuel economies do not add up and are refused.
func compoundUnits(parts [][2]string) ([]unit, bool) {
	resolved := make([]unit, len(parts))
	dimension := dimension("")
	for i, part := range parts {
		partUnit, known := unitForAlias(part[1])
		if !known || partUnit.dimension == dimensionTemperature || partUnit.dimension == dimensionFuel {
			return nil, false
		}
		resolved[i] = partUnit
		if normalizeUnitAlias(part[1]) != "m" && dimension == "" {
			dimension = partUnit.dimension
		}
	}
	if dimension == dimensionTime {
		minutes, _ := unitForAlias("min")
		for i, part := range parts {
			if normalizeUnitAlias(part[1]) == "m" {
				resolved[i] = minutes
			}
		}
	}
	return resolved, true
}
