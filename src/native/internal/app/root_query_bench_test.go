package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/classifyimage"
	"github.com/pablopunk/nvm/native/internal/fixtures"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
	"github.com/pablopunk/nvm/native/internal/store"
)

var benchCapturedRoot *rootInput

type rootQueryBenchStep struct {
	query string
	title string
}

var rootQueryBenchSteps = []rootQueryBenchStep{
	{query: "lo", title: "Lock Screen"},
	{query: "lock screen", title: "Lock Screen"},
	{query: "quit nevermind", title: "Quit Nevermind"},
	{query: "documents", title: "Documents"},
	{query: "classify image", title: classifyimage.Title},
	{query: "zq locker", title: "Lock Screen"},
	{query: "fire", title: "Firefox"},
	{query: "firefox", title: "Firefox"},
	{query: "rewrite the release notes", title: "Continue conversation: Rewrite the release notes"},
}

// BenchmarkTypedRootQuery measures one sequence of typed queries through the palette's synchronous
// coordinator, including narrowing, alias matching and unrelated queries. One operation is the
// whole sequence. The handler counter records work performed by the four command-placed built-ins.
func BenchmarkTypedRootQuery(b *testing.B) {
	for _, chatCount := range []int{8, 500} {
		b.Run(fmt.Sprintf("chats=%d", chatCount), func(b *testing.B) {
			p, calls := rootQueryBenchPalette(b, chatCount)
			checkRootQueryBenchRows(b, p)
			calls.Store(0)
			b.ReportAllocs()
			for b.Loop() {
				for _, step := range rootQueryBenchSteps {
					p.SetQuery(step.query)
				}
			}
			b.ReportMetric(float64(calls.Load())/float64(b.N*len(rootQueryBenchSteps)), "command-searches/key")
			benchItems = p.Results()
		})
	}
}

// BenchmarkCaptureRoot isolates the state capture that runs on the input thread. The chat
// service is populated before timing so only the read path contributes to the result.
func BenchmarkCaptureRoot(b *testing.B) {
	for _, chatCount := range []int{8, 500} {
		b.Run(fmt.Sprintf("chats=%d", chatCount), func(b *testing.B) {
			p, _ := rootQueryBenchPalette(b, chatCount)
			benchCapturedRoot = p.captureRoot()
			b.ReportAllocs()
			for b.Loop() {
				benchCapturedRoot = p.captureRoot()
			}
		})
	}
}

func checkRootQueryBenchRows(b *testing.B, p *App) {
	b.Helper()
	for _, step := range rootQueryBenchSteps {
		p.SetQuery(step.query)
		if !p.Settled() {
			b.Fatalf("query %q returned an unfinished snapshot", step.query)
		}
		rows := p.Results()
		row := slices.IndexFunc(rows, func(row search.Item) bool { return row.Title == step.title })
		if row < 0 {
			b.Fatalf("query %q did not find %q", step.query, step.title)
		}
		if step.query == "zq locker" && rows[row].Accessory != p.shortcutLabelOf("Command+Alt+L") {
			b.Fatalf("the alias result lost its shortcut: %q", rows[row].Accessory)
		}
	}
}

func rootQueryBenchPalette(b *testing.B, chatCount int) (*App, *atomic.Uint64) {
	b.Helper()
	home := b.TempDir()
	isolateUserFolders(b, home)
	set := fake.NewSet()
	set.System.SetHome(home)
	set.Capabilities = platform.NewCapabilities(platform.AllCapabilities()...)
	p := &App{
		S:      &Settings{Engine: "google", ClipLimit: 100, Disabled: map[string]bool{}},
		appsvc: newFixtureAppServices(goldenApps()),
		chats:  rootQueryBenchChats(b, set, chatCount),
		clip:   benchClipboard(b, benchClipEntries(fixtures.ClipboardEntries(100))),
		files:  newTestFiles(b, home, fixtures.Files(500)),
		ports:  set.Ports(),
	}
	p.systemSvc = newSystemServices(p.ports, goldenOS)
	surfaces := paletteSurfaces(p)
	surfaces.index = fileIndexPort{p: p}
	surfaces.extras = p.testExtensionPorts()
	builtins := builtInExtensions(builtInInputs{
		Zone: time.UTC, Clock: surfaces.extras.clock, Clipboard: p.clipboardOptions, SearchEngine: "google",
	})
	calls := new(atomic.Uint64)
	for i, extension := range builtins {
		if slices.Contains(commandPlacedBuiltIns, extension.Manifest().Identity.ID) {
			builtins[i] = countRootQueryBenchCalls(extension, calls)
		}
	}
	p.exts.mgr.Store(newManagerWithFakes(b, surfaces, builtins, surfaces.extras.clock, nil, p.appsvc))
	if err := p.aliasStore().Add(shortcuts.CommandLockScreen, "zq locker"); err != nil {
		b.Fatal(err)
	}
	if err := p.shortcutsManager().SetAction(shortcuts.CommandLockScreen, "Command+Alt+L"); err != nil {
		b.Fatal(err)
	}
	p.newPalette(searchClock, true)
	p.SetStack(p.rootView())
	return p, calls
}

func rootQueryBenchChats(b *testing.B, set *fake.Set, count int) *chat.Service {
	b.Helper()
	chats := make([]chat.Chat, 0, count)
	for _, fixture := range fixtures.Chats(count) {
		record := chat.Chat{
			ID: fixture.ID, Title: fixture.Title, Kind: chat.KindConversation, Tier: chat.TierFast,
			CreatedAt: fixture.Updated, UpdatedAt: fixture.Updated,
		}
		for _, message := range fixture.Messages {
			record.Messages = append(record.Messages, chat.Message{
				Author: chat.Author(message.Role), Text: message.Content, Status: chat.StatusComplete, At: fixture.Updated,
			})
		}
		chats = append(chats, record)
	}
	dir := b.TempDir()
	data, err := json.Marshal(map[string]any{"schemaVersion": 1, "data": map[string]any{"chats": chats}})
	if err != nil {
		b.Fatal(err)
	}
	set.FS.Seed(filepath.Join(dir, "chats.json"), data)
	state, err := store.Open(set.FS, set.Clock, dir)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = state.Close() })
	service := chat.New(chat.Options{Store: chat.OpenStore(state, set.Clock), Clock: set.Clock})
	if got := len(service.Chats()); got != count {
		b.Fatalf("fixture loaded %d conversations, want %d", got, count)
	}
	return service
}

type rootQueryBenchExtension struct {
	api.Extension
	search api.SearchProvider
	calls  *atomic.Uint64
}

func (e rootQueryBenchExtension) SearchItems(ctx api.Context, query string) ([]api.Item, error) {
	e.calls.Add(1)
	return e.search.SearchItems(ctx, query)
}

func countRootQueryBenchCalls(extension api.Extension, calls *atomic.Uint64) api.Extension {
	counted := rootQueryBenchExtension{Extension: extension, search: extension.(api.SearchProvider), calls: calls}
	if root, ok := extension.(api.RootProvider); ok {
		return struct {
			rootQueryBenchExtension
			api.RootProvider
		}{counted, root}
	}
	return struct {
		rootQueryBenchExtension
		api.ActionHandler
	}{counted, extension.(api.ActionHandler)}
}
