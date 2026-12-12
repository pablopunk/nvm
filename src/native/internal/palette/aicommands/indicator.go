package aicommands

import (
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/commands"
	"github.com/pablopunk/nvm/native/internal/design"
)

const (
	BaseWidth           = 272
	BaseHeight          = 44
	expandedWidth       = 320
	messageLineHeight   = 16
	messageChromeHeight = 44
)

// Indicator makes the current state primary; the operation remains visible as quieter context. status is followed as
// a binding (give it a signal's Get), so the panel keeps its elements, its text crossfades and its activity loops on
// while the status changes; only a new tone, activity or layout makes the part that shows it anew.
func Indicator(status func() commands.Status) {
	ui.Current().Root().Style(s.Background(s.Transparent))
	design.IndicatorPane(func() {
		ui.Row().Style(s.Grow(1), s.Padding(6, 10), s.Gap(10), s.Align(s.Center),
			s.When(func() bool { return layoutOf(status()).wrap }, s.Padding(2, 10)),
		).Children(func() {
			ui.DynamicOn(func() statusMark { return markOf(status()) }, indicatorBadge)
			ui.DynamicOn(func() textLayout { return layoutOf(status()) }, func(l textLayout) { indicatorText(l, status) })
			ui.DynamicOn(func() statusMark { return markOf(status()) }, func(m statusMark) { recordingWaveform(m, status) })
		})
	})
}

// textLayout is what decides which text elements the indicator makes; the words themselves are bindings.
type textLayout struct {
	compact, hasContext, wrap bool
}

func layoutOf(st commands.Status) textLayout {
	_, context := primaryAndContext(st)
	short := fitsInline(st)
	wrap := st.Compact && !short
	return textLayout{compact: st.Compact || short, hasContext: context != "" && !wrap, wrap: wrap}
}

// primaryAndContext puts the subtitle first when there is one, with the title as its quieter context.
func primaryAndContext(st commands.Status) (primary, context string) {
	if st.Subtitle == "" {
		return st.Title, ""
	}
	return st.Subtitle, st.Title
}

func indicatorText(l textLayout, status func() commands.Status) {
	k := design.Tokens()
	primary := func() string { p, _ := primaryAndContext(status()); return p }
	context := func() string { _, c := primaryAndContext(status()); return c }
	if l.compact {
		label := ui.Text(primary).Style(s.Grow(1), s.FontSize(13), s.FontWeight(500), s.TextColor(k.Strong)).
			ContentTransition(design.IndicatorContentTransition())
		if l.wrap {
			label.Style(s.MinWidth(0), s.MaxLines(2))
		} else {
			label.Style(s.SingleLine(true))
		}
		if l.hasContext {
			ui.Box().Style(s.Width(1), s.Height(12), s.Background(k.EdgeStrong))
			ui.Text(context).Style(s.FontSize(11), s.TextColor(k.Muted), s.SingleLine(true))
		}
		return
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
		if l.hasContext {
			ui.Text(context).Style(s.FontSize(11), s.TextColor(k.Muted), s.SingleLine(true))
		}
		ui.Text(primary).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(k.Strong)).
			ContentTransition(design.IndicatorContentTransition())
	})
}

func fitsInline(st commands.Status) bool {
	return st.Tone != commands.ToneError && indicatorColumns(st.Title) <= 18 &&
		indicatorColumns(st.Subtitle) <= 20 && indicatorColumns(st.Title)+indicatorColumns(st.Subtitle) <= 24 &&
		!strings.ContainsAny(st.Title, "\r\n") && !strings.ContainsAny(st.Subtitle, "\r\n")
}

// Width uses the pill width for compact indicators and gives other explanations room to wrap.
func Width(st commands.Status) int {
	if layoutOf(st).compact {
		return BaseWidth
	}
	return expandedWidth
}

// Height reserves full message lines for explanations, including explicit breaks and wide glyphs.
func Height(st commands.Status) int {
	if layoutOf(st).compact {
		return BaseHeight
	}
	lines := 0
	for _, line := range strings.Split(st.Subtitle, "\n") {
		lines += max(1, (indicatorColumns(line)+31)/32)
	}
	return max(64, messageChromeHeight+lines*messageLineHeight)
}

func indicatorColumns(text string) int {
	columns := 0
	for _, r := range text {
		columns++
		if r == 'W' || r == 'M' || unicode.Is(unicode.Han, r) || r >= 0x2e80 {
			columns++
		}
	}
	return columns
}
