// Package extlink names an installed extension in a chat reply: a Markdown link to the extension, titled with its
// name, which the app draws as a link that opens it. Prompts and tools write the link; the app reads it back. Layer: ai.
package extlink

import (
	"strings"
)

// scheme is where an extension link goes: the app's own URL scheme, under the extension host.
const scheme = "nvm://extension/"

// Markdown is the link to extension id, titled title: [Weather](nvm://extension/user.weather). A title that is empty
// falls back to the id.
func Markdown(id, title string) string {
	if title == "" {
		title = id
	}
	return "[" + escapedLinkText(title) + "](" + Destination(id) + ")"
}

// Destination is the address of extension id's link.
func Destination(id string) string {
	return scheme + id
}

// ID returns the extension a link's destination names, or false when dest is not an extension link.
func ID(dest string) (string, bool) {
	id, ok := strings.CutPrefix(dest, scheme)
	if !ok || id == "" || strings.ContainsAny(id, "/?# ") {
		return "", false
	}
	return id, true
}

// ReplyRule tells a model how to name an extension in a reply.
func ReplyRule() string {
	return "Name an extension in a reply as [Title](" + scheme + "id), never by its bare id."
}

// escapedLinkText escapes what would end or break a Markdown link's text.
func escapedLinkText(text string) string {
	return strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`, "\n", " ").Replace(text)
}
