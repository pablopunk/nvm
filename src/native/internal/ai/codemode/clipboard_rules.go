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
// handle the turn issued for the item's content as read, never its id, so a copy or a delete acts only on an item the
// user let this turn find, and only while it still holds what the turn read. A copy sends an item where any app can
// read it and a delete removes it, so each asks every time, with the items described from the history itself; the
// host's answer is the only confirmation, and the host writes or deletes exactly what the question showed.
func clipboardRules() map[key]rule {
	op := func(name string) key { return key{protocol.ServiceClipboardHistory, name} }
	return map[key]rule{
		op(protocol.OpList): {class: ClassSensitiveRead, label: "Reading clipboard history", prepare: prepareClipboardList,
			describe: describeClipboardList, journal: journalClipboardList, dispatch: dispatchClipboardList},
		op(protocol.OpCopy): {class: ClassExternal, label: "Copying a clipboard item", prepare: prepareClipboardCopy,
			describe: describeClipboardCopy, subject: clipboardSubject("Copy clipboard item"), journal: journalClipboardCopy,
			dispatch: dispatchClipboardCopy, disclosesInPrivateTurn: true},
		op(protocol.OpRemove): {class: ClassDestructive, label: "Deleting clipboard items", prepare: prepareClipboardDelete,
			describe: describeClipboardDelete, subject: clipboardSubject("Delete clipboard items"), journal: journalClipboardDelete,
			dispatch: dispatchClipboardDelete},
	}
}

// prepareClipboardList makes the list the one the history runs, so the question shows exactly that.
func prepareClipboardList(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	if g.clipboardHistory() == nil {
		return call, errClipboardUnavailable
	}
	query, err := effectiveClipboardQuery(call)
	if err != nil {
		return call, err
	}
	call.Args, _ = json.Marshal(query)
	return call, nil
}

// effectiveClipboardQuery is the list a program asked for as the history runs it: the words trimmed as the history
// trims them, each type named once and known, and the limit bounded.
func effectiveClipboardQuery(call protocol.ServiceCall) (api.ClipboardQuery, error) {
	query := clipboardQueryOf(call)
	query.Text = strings.TrimSpace(query.Text)
	query.Types = uniqueStrings(query.Types)
	for _, name := range query.Types {
		if !clipboard.Kind(name).Valid() {
			return query, fmt.Errorf("%q is not a clipboard type; use text, html, rtf, image or files", clip(name, 40))
		}
	}
	if query.Limit <= 0 {
		query.Limit = defaultClipboardItems
	}
	query.Limit = min(query.Limit, maxClipboardItems)
	return query, nil
}

// dispatchClipboardList lists the items and gives the program each under the turn's handle: its text, clipped, or its
// files; a picture by its type only.
func dispatchClipboardList(g *gate, _ context.Context, call protocol.ServiceCall) protocol.ServiceReply {
	history := g.clipboardHistory()
	if history == nil {
		return failure(api.CodeUnavailable, errClipboardUnavailable.Error())
	}
	query := clipboardQueryOf(call)
	kinds := make([]clipboard.Kind, 0, len(query.Types))
	for _, name := range query.Types {
		kinds = append(kinds, clipboard.Kind(name))
	}
	entries := history.Find(clipboard.Query{Text: query.Text, Kinds: kinds, Limit: query.Limit})
	handled := make([]api.ClipboardEntry, 0, len(entries))
	for _, entry := range entries {
		handled = append(handled, g.handledClipboardEntry(entry))
	}
	data, _ := json.Marshal(handled)
	return protocol.ServiceReply{Data: data}
}

// clipboardEntryFieldsAProgramReads are the json fields of api.ClipboardEntry a list hands a program, which the capability
// index shows. Markup, pictures and thumbnails never reach a program.
var clipboardEntryFieldsAProgramReads = []string{"id", "type", "text", "filePath", "filePaths", "createdAtMs"}

func (g *gate) handledClipboardEntry(entry clipboard.Entry) api.ClipboardEntry {
	handled := api.ClipboardEntry{ID: g.handles.Issue(clipboardHandleKind, entry.ID, entry.Version()), Type: string(entry.Kind),
		CreatedAtMs: entry.CreatedAt.UnixMilli()}
	switch entry.Kind {
	case clipboard.KindFiles:
		handled.FilePaths = entry.Paths
		if len(entry.Paths) > 0 {
			handled.FilePath = entry.Paths[0]
		}
	case clipboard.KindImage:
	default:
		handled.Text = clip(entry.Text, maxClipboardItemTextRunes)
	}
	return handled
}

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

func journalClipboardCopy(g *gate, call protocol.ServiceCall, _ protocol.ServiceReply) string {
	return "copied " + lowerFirst(clipboardSubject("clipboard item")(g, call)) + " back to the clipboard (the user allowed it)"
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
