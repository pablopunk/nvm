package codemode

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxFileWriteBytes is the largest text a program writes to a file: the user reads all of it in the question first.
const maxFileWriteBytes = 64 << 10

// zeroWidthJoiner joins the parts of one emoji, so it is shown faithfully although it is a format character.
const zeroWidthJoiner = '\u200d'

// checkShowableText refuses text the question cannot show as it will be written: text that is not UTF-8, that is too
// long to read, or that holds control, format or separator characters, such as a NUL or a right-to-left override, which
// hide or reorder what the user reads. Tabs and line breaks stay.
func checkShowableText(text string) error {
	if len(text) > maxFileWriteBytes {
		return fmt.Errorf("the text is %d bytes; a program writes at most %d KiB per file", len(text), maxFileWriteBytes>>10)
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, utf8.RuneError) {
		return fmt.Errorf("the text is not UTF-8, or holds the replacement character that stands for bytes that are not, so the user could not read what would be written")
	}
	for _, r := range text {
		if hidesFromTheReader(r) {
			return fmt.Errorf("the text holds the invisible character U+%04X, so the user could not read what would be written", r)
		}
	}
	return nil
}

// hidesFromTheReader reports whether a character of a file's text would not show as itself in the question.
func hidesFromTheReader(r rune) bool {
	switch r {
	case '\t', '\n', '\r', zeroWidthJoiner:
		return false
	}
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

// quotedPath is a path as a question shows it: in quotation marks, with every character that would not show as itself,
// such as a line break or a right-to-left override, written as its code point.
func quotedPath(path string) string {
	var quoted strings.Builder
	quoted.WriteString("“")
	for _, r := range path {
		switch {
		case r == utf8.RuneError:
			quoted.WriteString(`\uFFFD`)
		case unicode.IsPrint(r) && r != '“' && r != '”':
			quoted.WriteRune(r)
		default:
			fmt.Fprintf(&quoted, `\u%04X`, r)
		}
	}
	quoted.WriteString("”")
	return quoted.String()
}
