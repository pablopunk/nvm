//go:build rig

package rigtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pullRequestsManifest and pullRequestsSource are the owner's own kind of extension: a list of their open pull
// requests that it reads by running gh.
const pullRequestsManifest = `{"apiVersion":"1.0","id":"user.github-prs","title":"GitHub PRs","icon":"git-pull-request","capabilities":["shell"]}`

const pullRequestsSource = `package main

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func Commands(ctx api.Context) ([]api.Command, error) {
	return []api.Command{{ID: "prs", Title: "My Pull Requests"}}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	out, err := ctx.Desktop().Shell().Exec("gh", []string{"search", "prs", "--author=@me", "--state=open", "--json", "title", "--jq", ".[].title"}, api.ShellOptions{})
	if err != nil {
		return api.Result{}, err
	}
	var items []api.Item
	for _, title := range strings.Split(strings.TrimSpace(out.Stdout), "\n") {
		items = append(items, api.Item{ID: title, Title: title})
	}
	view := api.ListView("My Pull Requests", items...)
	return api.Result{View: &view, Navigation: api.NavPush}, nil
}
`

// TestLivePlainChatBuildsAPullRequestWidget runs only with NVM_RIG_LIVE=1: with a gh pull request extension installed,
// a plain AI chat is asked the owner's words for a widget of their open pull requests. It must write an extension that
// runs gh through the shell, not say an extension cannot reach GitHub. It sends billed requests, so CI never runs it.
func TestLivePlainChatBuildsAPullRequestWidget(t *testing.T) {
	if os.Getenv("NVM_RIG_LIVE") != "1" {
		t.Skip("set NVM_RIG_LIVE=1 to sign in to production and run the real builder")
	}
	origin := startLiveProxy(t)
	home := filepath.Join(filepath.Dir(filepath.Dir(ArtifactsDir(t))), "live-home")
	extensions := filepath.Join(home, extensionsFolder)
	must(t, os.RemoveAll(extensions))
	seeded := filepath.Join(extensions, "user.github-prs")
	must(t, os.MkdirAll(seeded, 0o755))
	must(t, os.WriteFile(filepath.Join(seeded, "extension.json"), []byte(pullRequestsManifest), 0o644))
	must(t, os.WriteFile(filepath.Join(seeded, "main.go"), []byte(pullRequestsSource), 0o644))
	t.Setenv("NVM_RIG_KEYCHAIN_FILE", filepath.Join(home, "rig-keychain.json"))
	t.Cleanup(func() {
		_ = os.CopyFS(filepath.Join(ArtifactsDir(t), "extensions"), os.DirFS(extensions))
	})
	app := Launch(t, Options{Home: home, Backend: origin, Theme: "dark"})
	time.Sleep(30 * time.Second)

	openAccountPage(t, app)
	if _, err := app.WaitFor(signedInTemplate, 5*time.Second); err != nil {
		_, err = app.WaitFor(startSignInRow, elementWait)
		must(t, err)
		must(t, app.Key("Return"))
		waitForLiveSignIn(t, app)
	}
	hidePalette(t, app)

	const prompt = "can you do a widget with my open prs?"
	must(t, app.SummonPalette())
	must(t, app.Type(prompt))
	waitSearchValue(t, app, prompt)
	time.Sleep(time.Second)
	must(t, app.Key("Return"))
	deadline := time.Now().Add(6 * time.Minute)
	for extensionCount(home) == 1 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
	}
	time.Sleep(30 * time.Second)
	shoot(t, app, "live-pr-widget-chat")
	if extensionCount(home) == 1 {
		t.Fatal("the chat wrote no extension")
	}
	entries, err := os.ReadDir(extensions)
	must(t, err)
	for _, entry := range entries {
		if entry.Name() == "user.github-prs" {
			continue
		}
		manifest, _ := os.ReadFile(filepath.Join(extensions, entry.Name(), "extension.json"))
		source, _ := os.ReadFile(filepath.Join(extensions, entry.Name(), "main.go"))
		t.Logf("wrote %s: %s", entry.Name(), manifest)
		if !strings.Contains(string(source), "Widgets(") || !strings.Contains(string(source), `"gh"`) {
			t.Errorf("%s is not a gh widget:\n%s", entry.Name(), source)
		}
	}
	hidePalette(t, app)
	must(t, app.SummonPalette())
	time.Sleep(20 * time.Second)
	shoot(t, app, "live-pr-widget-root")
}
