# MCP support: tool servers for the built-in AI and extensions

Status: design only, nothing built. Written against `685463bec` (shortcut approvals) with open PRs #361 (AI app tools on
shared operations) and #362 (host-owned desktop effect policy) in mind. Owner goal: "make nvm compatible with MCPs, let
the AI configure them and so on".

## 0. Decisions in one screen

1. **Nevermind is an MCP client, in Go.** The app owns servers, secrets, approvals and the tool list. The pi sidecar
   keeps pi's own `mcp`, `codemode` and `tool-search` extensions disabled and gets MCP tools as ordinary host tools.
   The backend is unchanged: every MCP tool reaches the model as a plain `function` tool.
2. **Product name: "MCP servers"; capability name: tool servers.** The intent is "connect to a tool server the user
   chose". MCP is the mechanism. The feature package is `internal/features/toolservers`.
3. **Config: `~/.config/nevermind/mcp.json`, Claude Desktop and Cursor shape** (`{"mcpServers": {...}}`), so a pasted
   config works. Secrets are keychain references, never values in the file.
4. **Client library: the official `github.com/modelcontextprotocol/go-sdk` (v1.x, pinned).** No hand-rolled protocol.
5. **Transports: stdio and streamable HTTP in v1.** OAuth for remote servers is its own later PR; v1 remote servers
   use static headers whose values come from the keychain.
6. **Lifecycle: lazy start, cached tool lists, idle stop, bounded restarts.** Maintenance runs as a host job.
7. **Approvals: every MCP tool call asks, unless the user marked the tool "always allow".** Server hints such as
   `readOnlyHint` never skip a question on their own: the server is not trusted to describe itself.
8. **The AI configures servers through the shared operation path** (`toolServers` extension service, codemode gate
   rules), with the shortcut approval pattern: the host prepares the change, the question shows host data, the
   approved call carries the config revision.
9. **UI: one built-in "MCP Servers" command, list-first rows**, actions in Cmd+K, JSON in the editor. No settings window.
10. **v1 surfaces tools only.** Resources as provider items, prompts as commands, elicitation, and Nevermind as an MCP
    server are later phases.

## 1. Place in the layer stack

Layers: `platform < store, logx, safego < design < search < features < backend < ai, ext < jobs ... < palette < cmd`.

| Piece | Layer | Package | Why there |
|---|---|---|---|
| Start a local program and talk to it over its standard streams | platform | `platform.LocalPrograms` (new port, real + fake) | Process groups, the user's login-shell `PATH` (already read by `platform/real/commands.go`), Windows `.cmd` shims and kill semantics are OS behavior. The port is intent-named; nothing above it branches on the OS. |
| HTTP for remote servers | platform | existing HTTP port and `netpolicy` | Proxies and egress rules apply to MCP as to every other request. |
| Config, secrets references, server state, the MCP client, lifecycle | features | `internal/features/toolservers` | Both `ai` and `ext` need it and both sit above `features`, as `features/notes` serves both today. It imports platform, store, logx, safego. |
| MCP tools as agent tools, approval policy, tool budget | ai | `internal/ai/tools/mcptools.go` (+ `agent` untrusted block from #362) | Same place as the other conversation tools. |
| `toolServers` service, API types, gate rules | ext, ai | `ext/protocol`, `ext/api/services_toolservers.go`, `ext/services/toolservers.go`, `ai/codemode/toolserver_rules.go` | The shared operation path of #361 and the gate of the shortcut work. |
| Startup warm-up and idle stop | jobs | `jobs/hostjobs/toolservers.go` | Scheduled host work belongs to host jobs; the feature keeps the rules. |
| "MCP Servers" command | ext builtins | `ext/builtins/toolservers` | Built-ins dogfood the Extension API. |

No code goes into `internal/app` beyond composition-root wiring.

## 2. Configuration

### 2.1 File and shape

`~/.config/nevermind/mcp.json`, next to `extensions/`. A separate file, not a `config.json` section, so that users can
paste or copy a whole Claude Desktop or Cursor file and so that dotfile sync of `config.json` does not carry
machine-specific commands.

```json
{
  "mcpServers": {
    "github": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": { "GITHUB_PERSONAL_ACCESS_TOKEN": "${secret:github-token}" }
    },
    "linear": {
      "type": "http",
      "url": "https://mcp.linear.app/mcp",
      "headers": { "Authorization": "Bearer ${secret:linear-token}" },
      "disabled": true
    }
  }
}
```

- Accepted keys per server: `command`, `args`, `env`, `cwd`, `type` (`stdio` | `http`; `streamable-http` and `sse`
  read as `http`, with a note that legacy SSE servers are not supported in v1), `url`, `headers`, `disabled`,
  `alwaysAllow` (tool names, Cline's key), `timeout` (seconds per call). Unknown keys are kept on write.
- Import also reads VS Code's `{"servers": {...}}` shape. Import never rewrites the source file.
- The server key is the stable id. It must match `^[a-z0-9-]{1,24}$` after a lower-casing slug; import proposes a slug
  for keys that do not.
- `${secret:name}` resolves from the keychain (`platform.Keychain`, service `Nevermind MCP`, account `name`).
  `${env:NAME}` resolves from the user's login environment. Anything else is a literal.
- A literal value that looks like a secret (env names ending in `TOKEN`, `KEY`, `SECRET`, `PASSWORD`, or an
  `Authorization` header) is accepted, but the palette offers "Move to keychain", and every write path the AI uses
  stores it as a `${secret:…}` reference.

### 2.2 Writes and hand edits

- The host writes the file atomically (`store` commit helpers) and keeps a monotonically increasing revision in its
  own state document. Approved AI changes carry the revision they were planned against; a moved file refuses them.
- A file watcher reloads hand edits. A file that does not parse keeps the last good config live and shows one error
  row with the line and column. Nothing is overwritten while the file is invalid.
- Runtime state (status, cached tool lists, last error, per-tool "always allow" set by the palette) lives in the app
  store, not in `mcp.json`. `alwaysAllow` in the file is read as an initial value, so pasted Cline configs keep it.

### 2.3 Secrets and logs

- Values from `${secret:…}`, header values and every env value are redacted from logs, diagnostics, journals, crash
  reports, transcript rows and approval text. The list of resolved secret values is also used to scrub server stderr
  before it is kept.
- Extension and AI payloads carry env and header **names** and whether each is a secret reference, never values.
- Setting a secret is a palette password prompt (`ctx.input.prompt` password field). The AI can ask for a secret by
  name; it never sees or sends the value.

### 2.4 OAuth (deferred, PR 8)

Remote servers that answer 401 with MCP authorization metadata show a "Needs sign-in" row. PR 8 adds the
authorization-code flow with PKCE and dynamic client registration through the go-sdk auth client, a loopback redirect
(fallback: the `nevermind://` deep link), tokens and refresh tokens in the keychain, and a "Sign out" action. Until then
such servers work only with a static token header.

## 3. Client library and lifecycle

### 3.1 Library

Use `github.com/modelcontextprotocol/go-sdk` v1.x: it is the reference client, it follows the spec revisions, and it
has stdio, streamable HTTP, cancellation, `listChanged` notifications and an OAuth client. Hand-rolling JSON-RPC,
the session handshake, protocol-version negotiation and streamable HTTP resumption is more code than the feature.
Conditions before merge: `govulncheck` clean, the transitive dependency list reviewed in the PR, it builds with MyGo
on the three OSes. The stdio transport is the SDK's IO transport over the pipes `platform.LocalPrograms` opens, so
spawning stays behind the port and tests use the fake.

Client capabilities advertised in v1: none (no `sampling`, no `roots`, no `elicitation`). A server cannot spend the
user's AI credits or ask questions until a later phase decides how.

### 3.2 Lifecycle

| Event | Behavior |
|---|---|
| App start | Load config; show cached status and tool lists at once. The warm-up host job lists tools of enabled servers in the background, at most 2 at a time, after the palette's first paint. |
| Tool list needed (chat start, palette view) | Use the cached list; refresh in place. Never block a chat on a server start. |
| First call to a stopped server | Start it, `initialize` (30 s: `npx` may download), then call. |
| Idle 10 min (estimate) | Graceful stop. The idle sweep is the same host job. |
| Crash or transport error | Restart on the next call with backoff 1 s, 4 s, 16 s; after 3 failures in 10 min the server is `failed` until the user runs Test or edits it. |
| Disable, remove, config change | Stop the server, then apply. A changed server restarts lazily. |
| App quit | Close stdin, then terminate the process group after 2 s, then kill after 5 s. |

Timeouts: `tools/list` 15 s, each call 60 s (overridable by `timeout`, capped at 10 min), active time only (an approval
wait does not count, as in code mode). Calls are cancellable: a stopped chat sends `notifications/cancelled`.
At most 4 calls in flight per server. Child environment: the user's `PATH` and `HOME`, the locale, plus the server's
`env`. The app's own environment is not inherited. Stderr is kept as a 64 KiB redacted ring per server for the
"Show log" action and diagnostics.

## 4. MCP tools in the built-in AI

### 4.1 Path

`features/toolservers` lists tools → `ai/tools` builds one `agent.Tool` per MCP tool → the registry forwards them to
pi like any host tool → `tool_call` comes back to Go → policy, approval, call, result. The sidecar needs no MCP code.

The "allowlist change" is therefore small: `host.mjs` keeps `disabledBuiltinExtensions: ['codemode', 'mcp',
'tool-search']` (pi must never own MCP), and the Go-side tool names never use pi's `mcp__` discovery prefix. `sessionKeyOf`
already keys on tool names, so a changed MCP tool set rebuilds the pi session; PR 4 must prove that a rebuild keeps the
chat's context (history is resent) or freeze the MCP tool set per chat until the next one. Preferred: freeze per chat,
and say "New MCP tools are available in a new chat" when the set changed.

### 4.2 Naming

`mcp_<server>_<tool>`, where `<server>` is the slug (no underscore) and `<tool>` is the MCP name with characters outside
`[A-Za-z0-9_-]` replaced by `_`. Longer than 64 characters: truncate and add `_` plus 6 hex characters of a hash. The
registry keeps the map from model name to (server id, MCP name); collisions refuse the later tool and report it on the
server row. Built-in tool names never start with `mcp_`, so a server cannot shadow `read_file` or `run_program`.

### 4.3 Schema and text

- `inputSchema` becomes `agent.Tool.Schema`: force `type: object`; drop `$schema`, `$id`, `$comment`; inline local
  `$ref`/`$defs` up to depth 8; set `additionalProperties: false` only when the server set no value; reject top-level
  `oneOf`/`anyOf` by wrapping in an object with one property. A schema still over 8 KiB, or one that does not normalize,
  keeps the tool out of direct exposure (it remains reachable through discovery, 4.4).
- Description: hidden and control characters removed (`VisiblePayload`), capped at 1 KiB, prefixed with
  `From MCP server "<name>":`. The transcript label is the tool's `title`, else its name.
- Result: `text` content joined; `structuredContent` as compact JSON; images and audio as a one-line placeholder in v1;
  resource links as their URI. The whole result goes inside the untrusted-content block of #362 and is capped at
  16 KiB. `isError: true` becomes a failed call with the server's text.

### 4.4 Tool budget

Direct exposure costs tokens on every turn and degrades tool choice. Rule:

- If the enabled servers' tools total at most 24 and their schemas at most 24 KiB (estimates, measured in PR 4), all
  are direct.
- Otherwise the turn gets two host tools instead: `find_mcp_tools {query}` (host-side ranking over names, titles and
  descriptions, top 8 with schemas) and `call_mcp_tool {name, arguments}`. Tools the user pinned on the server row
  ("Keep in every chat") stay direct within the budget.
- Code mode programs reach every tool through `ctx.ToolServers().Call(...)` (section 5) under the same approval policy.

Both host tools are plain `function` tools, so the backend accepts them as it accepts `run_program`.

### 4.5 Approval policy

| Tool state | Interactive chat (user presence, #362) | Background (jobs, extension chats, follow-ups) |
|---|---|---|
| Default | Ask every call. The question shows server, tool title and the arguments as the host formats them (keys and clipped values, secrets masked). | Refused. |
| `readOnlyHint: true` from the server | Ask once per server per chat, like `ClassSensitiveRead`. | Refused. |
| User marked "Always allow" (row action or "Allow and don't ask again" in the question) | Runs; transcript row shown. | Runs. |
| Server disabled, failed or removed during the chat | Failed call with the reason. | Same. |

`destructiveHint` and `openWorldHint` only change the question's wording. "Always allow" is per tool, stored by the
host, and is cleared when the server's command, URL or the tool's schema changes.

## 5. The AI configures servers

### 5.1 Operations

New service `toolServers` on the extension services (`services.Handler.Serve`), so the palette built-in, user
extensions and code mode programs share one implementation, as `desktop.apps` does in #361.

| Op | Args | Reply | Code mode class |
|---|---|---|---|
| `list` | — | servers: id, name, transport, command or URL host, env/header names, status, tool count, last error | read |
| `tools` | `id` | tools: name, title, description, hints, always-allow | read |
| `add` | id, stdio or http spec, secret names | prepared plan, then the server | setting (asks) |
| `update` | id, patch | prepared plan, then the server | setting (asks) |
| `remove` | id | — | destructive (asks) |
| `enable` / `disable` | id | status | setting (asks) / write |
| `test` | id | started, protocol version, tool count, first error line | external (asks once per server per run) |
| `requestSecret` | id, name | whether the user set it | write (opens the password prompt; the value never returns) |
| `call` | id, tool, arguments | result text | policy of 4.5 |

The `add`/`update`/`enable` rules use `prepare` like `prepareShortcutChange`: the host canonicalizes the spec, resolves
the command against the user's `PATH`, and the question shows exactly what will run: `Run "npx -y
@modelcontextprotocol/server-github" with GITHUB_PERSONAL_ACCESS_TOKEN from the keychain`, or `Connect to
mcp.linear.app`. The approved call carries the config revision; a file that moved meanwhile refuses it. A model cannot
dress up the question: the text comes from the prepared spec, never from the model's words.

Why ask on add when AI-built extensions auto-enable: an MCP server is a third-party program fetched at run time
(`npx -y …`), not code the AI wrote and the user can read, and it changes global state for every chat. This follows the
"global state uses approval" rule. Open question 1.

### 5.2 API

`ext/api/services_toolservers.go`: `ctx.ToolServers()` with `List`, `Tools`, `Add`, `Update`, `Remove`, `SetEnabled`,
`Test`, `RequestSecret`, `Call`. Doc comments are the reference (the builder and code-mode references are generated
from them). The compact builder reference has a byte ratchet: include only `List`, `Tools` and `Call` in it, as #362
left `ForceQuittable` out, and give code mode the full set. Declared capability: `toolServers` (review metadata, per
`docs/extension-trust-model.md`).

### 5.3 What the user sees

Root command **MCP Servers** (built-in `toolservers`):

- Rows: one per server. Title = name; subtitle = command or host; accessories = status (Running, Idle, Failed, Needs
  secret, Disabled) and tool count. Cached state paints first and updates in place. No empty state unless the list is
  the active result list; then rows "Add MCP server", "Paste config", and one "Import from <app>" row per detected
  Claude Desktop, Cursor or VS Code config.
- Enter on a server opens its tools (nested list): title, description, hint badges, "Always allow" and "Keep in every
  chat" as toggle actions.
- Cmd+K on a server: Enable/Disable, Test, Set secret, Move literal secrets to keychain, Edit JSON (editor on this
  server's entry; validation on save), Show log, Remove (confirmation row).
- "Add MCP server": `ctx.input.prompt` for a command line or URL, then rows to pick a transport-specific follow-up
  (name, secrets). "Paste config" opens the editor with the clipboard text if it parses.
- In a chat: approval rows as for shortcuts; "Add the GitHub MCP server" works end to end through `run_program` (or a
  later direct tool) and the row shows the prepared plan.

Shortcut labels go through `shortcutLabel`; colors and radii through `internal/design`. Command-K open and dismiss
keep focus rules from AGENTS.md.

## 6. Extensions and palette surfaces

- **v1:** extensions get `ctx.ToolServers()` (5.2). Extensions are trusted code, so `Call` from an extension runs
  without a question, but it is refused in background runs for tools that are not "always allow", so a job cannot
  silently act through a server the user approved only for chats. The `toolServers` capability makes this visible in
  extension review.
- **Later (phase 2):** MCP **prompts** become commands ("<server>: <prompt>"), arguments through `ctx.input.prompt`,
  output into a new chat. MCP **resources** become a search provider of items (open, copy, attach to chat). Commands
  and provider items stay separate so search does not show duplicates.
- **Later (phase 3):** elicitation as palette prompts; sampling only with a per-server credit decision; Nevermind as an
  MCP **server** (notes, commands, apps to Claude Code or Cursor) through the single-owner local API with an `mcp` role
  (`docs/mygo-practices.md` A8). That is its own plan.

## 7. Security and trust

- **Stdio servers run arbitrary programs as the user.** Same boundary as extensions: a hand-edited `mcp.json` is the
  user's choice; an AI-initiated add, update or enable always asks and shows the exact command. No sandbox is claimed.
- **Tool poisoning and prompt injection.** Descriptions are sanitized and attributed; results go into the untrusted
  block; names are prefixed so a server cannot shadow built-in tools; "always allow" resets when the schema or command
  changes; server hints never remove a question.
- **Secrets.** Keychain only for values the AI or palette writes; redaction everywhere (2.3); minimal child
  environment; the app's backend token is never passed to a server.
- **Process-boundary payloads.** Every `toolServers` reply is plain JSON with names, ids and redacted fields, no
  handles, no functions, no secret values; servers are addressed by opaque id. Tool arguments from the model are
  validated against the normalized schema before the call. New payload shapes get round-trip tests in
  `ext/api/roundtrip_test.go` style.
- **Network.** Remote servers go through the platform HTTP port and egress policy; only `https`, or `http` to loopback.
- **Bounds.** Per-call timeout, in-flight limit, result cap, stderr ring, restart budget (3.2).
- **Backend compatibility.** No backend change. A contract test pins that a turn with MCP tools sends only
  `type: "function"` tools and no `mcp_servers` key, so `containsUnpricedProviderTool` keeps passing and released
  clients are not affected.

## 8. Pull requests, in order

Each PR runs, in CI: `go vet ./...`, `go test ./...` (layers test and size ratchet included), `go generate ./...` with no
diff, `-race` on the touched packages, and `mise exec -- pnpm check:changed <base>`. Go is never run locally.

1. **Local programs port.** `platform.LocalPrograms` (start with argv, cwd, env; stdin/stdout pipes; stderr ring;
   process-group terminate and kill; user `PATH`; Windows shim resolution) and its fake.
   Acceptance: tests for env isolation (no app env), `PATH` merge, terminate-then-kill, a missing command error, Windows
   `.cmd` resolution by table test.
2. **Config.** `features/toolservers` config: parse/validate/write `mcp.json`, Claude/Cursor/VS Code import, slugging,
   `${secret:}`/`${env:}` resolution, redaction helper, revision, watcher reload.
   Acceptance: golden configs from the three apps, unknown keys kept, invalid file keeps last good config, redaction
   test proving no secret value appears in `String()`, errors or logs.
3. **Client and lifecycle.** go-sdk dependency; manager: lazy start, initialize, tools cache in store, call with
   timeouts and cancellation, idle stop, restart backoff, quit. A stdio test server under
   `internal/features/toolservers/testdata/echoserver` (test-only, never packaged) and the SDK in-memory transport.
   Acceptance: `govulncheck` clean; tests for lazy start, crash restart budget, cancel mid-call, `listChanged` refresh,
   HTTP server via `httptest`, quit kills the process group.
4. **Tools in the AI.** `ai/tools/mcptools.go`: naming, schema normalizer, result conversion, untrusted wrapping,
   approval policy, budget and the `find_mcp_tools`/`call_mcp_tool` pair, per-chat freeze; sidecar session key check.
   Acceptance: schema corpus test (real server schemas in testdata), 64-char names and collisions, approval matrix of
   4.5 including background refusal, a backend-body contract test (function tools only, no `mcp_servers`), a pi engine
   test that a tool call round-trips to a fake server.
5. **Shared operations and AI configuration.** `toolServers` protocol service, API, services handler, codemode gate
   rules with `prepare` and revision, `requestSecret` prompt, generated references and budgets.
   Acceptance: gate tests mirroring `shortcuts_test.go` (prepared question text from host data, moved revision refused,
   decline does not write), payload round-trip tests with no secret values, reference budget test.
6. **"MCP Servers" built-in.** List-first rows, nested tools, actions, editor, import rows. Dev fixture: extension
   `internal/ext/testdata/extensions/acme.toolservers` exercising empty, populated, failed, needs-secret, testing
   (loading) and tool-list states plus a form-free add through `ctx.input.prompt`, against the echo test server.
   Acceptance: goldens light and dark, 1x and 2x, for each state; palette tests for navigation, Cmd+K actions,
   shortcuts and dismissal; the fixture is not registered in packaged builds.
7. **Host job and diagnostics.** `hostjobs/toolservers.go`: warm-up after first paint, idle sweep; diagnostics rows
   (status, redacted last error). Acceptance: scheduler tests with the fake clock; no start before first paint.
8. **OAuth for remote servers** (2.4). Acceptance: flow test against an `httptest` authorization server, tokens only in
   the keychain fake, refresh on 401, sign-out removes tokens.
9. **Phase 2 and later** (section 6), each with its own plan section and fixture.

Deferred validation for every PR: packaged-app checks on macOS and Windows (real `npx` servers, keychain prompts) and a
live remote server; record them as outstanding in each handoff.

## 9. Open questions for the owner

1. AI `add`/`update`/`enable` ask every time (this plan) rather than auto-enable like AI-built extensions. Confirm.
2. Default for `readOnlyHint` tools: ask once per server per chat (this plan), or ask every call?
3. Budget numbers (24 tools, 24 KiB) and whether the discovery pair is acceptable in v1, or v1 caps direct tools only.
4. Separate `mcp.json` (this plan) vs a section in the synced `config.json`.
5. Freeze the MCP tool set per chat (this plan) vs rebuild the pi session mid-chat.
6. Should extension `Call` in background runs require "always allow" (this plan), given the trusted-extension model?
7. Is OAuth (PR 8) needed for the first release, given that popular remote servers (Linear, Notion, GitHub) prefer it?
