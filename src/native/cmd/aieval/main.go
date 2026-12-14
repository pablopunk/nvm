// Command aieval is a native-loop eval: it sends a fixed set of requests through the app's own agent loop with the
// conversation's prompt and tools, on the Fast and Smart tiers of the signed-in account the token belongs to, and
// records which tools each reply called and whether its programs pass source validation. The Pi engine is not covered.
// Programs for stateful workflows run over isolated fixtures, and the other cases record tool choices. Replies are billed to
// the account. It is opt-in: locally through scripts/ai-eval.sh, in CI through the AI eval workflow.
//
//	aieval -bill-my-account -token-file ~/token [-tiers fast,smart] [-out results.json]
//	aieval -bill-my-account -token-file ~/token -conversation [-engines native,pi] [-pi-node node] [-pi-script host.mjs]
//
// -conversation runs whole turns through the chat service instead: the model calls a tool over fake sources, the
// question is allowed, the tool runs, and the reply must use what it returned.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/child"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

func main() {
	// The builder eval's extension manager runs extensions in child processes of this binary.
	if code, handled := child.Main(os.Args); handled {
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

type options struct {
	billMyAccount bool
	tokenFile     string
	baseURL       string
	version       string
	tiers         []chat.Tier
	out           string
	// conversation runs the conversation eval: whole turns through the chat service, tools run and approved.
	conversation bool
	engines      []string
	piNode       string
	piScript     string
	repeat       int
	// builder runs the builder eval: extension requests through a builder chat, the real checker and install.
	builder bool
	// outDir is where the builder eval writes each extension and its result.
	outDir string
	// cases limits the builder eval to these case ids.
	cases []string
	// judge is a builder eval folder whose extensions the decision model judges.
	judge string
	task  string
}

func parseOptions(args []string, getenv func(string) string, stderr io.Writer) (options, error) {
	flags := flag.NewFlagSet("aieval", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var opts options
	var tiers string
	flags.BoolVar(&opts.billMyAccount, "bill-my-account", false, "required: the replies are billed to the token's account")
	flags.StringVar(&opts.tokenFile, "token-file", "", "file holding a Nevermind API token of the signed-in account (required)")
	flags.StringVar(&opts.baseURL, "base-url", "", "backend origin; empty is production, http://127.0.0.1:<port> a local development backend")
	flags.StringVar(&opts.version, "client-version", "2026.1121.1", "desktop version the backend sees; it refuses versions it no longer supports")
	flags.StringVar(&tiers, "tiers", string(chat.TierFast)+","+string(chat.TierSmart), "comma-separated tiers to evaluate")
	flags.StringVar(&opts.out, "out", "", "file to write the JSON results to; empty writes none")
	var engines string
	flags.BoolVar(&opts.conversation, "conversation", false, "run whole turns through the chat service: the model calls a tool, it runs, the reply must use it")
	flags.StringVar(&engines, "engines", "native", "comma-separated engines of the conversation eval: native, pi")
	flags.StringVar(&opts.piNode, "pi-node", "node", "Node binary the pi engine runs on")
	flags.IntVar(&opts.repeat, "repeat", 1, "how many times the conversation eval sends each case, as a provider can fail now and then")
	flags.StringVar(&opts.piScript, "pi-script", "sidecar/pi-host/host.mjs", "the pi host script, with its node_modules installed")
	var cases string
	flags.BoolVar(&opts.builder, "builder", false, "run the builder eval: extension requests through a builder chat, checked, installed and run")
	flags.StringVar(&opts.outDir, "out-dir", "", "folder the builder eval writes each extension and its result to")
	flags.StringVar(&opts.judge, "judge", "", "builder eval folder whose extensions the decision model judges, from their source and pictures")
	flags.StringVar(&opts.task, "task", "", "run a multi-turn builder task and score its observable requirements")
	flags.StringVar(&cases, "cases", "", "comma-separated builder case ids; empty runs every case")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if !opts.billMyAccount || opts.tokenFile == "" {
		return opts, errors.New("usage: aieval -bill-my-account -token-file FILE [-tiers fast,smart] [-out FILE]")
	}
	if opts.task != "" {
		if _, ok := builderTaskByID(opts.task); !ok {
			return opts, fmt.Errorf("unknown builder task %q", opts.task)
		}
		if opts.outDir == "" || opts.builder || opts.conversation || opts.judge != "" {
			return opts, errors.New("-task requires -out-dir and its own eval mode")
		}
	}
	for _, tier := range strings.Split(tiers, ",") {
		opts.tiers = append(opts.tiers, chat.Tier(strings.TrimSpace(tier)))
	}
	for _, id := range strings.Split(cases, ",") {
		if id = strings.TrimSpace(id); id != "" {
			if _, ok := builderCaseByID(id); !ok {
				return opts, fmt.Errorf("unknown builder case %q", id)
			}
			opts.cases = append(opts.cases, id)
		}
	}
	for _, engine := range strings.Split(engines, ",") {
		opts.engines = append(opts.engines, strings.TrimSpace(engine))
	}
	return opts, nil
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args, getenv, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	roles := &roleRecorder{inner: real.NewPorts().HTTP}
	client, err := newClient(opts, roles)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if opts.task != "" {
		if err := runBuilderTask(opts, client, stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if opts.judge != "" {
		if !runJudge(client, opts.judge, stdout) {
			return 1
		}
		return 0
	}
	if opts.builder {
		if !runBuilder(opts, client, stdout) {
			return 1
		}
		return 0
	}
	if opts.conversation {
		if !runConversations(opts, client, roles, stdout) {
			return 1
		}
		return 0
	}
	fmt.Fprintln(stdout, nativeLoopLabel)
	var results []promptResult
	routes := make(map[chat.Tier]evalRoute, len(opts.tiers))
	for _, tier := range opts.tiers {
		if descriptor, err := client.ActiveModel(context.Background(), backend.ActiveModelQuery{Role: string(tier)}); err == nil {
			routes[tier] = evalRoute{Model: descriptor.ID, Thinking: descriptor.ThinkingLevel}
			fmt.Fprintf(stdout, "%s route: %s (%s)\n", tier, descriptor.ID, descriptor.ThinkingLevel)
		}
		for _, prompt := range evalPrompts {
			result := evaluate(client, tier, prompt)
			results = append(results, result)
			printResult(stdout, result)
		}
	}
	printSummary(stdout, results)
	if opts.out != "" {
		if err := writeResults(opts.out, report{Evaluation: nativeLoopLabel, Results: results, Routes: routes}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	return 0
}

// nativeLoopLabel names what the eval covers, at the top of its output and its report.
const nativeLoopLabel = "native-loop eval: the app's own agent loop and conversation tools; the Pi engine is not covered"

// report is the JSON the eval writes.
type report struct {
	Evaluation string                  `json:"evaluation"`
	Results    []promptResult          `json:"results"`
	Routes     map[chat.Tier]evalRoute `json:"routes,omitempty"`
}

type evalRoute struct {
	Model    string `json:"model"`
	Thinking string `json:"thinking,omitempty"`
}

// promptResult is what one request did on one tier.
type promptResult struct {
	Tier     string         `json:"tier"`
	Prompt   string         `json:"prompt"`
	Want     string         `json:"want"`
	Calls    []recordedCall `json:"calls"`
	Reply    string         `json:"reply"`
	Failure  *evalFailure   `json:"failure,omitempty"`
	Unmet    string         `json:"unmet,omitempty"`
	Seconds  float64        `json:"seconds"`
	Succeeds bool           `json:"succeeds"`
}

// evaluate sends one request through the agent loop with the conversation's real prompt and tools under the dry-run
// policy, records every call the model attempted, and judges the reply.
func evaluate(client *backend.Client, tier chat.Tier, prompt evalPrompt) promptResult {
	route := chat.NewRoute(func() *backend.Client { return client }, tier)
	return evaluateModel(route.Model(), tier, prompt)
}

func evaluateModel(model agent.Model, tier chat.Tier, prompt evalPrompt) promptResult {
	result := promptResult{Tier: string(tier), Prompt: prompt.text, Want: wantOf(prompt)}
	registry, checkEffect, closeFixture, err := workflowTools(prompt.effect)
	if err != nil {
		result.Failure = &evalFailure{Kind: "setup"}
		result.Unmet = err.Error()
		return result
	}
	defer closeFixture()
	policy := &dryRunPolicy{effect: prompt.effect}
	started := time.Now()
	history := []backend.Message{
		{Role: backend.RoleSystem, Content: backend.TextContent(chat.ConversationSystemPrompt)},
		{Role: backend.RoleUser, Content: backend.TextContent(prompt.text)},
	}
	turn := agent.Start(context.Background(), agent.Setup{Model: model, Tools: registry, Policy: policy, Clock: real.NewPorts().Clock}, history)
	reply, attempts, failure := drain(turn, policy)
	result.Reply, result.Failure = reply, failure
	result.Seconds = time.Since(started).Seconds()
	result.Calls = policy.recordAttempts(attempts)
	if checkEffect != nil {
		result.Unmet = checkEffect()
		result.Succeeds = failure == nil && result.Unmet == ""
	} else {
		result.Succeeds = failure == nil && judge(prompt, result.Calls, result.Reply)
	}
	return result
}

// drain reads a turn to its end and returns the reply text, every call the model attempted, and the failure, if any.
// Only operations over fixture data may receive approval.
func drain(turn *agent.Turn, policy *dryRunPolicy) (reply string, attempts []backend.ToolCall, failure *evalFailure) {
	var text strings.Builder
	for event := range turn.Events() {
		switch event.Kind {
		case agent.EventDelta:
			text.WriteString(event.Text)
		case agent.EventCalls:
			attempts = append(attempts, event.Calls...)
		case agent.EventApproval:
			name := event.Call.Name
			if event.Call.ParentID != "" {
				name = codemode.ToolName
			}
			turn.Decide(event.Call.ID, policy.allowsFixtureTool(name))
		case agent.EventError:
			failure = failureOf(event.Err)
		case agent.EventAborted:
			failure = &evalFailure{Kind: "aborted"}
		}
	}
	return text.String(), attempts, failure
}

func newClient(opts options, transport platform.HTTP) (*backend.Client, error) {
	raw, err := os.ReadFile(opts.tokenFile)
	if err != nil {
		return nil, fmt.Errorf("read the token: %w", err)
	}
	ports := real.NewPorts()
	logDir, err := os.MkdirTemp("", "aieval-logs")
	if err != nil {
		return nil, err
	}
	logger, err := logx.New(ports.FS, ports.Clock, logDir, logx.Options{})
	if err != nil {
		return nil, err
	}
	env, err := evalEnvironment(opts.baseURL)
	if err != nil {
		return nil, err
	}
	return backend.New(transport, logger, env, staticToken(strings.TrimSpace(string(raw))), backend.WithClock(ports.Clock), backend.WithClientVersion(opts.version))
}

// evalEnvironment is production unless the origin is a loopback development backend, which a model sweep runs against.
func evalEnvironment(baseURL string) (backend.Environment, error) {
	if strings.HasPrefix(baseURL, "http://") {
		return backend.NewEnvironment(backend.EnvironmentDevelopment, baseURL, false)
	}
	return backend.Environment{Kind: backend.EnvironmentProduction, BaseURL: baseURL}, nil
}

type staticToken string

func (t staticToken) Get() (string, error) { return string(t), nil }

func printResult(w io.Writer, result promptResult) {
	verdict := "FAIL"
	if result.Succeeds {
		verdict = "ok  "
	}
	var names []string
	for _, call := range result.Calls {
		name := call.Tool
		switch {
		case !call.ReachedPolicy:
			name += "(rejected before the policy)"
		case call.Tool == codemode.ToolName && !call.SourceValid:
			name += "(source invalid)"
		}
		names = append(names, name)
	}
	fmt.Fprintf(w, "%s %-5s %5.1fs %-60.60s calls: %s %s %s\n", verdict, result.Tier, result.Seconds, result.Prompt,
		strings.Join(names, ", "), result.Failure.String(), result.Unmet)
}

func printSummary(w io.Writer, results []promptResult) {
	passed := map[string]int{}
	total := map[string]int{}
	for _, result := range results {
		total[result.Tier]++
		if result.Succeeds {
			passed[result.Tier]++
		}
	}
	for tier, count := range total {
		fmt.Fprintf(w, "%s: %d of %d succeeded\n", tier, passed[tier], count)
	}
}

func writeResults(path string, results report) error {
	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
