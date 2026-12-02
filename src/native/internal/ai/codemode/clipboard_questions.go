package codemode

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
)

// Bounds of the previews a delete question shows: each item in short. A copy question shows its item whole.
const (
	deletePreviewRunes = 200
	deletePreviewFiles = 20
)

// describeClipboardList is the question of a list: the whole query as the history runs it, with its words, its types
// and its limit.
func describeClipboardList(_ *gate, call protocol.ServiceCall) string {
	query, _ := effectiveClipboardQuery(call)
	var question strings.Builder
	if query.Text == "" {
		fmt.Fprintf(&question, "Read the %d newest clipboard history items", query.Limit)
	} else {
		fmt.Fprintf(&question, "Read up to %d clipboard history items matching “%s”", query.Limit, agent.VisiblePayload(query.Text))
	}
	if len(query.Types) > 0 {
		fmt.Fprintf(&question, ", of %s %s only", plural(len(query.Types), "type", "types"), strings.Join(query.Types, ", "))
	}
	return question.String()
}

// describeClipboardCopy is the question of a copy: everything the host will write, as the history holds it.
func describeClipboardCopy(g *gate, call protocol.ServiceCall) string {
	plan := keptPlan[clipboardPlan](g)
	if len(plan.items) != 1 {
		return clipboardSubject("Copy clipboard item")(g, call) + ", which this turn cannot copy"
	}
	return aiCopyQuestionOpening(plan.items[0].Kind) + g.aiCopyPreview(plan.items[0])
}

// aiCopyQuestionOpening says first how the copy writes the item: formatted text goes back as plain text only.
func aiCopyQuestionOpening(kind clipboard.Kind) string {
	if kind == clipboard.KindHTML || kind == clipboard.KindRTF {
		return "Copy back to the clipboard as plain text, without its formatting: "
	}
	return "Copy back to the clipboard: "
}

// aiCopyPreview shows what a copy writes, with every hidden character written out: a text's whole text, formatted
// text's plain text, which is all it copies, and every path of a file list, from the history alone.
func (g *gate) aiCopyPreview(item clipboard.Entry) string {
	copied := "copied " + ago(g.clock.Now(), item.CreatedAt)
	switch item.Kind {
	case clipboard.KindImage:
		return fmt.Sprintf("an image, %d×%d PNG, %s, %s", item.Width, item.Height, services.HumanBytes(item.Bytes), copied)
	case clipboard.KindFiles:
		return fmt.Sprintf("%d %s, %s:\n%s", len(item.Paths), plural(len(item.Paths), "file", "files"), copied, filePathLines(item.Paths, maxAICopyFiles))
	}
	return fmt.Sprintf("%s, %s: “%s”", textKindName(item.Kind), copied, agent.VisiblePayload(clipCounting(item.Text, maxAICopyRunes)))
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
		question.WriteString("\n- " + g.deletePreview(item))
	}
	return question.String()
}

// deletePreview describes a history item in short, from the history alone, with every hidden character written out.
func (g *gate) deletePreview(item clipboard.Entry) string {
	copied := "copied " + ago(g.clock.Now(), item.CreatedAt)
	switch item.Kind {
	case clipboard.KindImage:
		return fmt.Sprintf("an image, %d×%d PNG, %s, %s", item.Width, item.Height, services.HumanBytes(item.Bytes), copied)
	case clipboard.KindFiles:
		return fmt.Sprintf("%d %s, %s:\n%s", len(item.Paths), plural(len(item.Paths), "file", "files"), copied, filePathLines(item.Paths, deletePreviewFiles))
	}
	return fmt.Sprintf("%s, %s: “%s”", textKindName(item.Kind), copied, agent.VisiblePayload(clipCounting(item.Text, deletePreviewRunes)))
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

// filePathLines lists up to limit paths as the history stored them, one quoted and escaped path per line, so paths that
// differ only by a tab or a trailing space read differently. It looks at no file: what the user reads is what the
// history holds.
func filePathLines(paths []string, limit int) string {
	lines := make([]string, 0, min(len(paths), limit)+1)
	for _, path := range paths[:min(len(paths), limit)] {
		lines = append(lines, "  "+strconv.Quote(path))
	}
	if hidden := len(paths) - limit; hidden > 0 {
		lines = append(lines, fmt.Sprintf("  and %d more", hidden))
	}
	return strings.Join(lines, "\n")
}

// clipCounting keeps at most limit runes of text and says how many it left out.
func clipCounting(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return fmt.Sprintf("%s… (%d more characters)", string(runes[:limit]), len(runes)-limit)
}
