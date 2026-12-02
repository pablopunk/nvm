package codemode

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ai/guard"
)

// maxFileWriteBytes is the largest text a program writes to a file: the user reads all of it in the question first.
const maxFileWriteBytes = 64 << 10

// checkShowableText refuses text the question cannot show as it will be written: text that is not UTF-8, that is too
// long to read, or that holds control, format, separator or default-ignorable characters, such as a NUL, a right-to-left
// override or a combining grapheme joiner, which hide or reorder what the user reads. Tabs and line breaks stay.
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
	case '\t', '\n', '\r':
		return false
	}
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) || guard.IsDefaultIgnorable(r)
}

// checkShowablePath refuses a path the question could not show so that the user reads the one the change acts on: one
// that is not UTF-8, or that holds a character that renders as nothing.
func checkShowablePath(path string) error {
	if !utf8.ValidString(path) {
		return fmt.Errorf("the path %s is not UTF-8, so the user could not read it", quotedPath(path))
	}
	for _, r := range path {
		if guard.IsDefaultIgnorable(r) {
			return fmt.Errorf("the path %s holds the invisible character U+%04X, so the user could not read it", quotedPath(path), r)
		}
	}
	return nil
}

// quotedPath is a path as a question shows it: a Go string literal, so every character that would not show as itself is
// escaped and a backslash is doubled, and two different paths never read the same.
func quotedPath(path string) string {
	return strconv.Quote(path)
}
