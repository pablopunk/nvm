package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
)

// clipboardHandleKind is the kind of the turn's handles that name clipboard history items.
const clipboardHandleKind = "clipboard"

// Bounds of what a program reads of the clipboard history.
const (
	defaultClipboardItems     = 20
	maxClipboardItems         = 100
	maxClipboardItemTextRunes = 1000
)

var errClipboardUnavailable = errors.New("clipboard history is not available in this build")

// clipboardRules are the operations of the clipboard history a program may use, all host code. A list may hold
// passwords and private text, so it asks once per exact call and makes the turn private. It returns each item under a
// handle the turn issued, never its id, so a copy or a delete acts only on an item the user let this turn find. A copy
// sends an item where any app can read it and a delete removes it, so each asks every time, with the items described
// from the history itself; the host's answer is the only confirmation.
func clipboardRules() map[key]rule {
	op := func(name string) key { return key{protocol.ServiceClipboardHistory, name} }
	return map[key]rule{
		op(protocol.OpList): {class: ClassSensitiveRead, label: "Reading clipboard history", prepare: prepareClipboardList,
			describe: describeClipboardList, journal: journalClipboardList, dispatch: dispatchClipboardList},
		op(protocol.OpCopy): {class: ClassExternal, label: "Copying a clipboard item", prepare: prepareClipboardCopy,
			describe: describeClipboardCopy, subject: clipboardSubject("Copy clipboard item"), journal: journalClipboardCopy,
			disclosesInPrivateTurn: true},
		op(protocol.OpRemove): {class: ClassDestructive, label: "Deleting clipboard items", prepare: prepareClipboardDelete,
			describe: describeClipboardDelete, subject: clipboardSubject("Delete clipboard items"), journal: journalClipboardDelete},
	}
}

// clipboardPlan is what the host found for the handles a copy or a delete names: each item, in the order named.
type clipboardPlan struct {
	handles []string
	items   []clipboard.Entry
}

// prepareClipboardList bounds how many items a list returns.
func prepareClipboardList(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	if g.clipboardHistory() == nil {
		return call, errClipboardUnavailable
	}
	query := clipboardQueryOf(call)
	if query.Limit <= 0 {
		query.Limit = defaultClipboardItems
	}
	query.Limit = min(query.Limit, maxClipboardItems)
	bounded, _ := json.Marshal(query)
	call.Args = bounded
	return call, nil
}

// dispatchClipboardList lists the items and gives the program each under the turn's handle: its text, clipped, or its
// files; a picture by its type only.
func dispatchClipboardList(g *gate, ctx context.Context, call protocol.ServiceCall) protocol.ServiceReply {
	reply := g.execute(ctx, key{protocol.ServiceClipboardHistory, protocol.OpList}, call)
	if reply.Failure != nil {
		return reply
	}
	var entries []api.ClipboardEntry
	if err := json.Unmarshal(reply.Data, &entries); err != nil {
		return failure(api.CodeInternal, "the clipboard history answered in a form the host cannot read")
	}
	handled := make([]api.ClipboardEntry, 0, len(entries))
	for _, entry := range entries {
		handled = append(handled, g.handledClipboardEntry(entry))
	}
	data, _ := json.Marshal(handled)
	return protocol.ServiceReply{Data: data}
}

func (g *gate) handledClipboardEntry(entry api.ClipboardEntry) api.ClipboardEntry {
	handled := api.ClipboardEntry{ID: g.handles.Issue(clipboardHandleKind, entry.ID), Type: entry.Type, CreatedAtMs: entry.CreatedAtMs}
	switch clipboard.Kind(entry.Type) {
	case clipboard.KindFiles:
		handled.FilePath, handled.FilePaths = entry.FilePath, entry.FilePaths
	case clipboard.KindImage:
	default:
		handled.Text = clip(entry.Text, maxClipboardItemTextRunes)
	}
	return handled
}

func prepareClipboardCopy(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.KeyArgs
	_ = json.Unmarshal(call.Args, &args)
	plan, err := g.planClipboardItems([]string{args.Key})
	keepPlan(g, plan)
	if err != nil {
		return call, err
	}
	resolved, _ := json.Marshal(protocol.KeyArgs{Key: plan.items[0].ID})
	call.Args = resolved
	return call, nil
}

func prepareClipboardDelete(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.IDsArgs
	_ = json.Unmarshal(call.Args, &args)
	plan, err := g.planClipboardItems(args.IDs)
	keepPlan(g, plan)
	if err != nil {
		return call, err
	}
	ids := make([]string, len(plan.items))
	for i, item := range plan.items {
		ids[i] = item.ID
	}
	resolved, _ := json.Marshal(protocol.IDsArgs{IDs: ids})
	call.Args = resolved
	return call, nil
}

// planClipboardItems finds the item of each handle in the history. A handle this turn did not issue, or whose item left
// the history, fails the call before anyone is asked.
func (g *gate) planClipboardItems(handles []string) (clipboardPlan, error) {
	plan := clipboardPlan{handles: uniqueStrings(handles)}
	history := g.clipboardHistory()
	switch {
	case history == nil:
		return plan, errClipboardUnavailable
	case len(plan.handles) == 0:
		return plan, errors.New("name at least one clipboard item")
	case len(plan.handles) > maxRemoveIDs:
		return plan, fmt.Errorf("at most %d clipboard items can be named at once", maxRemoveIDs)
	}
	for _, handle := range plan.handles {
		id, issued := g.handles.Resolve(clipboardHandleKind, handle)
		if !issued {
			return plan, fmt.Errorf("%q is not a clipboard item found in this turn; find it with Clipboard().List first", clip(handle, 40))
		}
		item, found := history.Get(id)
		if !found {
			return plan, fmt.Errorf("the clipboard item %s is no longer in history", handle)
		}
		plan.items = append(plan.items, item)
	}
	return plan, nil
}

// maxRemoveIDs is the most items one call names, the most the history removes at once.
const maxRemoveIDs = 200

func (g *gate) clipboardHistory() *clipboard.History {
	if g.history == nil {
		return nil
	}
	return g.history()
}

func clipboardQueryOf(call protocol.ServiceCall) api.ClipboardQuery {
	var query api.ClipboardQuery
	_ = json.Unmarshal(call.Args, &query)
	return query
}

// clipboardSubject names a copy or a delete for the model by the handles it named, never by the items' content.
func clipboardSubject(verb string) func(g *gate, call protocol.ServiceCall) string {
	return func(g *gate, _ protocol.ServiceCall) string {
		quoted := make([]string, 0, len(keptPlan[clipboardPlan](g).handles))
		for _, handle := range keptPlan[clipboardPlan](g).handles {
			quoted = append(quoted, clip(handle, 40))
		}
		return verb + " " + strings.Join(quoted, ", ")
	}
}

func journalClipboardList(_ *gate, _ protocol.ServiceCall, reply protocol.ServiceReply) string {
	var entries []api.ClipboardEntry
	_ = json.Unmarshal(reply.Data, &entries)
	return fmt.Sprintf("read %d clipboard %s (the user allowed it)", len(entries), plural(len(entries), "item", "items"))
}

func journalClipboardCopy(g *gate, call protocol.ServiceCall, reply protocol.ServiceReply) string {
	subject := lowerFirst(clipboardSubject("clipboard item")(g, call))
	var found bool
	if json.Unmarshal(reply.Data, &found) == nil && !found {
		return "did not copy " + subject + ": it left the history before the copy"
	}
	return "copied " + subject + " back to the clipboard (the user allowed it)"
}

func journalClipboardDelete(_ *gate, _ protocol.ServiceCall, reply protocol.ServiceReply) string {
	var removed int
	_ = json.Unmarshal(reply.Data, &removed)
	return fmt.Sprintf("deleted %d clipboard %s (the user allowed it)", removed, plural(removed, "item", "items"))
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	var unique []string
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			unique = append(unique, value)
		}
	}
	return unique
}
