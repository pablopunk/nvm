package codemode

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
)

// Bounds of the previews a clipboard question shows. A copy shows its item nearly whole, which Show Full Request opens;
// a delete lists each item in short.
const (
	copyPreviewRunes   = 20000
	deletePreviewRunes = 200
	previewFiles       = 20
)

// describeClipboardList is the question of a list: the words it searches for, or how many of the newest items it reads.
func describeClipboardList(_ *gate, call protocol.ServiceCall) string {
	query := clipboardQueryOf(call)
	if query.Text == "" {
		return fmt.Sprintf("Read the %d newest clipboard history items", query.Limit)
	}
	return fmt.Sprintf("Read clipboard history items matching “%s”", agent.VisiblePayload(clip(query.Text, 60)))
}

// describeClipboardCopy is the question of a copy: the item the host will copy, as the history holds it.
func describeClipboardCopy(g *gate, call protocol.ServiceCall) string {
	plan := keptPlan[clipboardPlan](g)
	if len(plan.items) != 1 {
		return clipboardSubject("Copy clipboard item")(g, call) + ", which this turn did not find"
	}
	return "Copy back to the clipboard: " + g.clipboardItemPreview(plan.items[0], copyPreviewRunes)
}

// describeClipboardDelete is the question of a delete: every item it removes, as the history holds it.
func describeClipboardDelete(g *gate, call protocol.ServiceCall) string {
	plan := keptPlan[clipboardPlan](g)
	if len(plan.items) == 0 {
		return clipboardSubject("Delete clipboard items")(g, call) + ", which this turn did not find"
	}
	var question strings.Builder
	fmt.Fprintf(&question, "Delete %d clipboard history %s. This cannot be undone.", len(plan.items), plural(len(plan.items), "item", "items"))
	for _, item := range plan.items {
		question.WriteString("\n- " + g.clipboardItemPreview(item, deletePreviewRunes))
	}
	return question.String()
}

// clipboardItemPreview describes a history item from the history itself, with every hidden character written out: its
// text up to limit runes, a picture by its size, files by their names and sizes.
func (g *gate) clipboardItemPreview(item clipboard.Entry, limit int) string {
	copied := "copied " + ago(g.clock.Now(), item.CreatedAt)
	switch item.Kind {
	case clipboard.KindImage:
		return fmt.Sprintf("an image, %d×%d PNG, %s, %s", item.Width, item.Height, services.HumanBytes(item.Bytes), copied)
	case clipboard.KindFiles:
		return fmt.Sprintf("%d %s, %s:\n%s", len(item.Paths), plural(len(item.Paths), "file", "files"), copied, g.fileNamesAndSizes(item.Paths))
	}
	return fmt.Sprintf("%s, %s: “%s”", textKindName(item.Kind), copied, agent.VisiblePayload(clipCounting(item.Text, limit)))
}

func textKindName(kind clipboard.Kind) string {
	switch kind {
	case clipboard.KindHTML:
		return "formatted text (HTML)"
	case clipboard.KindRTF:
		return "formatted text (RTF)"
	}
	return "text"
}

// fileNamesAndSizes lists each file's path and size, one per line.
func (g *gate) fileNamesAndSizes(paths []string) string {
	lines := make([]string, 0, min(len(paths), previewFiles)+1)
	for _, path := range paths[:min(len(paths), previewFiles)] {
		lines = append(lines, "  "+agent.VisiblePayload(path)+g.fileSize(path))
	}
	if hidden := len(paths) - previewFiles; hidden > 0 {
		lines = append(lines, fmt.Sprintf("  and %d more", hidden))
	}
	return strings.Join(lines, "\n")
}

func (g *gate) fileSize(path string) string {
	if g.files == nil {
		return ""
	}
	info, err := g.files.Stat(path)
	switch {
	case err != nil:
		return " (missing)"
	case info.IsDir():
		return " (folder)"
	}
	return " (" + services.HumanBytes(info.Size()) + ")"
}

// clipCounting keeps at most limit runes of text and says how many it left out.
func clipCounting(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return fmt.Sprintf("%s… (%d more characters)", string(runes[:limit]), len(runes)-limit)
}
