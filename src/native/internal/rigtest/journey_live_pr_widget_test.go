//go:build rig

package rigtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pullRequestsManifest and pullRequestsSource are the owner's own kind of extension, under an id only the rig uses: a list of their open pull
// requests that it reads by running gh.
const pullRequestsManifest = `{"apiVersion":"1.0","id":"rig.live-github-prs","title":"GitHub PRs","icon":"git-pull-request","capabilities":["shell"]}`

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

// fakePullRequestTitle is the one open pull request the fake gh reports, which the root widget must show.
const fakePullRequestTitle = "Fix the dropped first keystroke"

// fakeGH stands in for gh search prs over the owner's open pull requests: it reports one, as --json prints it, or its
// title alone with --jq '.[].title', the one jq expression it evaluates. Any other call, such as closed pull requests or another author, fails as gh does on a bad flag,
// so a widget that asks the wrong question shows no pull request.
const fakeGH = `#!/bin/sh
[ "$1" = search ] && [ "$2" = prs ] || { echo "fake gh: only gh search prs" >&2; exit 1; }
shift 2
author= state= jq= limit=1
while [ $# -gt 0 ]; do
	case "$1" in
	--author=*) author=${1#--author=} ;;
	--author) author=$2; shift ;;
	--state=*) state=${1#--state=} ;;
	--state) state=$2; shift ;;
	--jq=*|-q=*) jq=${1#*=} ;;
	--jq|-q) jq=$2; shift ;;
	--limit=*) limit=${1#--limit=} ;;
	--limit|-L) limit=$2; shift ;;
	--json|--sort|--order) shift ;;
	--json=*|--sort=*|--order=*) ;;
	*) echo "fake gh: unknown flag $1" >&2; exit 1 ;;
	esac
	shift
done
[ "$author" = @me ] && [ "$state" = open ] || { echo "fake gh: want --author=@me --state=open" >&2; exit 1; }
case "$limit" in ''|*[!0-9]*) echo "fake gh: invalid --limit $limit" >&2; exit 1 ;; esac
case "$jq" in ''|'.[].title'|'.[] | .title') ;; *) echo "fake gh: unsupported --jq $jq" >&2; exit 1 ;; esac
if [ -n "$jq" ]; then
	printf '%s\n' '` + fakePullRequestTitle + `'
else
	printf '%s\n' '[{"number":1,"title":"` + fakePullRequestTitle + `","url":"https://github.com/acme/app/pull/1","repository":{"name":"app","nameWithOwner":"acme/app"},"state":"open"}]'
fi
`

// installFakeGH puts the fake gh on the rig's PATH, refusing to replace any gh already there, and removes it after.
func installFakeGH(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("gh"); err == nil {
		t.Fatal("a real gh is on PATH; this journey needs the fake one")
	}
	const path = "/usr/local/bin/gh"
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	must(t, err)
	t.Cleanup(func() { _ = os.Remove(path) })
	_, err = file.WriteString(fakeGH)
	must(t, err)
	must(t, file.Close())
}

// TestLivePlainChatBuildsAPullRequestWidget runs only with NVM_RIG_LIVE=1: with a gh pull request extension installed,
// a plain AI chat is asked the owner's words for a widget of their open pull requests. It must write an extension that
// runs gh through the shell, not say an extension cannot reach GitHub, and the root must show the pull request a fake
// gh reports. It sends billed requests, so CI never runs it.
func TestLivePlainChatBuildsAPullRequestWidget(t *testing.T) {
	if os.Getenv("NVM_RIG_LIVE") != "1" {
		t.Skip("set NVM_RIG_LIVE=1 to sign in to production and run the real builder")
	}
	installFakeGH(t)
	origin := startLiveProxy(t)
	// The HOME is the other live journey's, whose sign-in it reuses. Its extensions stay for NVM_RIG_LIVE_REUSE: this
	// journey removes only the extensions it adds.
	home := filepath.Join(filepath.Dir(filepath.Dir(ArtifactsDir(t))), "live-home")
	extensions := filepath.Join(home, extensionsFolder)
	seeded := filepath.Join(extensions, "rig.live-github-prs")
	must(t, os.RemoveAll(seeded))
	// A chat a previous run left would match the typed words as its "Continue AI chat" row, and Return would reopen it.
	chats, _ := filepath.Glob(filepath.Join(home, ".local/share/nevermind/chats.json*"))
	for _, path := range chats {
		must(t, os.Remove(path))
	}
	kept := extensionNames(home)
	must(t, os.MkdirAll(seeded, 0o755))
	must(t, os.WriteFile(filepath.Join(seeded, "extension.json"), []byte(pullRequestsManifest), 0o644))
	must(t, os.WriteFile(filepath.Join(seeded, "main.go"), []byte(pullRequestsSource), 0o644))
	t.Setenv("NVM_RIG_KEYCHAIN_FILE", filepath.Join(home, "rig-keychain.json"))
	t.Cleanup(func() {
		for name := range extensionNames(home) {
			if !kept[name] {
				_ = os.CopyFS(filepath.Join(ArtifactsDir(t), "extensions", name), os.DirFS(filepath.Join(extensions, name)))
				_ = os.RemoveAll(filepath.Join(extensions, name))
			}
		}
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
	for len(extensionNames(home)) == len(kept)+1 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
	}
	time.Sleep(30 * time.Second)
	shoot(t, app, "live-pr-widget-chat")
	wrote := false
	for name := range extensionNames(home) {
		if kept[name] || name == "rig.live-github-prs" {
			continue
		}
		wrote = true
		manifest, _ := os.ReadFile(filepath.Join(extensions, name, "extension.json"))
		source, _ := os.ReadFile(filepath.Join(extensions, name, "main.go"))
		t.Logf("wrote %s: %s", name, manifest)
		if !strings.Contains(string(source), "Widgets(") || !strings.Contains(string(source), `"gh"`) {
			t.Errorf("%s is not a gh widget:\n%s", name, source)
		}
	}
	if !wrote {
		t.Fatal("the chat wrote no extension")
	}
	hidePalette(t, app)
	must(t, app.SummonPalette())
	_, err := app.WaitFor(fakePullRequestTitle, time.Minute)
	shoot(t, app, "live-pr-widget-root")
	if err != nil {
		t.Fatalf("the root shows no widget with the pull request gh reports: %v", err)
	}
}

// extensionNames is the set of extension folders in home.
func extensionNames(home string) map[string]bool {
	entries, _ := os.ReadDir(filepath.Join(home, extensionsFolder))
	names := map[string]bool{}
	for _, entry := range entries {
		names[entry.Name()] = true
	}
	return names
}
