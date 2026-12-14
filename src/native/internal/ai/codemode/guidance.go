package codemode

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/program"
)

// MaxGuidanceBytes bounds the text the model reads about run_program in every request: the contract and the generated
// api reference. The examples moved to the capability index, which the model fetches on demand, so the budget went down
// from 5613 bytes when they left and the approval rules moved to the conversation's prompt. The clipboard history service
// added 30: its accessor and the rule that its IDs are turn handles, less a shorter Tools rule. Its methods and types ride
// in the capability index, as the model needs them only for clipboard requests. The palette service added 41: its reach
// words, its accessor in the handles rule and its API's mention; its methods and types ride in the index too. Job.AlwaysOn
// added 14, so the model can see that the update check cannot be turned off before it asks the user. Apps and windows
// added 104: their reach words (23) and their accessors in the index pointer (81); their methods and types ride in
// the index. Widget show, hide and order added 143: the Extensions reach words, SetWidgets, OrderWidgets and the
// ExtensionRecord widget fields, so "reorder my widgets" reaches a program. JobTrigger's schedule time and days added 30. Telling the
// model to call the index first added 16, when the conversation's prompt stopped carrying that rule.
const MaxGuidanceBytes = 4480 + 30 + 41 + 14 + 104 + 143 + 30 + 16

// contract is the part of the guidance that is not the api: what a program is, what it can use, and how it ends.
const contract = `Runs a short Go program that reads or changes the user's Nevermind data: REACH. Use it for any request about them.

Send only the statements of func Main(ctx api.Context) (any, error): no package line, imports or func. ctx is the API. ` +
	`You may use these packages by name: PACKAGES. Nothing else exists: no os, network, goroutines, channels or generics. ` +
	`End with return value, nil or return nil, err. Its JSON comes back to you: return ids, counts and short excerpts, not every note. Printing is discarded. ` +
	`Limits: 8 KiB, 50 calls, 20 s of computing.

A call the user declines returns an error: stop and say so. ` +
	`Report what the result says the host did, not what you meant. Update returns true when the note changed since you read it, and then saves nothing. ` +
	`Find ids by title in Shortcuts().Bindable(), Jobs().List(), Extensions().List() and Preferences().List(words). ` +
	`Tools().Call(t.ExtensionID, t.Name, args) takes args as a map[string]any fitting t.InputSchema. ` +
	`ctx.Clipboard() ClipboardHistory List IDs and ctx.Palette() Palette Search refs are this turn's handles. ` +
	`Only the user enables an extension, in the review OpenReview shows. Shortcuts().Set takes the canonical form, such as Command+Alt+K; Preferences().Set takes a choice's value, or a bool, number or string. ` +
	`The interpreter cannot return a computed bool directly: write ok := a < b, then return ok, nil. ` +
	`Call CAPABILITIES first: it gives each method's class, an example and the APIs missing below, such as ctx.Desktop().Files() Files, ctx.Desktop().Apps() Apps and ctx.Desktop().WindowManagement() WindowManagement.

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
