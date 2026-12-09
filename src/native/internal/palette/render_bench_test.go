package palette

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
)

const benchRowCount = 1000

func benchRootView() *View {
	titles := make([]string, benchRowCount)
	for i := range titles {
		titles[i] = fmt.Sprintf("Command %04d", i)
	}
	return &View{
		Title:       "Nevermind",
		Placeholder: "Watcha gonna do?",
		Search: func(q string) []search.Item {
			out := make([]search.Item, 0, len(titles))
			for _, title := range titles {
				if strings.Contains(strings.ToLower(title), q) {
					out = append(out, search.Item{Kind: search.KindCommands, Title: title, Actions: []search.Action{
						{Title: "Open", Run: func(search.Host) {}},
					}})
				}
			}
			return out
		},
	}
}

type benchPalette struct {
	p   *Palette
	win *fakeWindow
	tt  *ui.Tester
}

func openBenchPalette() *benchPalette {
	p := New(Options{Root: benchRootView(), Clock: fake.NewClock(), Synchronous: true})
	win := newFakeWindow()
	p.Attach(win)
	b := &benchPalette{p: p, win: win, tt: ui.NewTester(p.View, DefaultWidth, DefaultHeight)}
	p.Show()
	b.settle()
	return b
}

func (b *benchPalette) settle() {
	b.tt.Frame()
	b.win.drain()
	b.tt.Frame()
}

func BenchmarkPaletteOpenFirstFrame(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		openBenchPalette()
	}
}

func BenchmarkPaletteFrameAtRest(b *testing.B) {
	bp := openBenchPalette()
	b.ReportAllocs()
	for b.Loop() {
		bp.tt.Frame()
	}
}

func BenchmarkPaletteArrowDown(b *testing.B) {
	bp := openBenchPalette()
	b.ReportAllocs()
	for b.Loop() {
		bp.tt.Key(0, ui.KeyDown)
		bp.win.drain()
		bp.tt.Frame()
	}
}

func BenchmarkPaletteTypeAndClear(b *testing.B) {
	bp := openBenchPalette()
	b.ReportAllocs()
	for b.Loop() {
		bp.tt.Type("9")
		bp.settle()
		bp.tt.Key(0, ui.KeyBackspace)
		bp.settle()
	}
}
