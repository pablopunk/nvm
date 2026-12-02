package codemode

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/program"
)

// MaxGuidanceBytes bounds the text the model reads about run_program in every request: the contract and the generated
// api reference. The examples moved to the capability index, which the model fetches on demand, so the budget went down
// from 5613 bytes when they left and the approval rules moved to the conversation's prompt. The clipboard history service
// (its accessor, ClipboardHistory, ClipboardEntry, ClipboardQuery and the rule that IDs are turn handles) added 870: it
// replaces the clipboard extension's tools, so search, copy and delete run as host code in one turn.
const MaxGuidanceBytes = 4480 + 870

// contract is the part of the guidance that is not the api: what a program is, what it can use, and how it ends.
const contract = `Runs a short Go program that reads or changes the user's Nevermind data: REACH. Use it for any request about them.

Send only the statements of func Main(ctx api.Context) (any, error): no package line, imports or func. ctx is the API. ` +
	`You may use these packages by name: PACKAGES. Nothing else exists: no files, network, os, goroutines, channels or generics. ` +
	`End with return value, nil or return nil, err. The JSON of the value comes back to you, so return ids, counts and short excerpts, not every note. Printing is discarded. ` +
	`Limits: 8 KiB, 50 calls, 20 s of computing.

A call the user declines returns an error: stop and say so. ` +
	`The result lists what the host really did; report that, not what you meant to do. Update returns true when the note changed since you read it, and then saves nothing. ` +
	`Find ids by title in Shortcuts().Bindable(), Jobs().List(), Extensions().List() and Preferences().List(words). ` +
	`Tools().Call(t.ExtensionID, t.Name, args) takes args as a map[string]any fitting t.InputSchema. ` +
	`ctx.Clipboard() ClipboardHistory is the clipboard history; CAPABILITIES gives its API. Its List gives each item's ID as a handle that Copy and Remove take, in this turn only. ` +
	`Only the user enables an extension, in the review OpenReview shows. Shortcuts().Set takes the canonical form, such as Command+Alt+K; Preferences().Set takes a choice's value, or a bool, number or string. ` +
	`The interpreter cannot return a computed bool directly: write ok := a < b, then return ok, nil. ` +
	`CAPABILITIES gives each method's class and an example.

API:
`

// guidance is the description of run_program.
func guidance() string {
	return strings.NewReplacer("REACH", reachList(), "PACKAGES", packageList(), "CAPABILITIES", CapabilitiesToolName).Replace(contract) + apiSubset
}

func packageList() string {
	names := make([]string, 0, len(program.Packages))
	for _, importPath := range program.Packages {
		names = append(names, program.PackageName(importPath))
	}
	return strings.Join(names, ", ")
}
