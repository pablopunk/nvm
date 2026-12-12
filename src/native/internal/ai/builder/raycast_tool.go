package builder

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// Tool names the model calls to port a Raycast extension.
const (
	fetchRaycastToolName = "fetch_raycast_extension"
	readRaycastToolName  = "read_raycast_mapping"
)

// raycastFetchTimeout bounds one fetch: a handful of listings and up to forty small files.
const raycastFetchTimeout = 60 * time.Second

// raycastFetchMaxBytes bounds the text of one fetch result: the sources and README the caps allow, and the manifest facts.
const raycastFetchMaxBytes = 128 << 10

// raycastMapping is the guide from Raycast's API and npm packages to the Nevermind extension API.
//
//go:embed raycast_mapping.txt
var raycastMapping string

var fetchRaycastSchema = json.RawMessage(`{"type":"object","properties":{"source":{"type":"string","description":"Extension name, raycast.com store URL or raycast/extensions GitHub URL."}},"required":["source"],"additionalProperties":false}`)

type fetchRaycastArgs struct {
	Source string `json:"source"`
}

// WithRaycastSource gives the workshop the way fetch_raycast_extension reaches GitHub. Without it the tool says it is
// unavailable.
func (w *Workshop) WithRaycastSource(get HTTPGetter) *Workshop {
	w.raycast = get
	return w
}

// fetchRaycastTool reads a Raycast extension's manifest and sources from the public raycast/extensions repository. It
// only reads, and reads from one repository, so it asks nothing of the user.
func (w *Workshop) fetchRaycastTool() agent.Tool {
	return agent.Tool{
		Name:           fetchRaycastToolName,
		Description:    "Fetch a public Raycast extension to port it: package.json facts (license too), README and sources, size-bounded.",
		Label:          "Fetching the Raycast extension",
		Schema:         fetchRaycastSchema,
		Timeout:        raycastFetchTimeout,
		MaxOutputBytes: raycastFetchMaxBytes,
		Summarize: func(args json.RawMessage) string {
			var in fetchRaycastArgs
			_ = json.Unmarshal(args, &in)
			return in.Source
		},
		Run: func(ctx context.Context, args json.RawMessage) (agent.Result, error) {
			var in fetchRaycastArgs
			if err := json.Unmarshal(args, &in); err != nil {
				return agent.Result{}, err
			}
			if w.raycast == nil {
				return agent.Result{}, errors.New("fetching Raycast extensions is not available")
			}
			ref, err := ResolveRaycastRef(in.Source)
			if err != nil {
				return agent.Result{}, err
			}
			found, err := FetchRaycastExtension(ctx, w.raycast, ref)
			if err != nil {
				return agent.Result{}, err
			}
			return agent.Result{Text: renderRaycastExtension(found), Outcome: "Fetched " + found.Name}, nil
		},
	}
}

// renderRaycastExtension is the model's view of a fetch: the facts as JSON, then the README and each source file whole
// under its path. The name and URL are host-validated; everything read from GitHub, the facts included, sits in untrusted blocks, since a builder chat writes
// extensions in one shot; the headings and the paths' framing are host text.
func renderRaycastExtension(found RaycastExtension) string {
	facts := found
	facts.Files, facts.Readme = nil, ""
	factsJSON, _ := json.MarshalIndent(facts, "", "  ")
	var b strings.Builder
	b.WriteString("Raycast extension " + found.Name + ", from " + found.SourceURL + ". Credit its author in the port.\n\n")
	b.WriteString(agent.UntrustedContent("Manifest facts from package.json", string(factsJSON)))
	if found.Readme != "" {
		b.WriteString("\n" + agent.UntrustedContent("README.md", found.Readme))
	}
	for _, file := range found.Files {
		b.WriteString("\n" + agent.UntrustedContent("Source file (its path is the first line)", file.Path+"\n"+file.Content))
	}
	return b.String()
}

// readRaycastMappingTool reads the Raycast to Nevermind mapping guide, a page at a time.
func readRaycastMappingTool() agent.Tool {
	return agent.Tool{
		Name:        readRaycastToolName,
		Description: "Read one page of the Raycast to Nevermind API and npm mapping, with its gaps. Use it when porting.",
		Label:       "Reading the Raycast mapping",
		Schema:      readSchema,
		Run: func(_ context.Context, args json.RawMessage) (agent.Result, error) {
			var in readArgs
			if err := json.Unmarshal(args, &in); err != nil {
				return agent.Result{}, err
			}
			return apiPage(raycastMapping, in.Offset)
		},
	}
}

// PortRaycastPrompt is the first message of a builder chat that ports the Raycast extension source names: a name, a
// store URL or a repository URL. The instruction names the tools so the model follows the porting workflow.
func PortRaycastPrompt(source string) string {
	return "Port this Raycast extension to a Nevermind extension: " + strings.TrimSpace(source) +
		"\n\nFetch it with " + fetchRaycastToolName + ", read the whole " + readRaycastToolName + " guide, then write the extension. " +
		"Keep its commands and behavior, replace npm packages with the Nevermind API, and tell me what you could not port."
}
