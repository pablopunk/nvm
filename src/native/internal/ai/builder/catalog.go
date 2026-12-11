package builder

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/extlink"
	"github.com/pablopunk/nvm/native/internal/ext/sourcecheck"
)

// Installed is one extension the builder can see before it writes: its id and title, whether it is on, and the
// command and row titles its source declares, and the capabilities it declares, which say how it gets its data.
type Installed struct {
	ID           string
	Title        string
	Enabled      bool
	Titles       []string
	Capabilities []string
}

// installedSection lists the installed extensions in the system prompt and tells the model not to write a duplicate.
func installedSection(installed []Installed) string {
	if len(installed) == 0 {
		return "## Installed extensions\n\nNone yet."
	}
	lines := []string{
		"## Installed extensions",
		"",
		"Check this list before you write an extension. If an installed extension already does exactly what the user asks, name it instead of writing a duplicate. " +
			"When one already gets the data the user asks about, such as a shell extension that runs gh, read it with read_extension and reuse its calls in the new extension. " +
			"This chat changes only the extension it writes: to change another, the user opens that extension's own chat. " + extlink.ReplyRule(),
		"",
	}
	for _, entry := range installed {
		lines = append(lines, "- "+installedLine(entry))
	}
	return strings.Join(lines, "\n")
}

// installedLine describes one installed extension to the model: the link a reply names it with, whose address ends in
// its id, then its state, row titles and capabilities.
func installedLine(entry Installed) string {
	state := "off"
	if entry.Enabled {
		state = "on"
	}
	line := fmt.Sprintf("%s (%s); rows: %s", extlink.Markdown(entry.ID, entry.Title), state, strings.Join(quoteAll(entry.Titles), ", "))
	if len(entry.Capabilities) > 0 {
		line += "; uses: " + strings.Join(entry.Capabilities, ", ")
	}
	return line
}

func quoteAll(titles []string) []string {
	if len(titles) == 0 {
		return []string{"none"}
	}
	quoted := make([]string, len(titles))
	for i, title := range titles {
		quoted[i] = fmt.Sprintf("%q", title)
	}
	return quoted
}

// titleClash returns the installed extension, other than the candidate's own, that already declares a row title the
// candidate declares too, and that title. Two rows with one title is the duplicate the user would see.
func titleClash(candidate Candidate, installed []Installed) (Installed, string, bool) {
	own := sourcecheck.DisplayTitles(candidate.SourceFiles())
	for _, entry := range installed {
		if entry.ID == candidate.Manifest.ID {
			continue
		}
		for _, title := range own {
			for _, existing := range entry.Titles {
				if sourcecheck.SameTitle(title, existing) {
					return entry, title, true
				}
			}
		}
	}
	return Installed{}, "", false
}
