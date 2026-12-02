package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
)

// Bounds of what the AI may copy back: no more than its question can show in full.
const (
	maxAICopyRunes = 100_000
	maxAICopyFiles = 200
)

// maxRemoveIDs is the most items one call names, the most the history removes at once.
const maxRemoveIDs = 200

// clipboardPlan is what the host found for the handles a copy or a delete names: each item as the turn read it, in the
// order named. The question describes these items, and the host acts on them only while they still hold that content.
type clipboardPlan struct {
	handles []string
	items   []clipboard.Entry
}

func (p clipboardPlan) versions() []clipboard.ItemVersion {
	versions := make([]clipboard.ItemVersion, 0, len(p.items))
	for _, item := range p.items {
		versions = append(versions, clipboard.VersionOf(item))
	}
	return versions
}

func prepareClipboardCopy(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.KeyArgs
	_ = json.Unmarshal(call.Args, &args)
	plan, err := g.planClipboardItems([]string{args.Key})
	keepPlan(g, plan)
	if err != nil {
		return call, err
	}
	return call, refusalOfAICopy(plan.items[0])
}

// refusalOfAICopy says why the AI may not copy an item back: it copies only what its question shows in full.
func refusalOfAICopy(item clipboard.Entry) error {
	if !itemIsValidUTF8(item) {
		return errors.New("this item holds bytes that are not valid text, so the AI cannot copy it back exactly; copy it from Clipboard History instead")
	}
	switch item.Kind {
	case clipboard.KindImage:
		return errors.New("the AI cannot copy a picture back to the clipboard; copy it from Clipboard History instead")
	case clipboard.KindFiles:
		if len(item.Paths) > maxAICopyFiles {
			return fmt.Errorf("this item lists %d files, more than the %d the AI may copy back; copy it from Clipboard History instead", len(item.Paths), maxAICopyFiles)
		}
		return nil
	}
	if runes := utf8.RuneCountInString(item.Text); runes > maxAICopyRunes {
		return fmt.Errorf("this item is %d characters long, more than the %d the AI may copy back; copy it from Clipboard History instead", runes, maxAICopyRunes)
	}
	return nil
}

// itemIsValidUTF8 reports whether everything the AI copy would write is valid UTF-8: the write is JSON, which would
// replace other bytes and could turn a file path into another file's.
func itemIsValidUTF8(item clipboard.Entry) bool {
	if item.Kind == clipboard.KindFiles {
		for _, path := range item.Paths {
			if !utf8.ValidString(path) {
				return false
			}
		}
		return true
	}
	return utf8.ValidString(item.Text)
}

// dispatchClipboardCopy writes the item the user allowed, read once more under the history's lock: the files of a file
// list, and the plain text of anything else, formatted text too. An item replaced while the user was asked is not copied.
func dispatchClipboardCopy(g *gate, ctx context.Context, call protocol.ServiceCall) protocol.ServiceReply {
	plan, history := keptPlan[clipboardPlan](g), g.clipboardHistory()
	if history == nil || len(plan.items) != 1 {
		return failure(api.CodeUnavailable, errClipboardUnavailable.Error())
	}
	item, current := history.GetVersion(clipboard.VersionOf(plan.items[0]))
	if !current {
		return failure(api.CodeNotFound, "the clipboard item changed or left the history while the user was asked, so nothing was copied; find it again with Clipboard().List")
	}
	write := aiCopyWriteOf(item, call.CallID)
	if reply := g.execute(ctx, key{write.Service, write.Op}, write); reply.Failure != nil {
		return reply
	}
	found, _ := json.Marshal(true)
	return protocol.ServiceReply{Data: found}
}

// aiCopyWriteOf is the clipboard write of what the copy question showed: a file list's files, and any other item's plain
// text, without HTML or RTF markup.
func aiCopyWriteOf(item clipboard.Entry, callID uint64) protocol.ServiceCall {
	write := protocol.ServiceCall{CallID: callID, Service: protocol.ServiceDesktopClipboard, Op: protocol.OpWriteText}
	if item.Kind == clipboard.KindFiles {
		write.Op = protocol.OpWriteFiles
		write.Args, _ = json.Marshal(protocol.WriteFilesArgs{Paths: item.Paths})
		return write
	}
	write.Args, _ = json.Marshal(protocol.WriteTextArgs{Text: item.Text})
	return write
}

func prepareClipboardDelete(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.IDsArgs
	_ = json.Unmarshal(call.Args, &args)
	plan, err := g.planClipboardItems(args.IDs)
	keepPlan(g, plan)
	return call, err
}

// dispatchClipboardDelete deletes the items the user allowed, all of them or none: an item replaced while the user was
// asked stops the whole delete.
func dispatchClipboardDelete(g *gate, _ context.Context, _ protocol.ServiceCall) protocol.ServiceReply {
	plan, history := keptPlan[clipboardPlan](g), g.clipboardHistory()
	if history == nil || len(plan.items) == 0 {
		return failure(api.CodeUnavailable, errClipboardUnavailable.Error())
	}
	removed, err := history.RemoveVersions(plan.versions())
	switch {
	case errors.Is(err, clipboard.ErrVersionChanged):
		return failure(api.CodeNotFound, "nothing was deleted: a clipboard item changed or left the history while the user was asked; find the items again with Clipboard().List")
	case err != nil:
		return failure(api.CodeInternal, "the clipboard history could not save the deletion")
	}
	data, _ := json.Marshal(removed)
	return protocol.ServiceReply{Data: data}
}

// planClipboardItems finds the item of each handle in the history as the turn read it. A handle this turn did not issue,
// or whose item changed or left the history since, fails the call before anyone is asked.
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
		id, version, issued := g.handles.Resolve(clipboardHandleKind, handle)
		if !issued {
			return plan, fmt.Errorf("%q is not a clipboard item found in this turn; find it with Clipboard().List first", clip(handle, 40))
		}
		item, current := history.GetVersion(clipboard.ItemVersion{ID: id, Version: version})
		if !current {
			return plan, fmt.Errorf("the clipboard item %s changed or left the history since this turn found it; find it again with Clipboard().List", handle)
		}
		plan.items = append(plan.items, item)
	}
	return plan, nil
}
