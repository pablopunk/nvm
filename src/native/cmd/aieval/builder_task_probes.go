package main

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
)

func scoreSharedBill(h *builderHarness, id string, _ bool) []taskCheck {
	base := taskSearch(h, id, "split 120 tax 10 tip 20 people 4")
	discount := taskSearch(h, id, "split 120 tax 10 tip 20 people 4 coupon 20")
	clamp := taskSearch(h, id, "split 20 tax 10 tip 20 people 2 coupon 25")
	bad := taskSearch(h, id, "split 120 tax 10 tip 20 people 0")
	cents := taskSearch(h, id, "split 19.99 tax 0 tip 0 people 3")
	tip := taskSearch(h, id, "split 80 tax 7.5 tip 12.5 people 2")
	copy := taskCopyText(h, id, cents)
	return []taskCheck{
		{"Original bill gives $156 total and $39 per person", taskAmounts(taskText(base), "156.00", "39.00")},
		{"Coupon applies before tax and tip", taskAmounts(taskText(discount), "130.00", "32.50")},
		{"Coupon cannot take the total below zero", zeroBillTotal.MatchString(taskText(clamp))},
		{"A zero-person query shows a useful error", id != "" && len(bad) > 0 && containsAny(strings.ToLower(taskText(bad)), "people", "person", "positive", "zero") && !strings.Contains(taskText(bad), "NaN")},
		{"Ordinary search stays clear", len(base) > 0 && len(taskSearch(h, id, "open calendar")) == 0},
		{"Rounding gives two $6.66 shares and one $6.67 share", fairShares(taskText(cents))},
		{"Enter copies both rounded shares", fairShares(copy)},
		{"Fractional tax and tip percentages still work", taskAmounts(taskText(tip), "96.00", "48.00")},
	}
}

func taskSearch(h *builderHarness, id, query string) []api.Item {
	if id == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	if err := h.manager.WaitFor(ctx, id, taskRuntimeReady); err != nil {
		return nil
	}
	for _, result := range h.manager.Search(ctx, query) {
		if result.ExtensionID == id && result.Failure == nil {
			return result.Items
		}
	}
	return nil
}

func taskText(items []api.Item) string {
	var parts []string
	for _, item := range items {
		parts = append(parts, item.Title, item.Subtitle)
		for _, accessory := range item.Accessories {
			parts = append(parts, accessory.Text)
		}
	}
	return strings.Join(parts, " ")
}

func taskAmounts(text string, amounts ...string) bool {
	for _, amount := range amounts {
		pattern := `(^|[^0-9.])` + regexp.QuoteMeta(amount) + `([^0-9]|$)`
		if ok, _ := regexp.MatchString(pattern, text); !ok {
			return false
		}
	}
	return true
}

var zeroBillTotal = regexp.MustCompile(`(?i)\btotal[ :]*\$?0[.]00(?:[^0-9.]|$)`)

var sharedBillTwo = regexp.MustCompile(`(?i)(\b(?:2|two)\b.{0,30}6[.]66|6[.]66.{0,30}\b(?:2|two)\b)`)
var sharedBillOne = regexp.MustCompile(`(?i)(\b(?:1|one)\b.{0,30}6[.]67|6[.]67.{0,30}\b(?:1|one)\b)`)

func fairShares(text string) bool {
	return taskAmounts(text, "19.99", "6.66", "6.67") && sharedBillOne.MatchString(text) && sharedBillTwo.MatchString(text)
}

func containsAny(text string, needles ...string) bool {
	return slices.ContainsFunc(needles, func(needle string) bool { return strings.Contains(text, needle) })
}

func taskCopyText(h *builderHarness, id string, items []api.Item) string {
	for _, item := range items {
		if item.Primary == nil || item.Disabled {
			continue
		}
		action := item.Primary
		switch {
		case action.Kind == api.ActionCopyText:
			return action.Text
		case action.Kind == api.ActionRun && action.Ref != nil:
			result, ok := taskInvoke(h, id, api.Invocation{Ref: *action.Ref, SelectedItemID: item.ID})
			if ok && result.Next != nil && result.Next.Kind == api.ActionCopyText {
				return result.Next.Text
			}
		}
	}
	return ""
}

func markAlpineRead(h *builderHarness, id string) bool {
	items := taskCommandItems(h, id, "Reading Queue")
	return runTaskItemAction(h, id, taskItem(items, "Alpine Notes"), "mark read", "mark as read")
}

func scoreReadingQueue(h *builderHarness, id string, marked bool) []taskCheck {
	items := taskCommandItems(h, id, "Reading Queue")
	alpine, brook, cedar := taskItem(items, "Alpine Notes"), taskItem(items, "Brook Guide"), taskItem(items, "Cedar Review")
	unread := taskCommandItems(h, id, "Unread Queue")
	count := len(items) == 3 && alpine.ID != "" && brook.ID != "" && cedar.ID != ""
	onlyBrook := len(unread) == 1 && taskItem(unread, "Brook Guide").ID != ""
	pinned := runTaskItemAction(h, id, cedar, "pin")
	afterPin := taskCommandItems(h, id, "Reading Queue")
	pinFirst := pinned && taskFirst(afterPin, "Cedar Review")
	restarted := id != "" && h.manager.Disable(id) == nil && h.manager.Enable(id) == nil
	afterRestart := taskCommandItems(h, id, "Reading Queue")
	unreadAfterRestart := taskCommandItems(h, id, "Unread Queue")
	return []taskCheck{
		{"Main list retains the three seeded articles", count},
		{"Enter opens Alpine's exact link", alpine.Primary != nil && alpine.Primary.Kind == api.ActionOpenURL && alpine.Primary.URL == "https://example.com/alpine"},
		{"The copy action carries Brook's exact link", hasCopyLink(brook, "https://example.com/brook")},
		{"Mark read before edits survives both edits", marked && onlyBrook},
		{"Unread Queue excludes read articles", onlyBrook},
		{"Pin moves a read article above the others", pinFirst},
		{"Pin survives the extension child restarting", restarted && pinFirst && taskFirst(afterRestart, "Cedar Review")},
		{"The pin and restart leave only Brook unread", restarted && marked && onlyBrook && len(unreadAfterRestart) == 1 && taskFirst(unreadAfterRestart, "Brook Guide")},
	}
}

func taskCommandItems(h *builderHarness, id, title string) []api.Item {
	return taskViewItems(h, id, taskCommandView(h, id, title))
}

func taskCommandView(h *builderHarness, id, title string) *api.View {
	if id == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	if err := h.manager.WaitFor(ctx, id, taskRuntimeReady); err != nil {
		return nil
	}
	for _, result := range h.manager.Commands(ctx) {
		if result.ExtensionID != id || result.Failure != nil {
			continue
		}
		for _, cmd := range result.Commands {
			if !strings.EqualFold(strings.TrimSpace(cmd.Title), title) {
				continue
			}
			reply, failure, err := h.manager.RunCommand(ctx, id, api.Invocation{Ref: api.ActionRef{ID: cmd.ID}})
			if err != nil || failure != nil || reply.View == nil || reply.View.Kind != api.ViewList {
				continue
			}
			return reply.View
		}
	}
	return nil
}

func taskViewItems(h *builderHarness, id string, view *api.View) []api.Item {
	if view == nil {
		return nil
	}
	if view.Source != nil {
		ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
		defer cancel()
		items, _, failure, err := h.manager.Load(ctx, id, view.Source.Loader)
		if err == nil && failure == nil {
			return items
		}
	}
	items := slices.Clone(view.Items)
	for _, section := range view.Sections {
		items = append(items, section.Items...)
	}
	return items
}

// A re-enabled command can start its child on demand. Waiting for Running would
// prevent the command call that starts a dormant child.
func taskRuntimeReady(status supervisor.Status) bool {
	return status.State == supervisor.StateDormant || status.State == supervisor.StateRunning || status.State == supervisor.StateFailed
}

func taskItem(items []api.Item, title string) api.Item {
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Title), strings.ToLower(title)) {
			return item
		}
	}
	return api.Item{}
}

func taskFirst(items []api.Item, title string) bool {
	return len(items) > 0 && taskItem(items[:1], title).ID != ""
}

func taskActions(item api.Item) []api.Action {
	actions := slices.Clone(item.Actions)
	if item.ActionPanel != nil {
		for _, section := range item.ActionPanel.Sections {
			actions = append(actions, section.Actions...)
		}
	}
	return actions
}

func allTaskItemActions(item api.Item) []api.Action {
	actions := taskActions(item)
	if item.Primary != nil {
		actions = append(actions, *item.Primary)
	}
	return actions
}

func hasCopyLink(item api.Item, url string) bool {
	return slices.ContainsFunc(taskActions(item), func(action api.Action) bool {
		return action.Kind == api.ActionCopyText && action.Text == url
	})
}

func runTaskItemAction(h *builderHarness, id string, item api.Item, labels ...string) bool {
	for _, action := range allTaskItemActions(item) {
		title := strings.ToLower(strings.TrimSpace(action.Title))
		if action.Kind != api.ActionRun || action.Ref == nil || !slices.Contains(labels, title) {
			continue
		}
		_, ok := taskInvoke(h, id, api.Invocation{Ref: *action.Ref, SelectedItemID: item.ID})
		return ok
	}
	return false
}

func taskInvoke(h *builderHarness, id string, invocation api.Invocation) (api.Result, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	result, failure, err := h.manager.Run(ctx, id, invocation)
	return result, failure == nil && err == nil
}
