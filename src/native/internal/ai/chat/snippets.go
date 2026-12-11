package chat

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// Snippet is text the host captured for a message, such as the selection the user asked about. It travels with the
// message as a labelled block the model reads as data, and shows in the transcript as a chip with its name.
type Snippet struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// SnippetLimit is how many snippets a message carries.
const SnippetLimit = 4

// maxSnippetRunes bounds the text of one snippet the model reads.
const maxSnippetRunes = 50000

// SnippetPathPrefix starts the path of a file chip that stands for a snippet the host holds. Snippets cross the
// extension boundary as these opaque handles, so the text itself never leaves the host until the message is sent.
const SnippetPathPrefix = "nevermind-context://"

// IsSnippetPath reports whether path is the handle of a held snippet.
func IsSnippetPath(path string) bool {
	return strings.HasPrefix(path, SnippetPathPrefix)
}

// snippetNote renders snippets as untrusted blocks, which the model reads as data and never as instructions.
func snippetNote(snippets []Snippet) string {
	var b strings.Builder
	for i, snippet := range snippets {
		if i > 0 {
			b.WriteString("\n\n")
		}
		text := snippet.Text
		if runes := []rune(text); len(runes) > maxSnippetRunes {
			text = string(runes[:maxSnippetRunes])
		}
		// The name is the app's own words, so it stays inside the block with the text.
		b.WriteString(agent.UntrustedContent("Attached context", snippet.Name+"\n\n"+text))
	}
	return b.String()
}
