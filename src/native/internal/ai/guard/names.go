package guard

import (
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// IsDefaultIgnorable reports a Unicode Default_Ignorable_Code_Point, which renders as nothing, such as U+034F, U+200D or
// U+FE0F. It derives the property as Unicode's DerivedCoreProperties does: Other_Default_Ignorable_Code_Point, format
// characters and variation selectors, less white space, the interlinear annotation characters, the Egyptian format
// controls and the prepended concatenation marks.
func IsDefaultIgnorable(r rune) bool {
	if !unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Cf, unicode.Variation_Selector) {
		return false
	}
	isInterlinearAnnotation := r >= 0xFFF9 && r <= 0xFFFB
	isEgyptianFormatControl := r >= 0x13430 && r <= 0x1343F
	return !unicode.Is(unicode.White_Space, r) && !isInterlinearAnnotation && !isEgyptianFormatControl &&
		!unicode.Is(unicode.Prepended_Concatenation_Mark, r)
}

var caseFolder = cases.Fold()

// comparableName is a file name as a protected-name check compares it: with the characters that render as nothing
// removed, in compatibility normal form and case-folded, so every spelling a file system could read as a protected
// name, or a person could read as one, is caught. It only ever makes a check refuse more.
func comparableName(name string) string {
	visible := strings.Map(func(r rune) rune {
		if IsDefaultIgnorable(r) {
			return -1
		}
		return r
	}, name)
	return caseFolder.String(norm.NFKC.String(visible))
}
