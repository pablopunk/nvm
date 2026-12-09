package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/search"
)

// maxDetailDiagnostics is how many of the runtime's newest diagnostics the detail pane shows.
const maxDetailDiagnostics = 5

// extensionDetailPane is the side pane of an extension row: its folder, its declared capabilities and the newest
// diagnostics the runtime kept.
func extensionDetailPane(l manager.Listing) func(_ search.Host) {
	return func(_ search.Host) { drawExtensionDetail(l) }
}

func drawExtensionDetail(l manager.Listing) {
	t := design.Tokens()
	ui.ScrollView().Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text(extensionTitle(l)).Style(s.FontSize(13), s.TextColor(t.Strong))
			ui.Text(l.ID).Style(s.FontSize(11), s.TextColor(t.Tertiary))
			ui.Text("State: "+extensionStateLabel(l)).Style(s.FontSize(11), s.TextColor(t.Secondary))
			if reason := extensionReason(l); reason != "" {
				ui.Text(reason).Style(s.FontSize(11), s.TextColor(t.Secondary))
			}
			if l.OnlyOn != "" {
				ui.Text("Works on: "+l.OnlyOn).Style(s.FontSize(11), s.TextColor(t.Secondary))
			}
			ui.Divider()
			drawDetailSection("Folder", []string{l.Dir}, "")
			drawDetailSection("Capabilities", capabilityLines(l), "None declared")
			drawDetailSection("Diagnostics", newestLines(l.Runtime.Diagnostics, maxDetailDiagnostics), "No diagnostics yet")
		})
	})
}

func drawDetailSection(heading string, lines []string, empty string) {
	t := design.Tokens()
	ui.Text(heading).Style(s.FontSize(11), s.TextColor(t.Tertiary))
	if len(lines) == 0 {
		ui.Text(empty).Style(s.FontSize(11), s.TextColor(t.Secondary))
		return
	}
	for _, line := range lines {
		ui.Text(line).Style(s.FontSize(11), s.TextColor(t.Primary))
	}
}

// capabilityLines names each declared capability, marking the ones this version does not know.
func capabilityLines(l manager.Listing) []string {
	lines := make([]string, 0, len(l.Capabilities))
	for _, capability := range l.Capabilities {
		line := string(capability)
		if slices.Contains(l.UnknownCapabilities, capability) {
			line += " (unknown)"
		}
		lines = append(lines, line)
	}
	return lines
}

// newestLines keeps the last n lines of a log, which are the newest.
func newestLines(lines []string, n int) []string {
	if len(lines) > n {
		return lines[len(lines)-n:]
	}
	return lines
}
