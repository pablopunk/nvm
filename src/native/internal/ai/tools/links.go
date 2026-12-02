package tools

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// linkTools is the link tool over the shell port. It opens web addresses only. A web address can carry data out of
// the computer in its path or query, so the user allows each one.
type linkTools struct {
	deps Deps
}

func (l linkTools) open() agent.Tool {
	return agent.Tool{
		Name:                   "open_url",
		Description:            "Open a web address (http or https) in the default browser. The user must allow each one.",
		Label:                  "Opening a link",
		Schema:                 json.RawMessage(schemaRequiredString("url", 1, 2048)),
		Confirm:                true,
		DisclosesInPrivateTurn: true,
		Summarize: func(args json.RawMessage) string {
			var in linkArgs
			_ = json.Unmarshal(args, &in)
			return agent.VisiblePayload(in.URL)
		},
		Prepare: prepareLink,
		Run:     l.run,
	}
}

type linkArgs struct {
	URL string `json:"url"`
}

// prepareLink refuses an address open_url may not open before the user is asked, and names the address it opens for
// keying the user's refusal.
func prepareLink(_ context.Context, args json.RawMessage) (agent.Prepared, error) {
	var in linkArgs
	if err := decodeArgs(args, &in); err != nil {
		return agent.Prepared{}, err
	}
	target, err := webAddressTarget(in.URL)
	return agent.Prepared{Target: target}, err
}

func (l linkTools) run(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	var in linkArgs
	if err := decodeArgs(args, &in); err != nil {
		return agent.Result{}, err
	}
	parsed, err := openableWebAddress(in.URL)
	if err != nil {
		return agent.Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return agent.Result{}, err
	}
	if err := l.deps.Shell.OpenURL(in.URL); err != nil {
		return agent.Result{}, err
	}
	return agent.Result{Text: "Opened " + parsed.Host + " in the browser.", Outcome: "Opened " + parsed.Host}, nil
}
