package tools

import (
	"fmt"
	"strings"
	"unicode"
)

// visiblePayload is the whole of a call's payload as the user approves it: nothing clipped, and every character that
// draws nothing or reorders the text, such as a control character, a zero-width space or a direction override, written
// out as its code point, so what the user reads is what runs. A backslash is doubled first, so a text that spells out a
// code point never reads as the character itself. Line breaks and tabs stay, so multiline text reads as lines.
func visiblePayload(text string) string {
	var out strings.Builder
	for _, char := range text {
		if char == '\\' {
			out.WriteString(`\\`)
			continue
		}
		if char == '\n' || char == '\t' || !hidesFromReader(char) {
			out.WriteRune(char)
			continue
		}
		fmt.Fprintf(&out, `\u{%04X}`, char)
	}
	return out.String()
}

func hidesFromReader(char rune) bool {
	return unicode.IsControl(char) || unicode.Is(unicode.Cf, char) || char == unicode.ReplacementChar
}
