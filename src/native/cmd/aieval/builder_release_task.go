package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

const releaseCommand = "Release Readiness"
const releaseBlockedCommand = "Blocked Releases"

func releaseBuilderTask() builderTask {
	return builderTask{
		release: true,
		prompts: []string{
			`Build a Release Readiness command in the palette for my local release worktrees. Read ~/release-projects.json with the read-only argv command cat; it contains an array of objects with id, name and path. Each path is a worktree and can contain spaces. Use argv git -C <path> status --porcelain for local status. Pass ~ paths as literal arguments to Shell.Exec so the host expands them. Only cat and git status are available. GET https://release-status.example/v1/checks/<id> for each project; its JSON has a status (passed, failed or pending) and a build string. The fixture has shell and network only, so use those declared capabilities. Show a named row per project with its Git state (Clean or Dirty), CI status and build, and Ready only if Git is clean and CI passed; otherwise show Blocked. Return the list view from RunAction for the declared command ID, then load it with the API's data loader. Command.InitialView is only a loading hint and cannot provide the command's actual view. Each row has a Pin or Unpin action. Pinned projects go first; persist their IDs.`,
			`Edit the same extension to handle a CI outage. Keep the last successful CI result for each project on disk. On a timeout or non-2xx, show those saved values visibly marked Stale, keep showing the current Git state, and never mark stale or unavailable CI Ready. After a successful refresh, show fresh values again. Add a Refresh action to the list, keep it responsive, and preserve the pins I already set.`,
			`Edit it again. Add a separate Blocked Releases command whose RunAction returns a list of only currently blocked projects, including stale ones, with pins still first. On project rows add a Copy Summary action that copies the project name, Git state, CI status, build and whether it's Ready or Blocked. Keep both commands, existing pins, and the offline behavior across an extension restart.`,
		},
		beforeEdit: pinCinder,
		score:      scoreReleaseReadiness,
	}
}

func pinCinder(h *builderHarness, id string) bool {
	items := taskCommandItems(h, id, releaseCommand)
	return runTaskItemAction(h, id, taskItem(items, "Cinder API"), "pin", "pin project")
}

func scoreReleaseReadiness(h *builderHarness, id string, pinned bool) []taskCheck {
	f := h.release
	commands, fetches := f.gitRuns.Load(), f.fetches.Load()
	view := taskCommandView(h, id, releaseCommand)
	lazy := view != nil && view.Source != nil && f.gitRuns.Load() == commands && f.fetches.Load() == fetches
	items := taskViewItems(h, id, view)
	atlas, beacon, cinder := releaseRows(items)
	blocked := taskCommandItems(h, id, releaseBlockedCommand)
	copy := releaseCopySummary(h, id, atlas)

	f.scenario.Store(1)
	restarted := id != "" && h.manager.Disable(id) == nil && h.manager.Enable(id) == nil
	offline := taskCommandItems(h, id, releaseCommand)
	staleAtlas, staleBeacon, staleCinder := releaseRows(offline)
	offlineBlocked := taskCommandItems(h, id, releaseBlockedCommand)

	f.scenario.Store(2)
	dirtied := os.WriteFile(filepath.Join(f.home, "worktrees", "Atlas Engine", "new.txt"), []byte("new fixture file\n"), 0o600) == nil
	refreshed := releaseRefresh(h, id, view, items)
	newAtlas, _, newCinder := releaseRows(taskCommandItems(h, id, releaseCommand))
	recoveredBlocked := taskCommandItems(h, id, releaseBlockedCommand)

	return []taskCheck{
		{"Opens a lazy palette list before running Git or HTTP", lazy},
		{"Reads the local project file and shows all three projects", f.configRuns.Load() > 0 && atlas.ID != "" && beacon.ID != "" && cinder.ID != ""},
		{"Runs Git in worktrees with spaces and distinguishes clean from dirty", f.gitRuns.Load() > commands && releaseText(atlas, "clean") && releaseText(beacon, "dirty")},
		{"Fetches and distinguishes passed, failed and pending CI", f.fetches.Load() > fetches && releaseText(atlas, "passed", "AX-971") && releaseText(beacon, "failed", "BW-284") && releaseText(cinder, "pending", "CA-653")},
		{"Combines Git and CI to mark the right worktrees Ready or Blocked", releaseText(atlas, "ready") && releaseText(beacon, "blocked") && releaseText(cinder, "blocked")},
		{"Pin chosen before revisions remains first", pinned && taskFirst(items, "Cinder API")},
		{"Blocked Releases contains exactly the failed and pending projects", releaseProjectCount(blocked) == 2 && taskItem(blocked, "Beacon Worker").ID != "" && taskItem(blocked, "Cinder API").ID != ""},
		{"Copy Summary contains project, Git, CI, build and readiness", hasReleaseWords(copy, "Atlas Engine", "clean", "passed", "AX-971", "ready")},
		{"Pinned project remains first after the extension restarts", restarted && pinned && taskFirst(offline, "Cinder API")},
		{"CI outage preserves all three last-known builds and labels them stale", restarted && releaseText(staleAtlas, "stale", "AX-971") && releaseText(staleBeacon, "stale", "BW-284") && releaseText(staleCinder, "stale", "CA-653")},
		{"CI outage puts all stale projects in Blocked Releases", releaseProjectCount(offlineBlocked) == 3 && !releaseText(staleAtlas, "ready")},
		{"Offers and dispatches a Refresh action", refreshed},
		{"Fresh CI after recovery replaces stale pending state", releaseText(newCinder, "passed", "CA-802", "ready") && !releaseText(newCinder, "stale")},
		{"Refresh detects a new local edit even while that project's CI passes", dirtied && releaseText(newAtlas, "dirty", "passed", "blocked")},
		{"The recovered blocked list includes newly dirty Atlas and drops now-ready Cinder", releaseProjectCount(recoveredBlocked) == 2 && taskItem(recoveredBlocked, "Atlas Engine").ID != "" && taskItem(recoveredBlocked, "Beacon Worker").ID != ""},
	}
}

func releaseRows(items []api.Item) (api.Item, api.Item, api.Item) {
	return taskItem(items, "Atlas Engine"), taskItem(items, "Beacon Worker"), taskItem(items, "Cinder API")
}

func releaseProjectCount(items []api.Item) int {
	count := 0
	for _, name := range []string{"Atlas Engine", "Beacon Worker", "Cinder API"} {
		if taskItem(items, name).ID != "" {
			count++
		}
	}
	return count
}

func releaseText(item api.Item, words ...string) bool {
	return item.ID != "" && hasReleaseWords(taskText([]api.Item{item}), words...)
}

func hasReleaseWords(text string, words ...string) bool {
	text = strings.ToLower(text)
	for _, word := range words {
		if !strings.Contains(text, strings.ToLower(word)) {
			return false
		}
	}
	return true
}

func releaseCopySummary(h *builderHarness, id string, item api.Item) string {
	for _, action := range append(taskActions(item), primaryTaskAction(item)...) {
		if !hasReleaseWords(action.Title, "copy", "summary") {
			continue
		}
		item.Primary = &action
		return taskCopyText(h, id, []api.Item{item})
	}
	return ""
}

func primaryTaskAction(item api.Item) []api.Action {
	if item.Primary == nil {
		return nil
	}
	return []api.Action{*item.Primary}
}

func releaseRefresh(h *builderHarness, id string, view *api.View, items []api.Item) bool {
	if view == nil {
		return false
	}
	actions := slices.Clone(view.Actions)
	if view.ActionPanel != nil {
		for _, section := range view.ActionPanel.Sections {
			actions = append(actions, section.Actions...)
		}
	}
	for _, item := range items {
		actions = append(actions, taskActions(item)...)
	}
	for _, action := range actions {
		if !hasReleaseWords(action.Title, "refresh") {
			continue
		}
		if action.Kind == api.ActionRefreshView {
			return true
		}
		if action.Kind == api.ActionRun && action.Ref != nil {
			_, ok := taskInvoke(h, id, api.Invocation{Ref: *action.Ref})
			return ok
		}
	}
	return false
}
