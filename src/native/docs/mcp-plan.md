# MCP support: tool servers for the built-in AI and extensions

Status: design only, revision 2 after review. Written against `685463bec`, PR #361 (AI tools on shared operations) and
PR #362 (desktop effect policy, private-data contract in `internal/ai/agent/private_data.go`). Goal: "make nvm
compatible with MCPs, let the AI configure them and so on". Released desktop `v2026.1202.3` must keep working.

## 0. Decisions

1. **Nevermind is an MCP client, in Go.** The app owns servers, credentials, grants and dispatch. The pi sidecar keeps
   pi's `mcp`, `codemode` and `tool-search` extensions off. The backend does not change; its tool guard stays.
2. **Capability: tool servers. Product name: "MCP Servers".** Package `internal/features/toolservers`, independent of
   `ai`, `ext`, `jobs` and `palette`; adapters are injected at the composition root.
3. **Config is `mcp.json` in the shared folder**, a supported subset of the common `mcpServers` shape.
4. **Official `github.com/modelcontextprotocol/go-sdk`, pinned**, with frame and pagination limits verified for that
   version. v1 transports: stdio and Streamable HTTP with static credentials. OAuth is the last PR.
5. **Every launch and credential destination is approved as an exact, host-prepared plan** and rechecked at dispatch.
6. **One host invocation policy** answers every MCP call: chat discovery calls, code mode, extensions and background.
   It applies #362's private-data contract.
7. **Chat sees a fixed pair of host tools** (`find_mcp_tools`, `call_mcp_tool`) over one immutable per-turn catalog.
   Direct exposure of MCP tools is a later, measured step.
8. **Secrets are entered only through a host-owned secret-entry action.** No literal secret is ever in AI arguments,
   extension payloads, drafts or errors.
9. **Strictly lazy start.** No warm-up job. Idle stop uses the existing scheduler.
10. **PRs form one usable vertical slice**: inert groundwork, then the built-in UI, then chat, then AI management, then
    extensions, then OAuth.

### Owner decisions (settled)

- AI `add`, `update` and `enable` need one approval per exact change; the server then stays enabled. Edits the user
  makes (palette or hand edit of `mcp.json`) need no prompt. Import shows what will activate before it saves.
- Per tool: the first interactive use of a specific tool asks. The question offers "Allow once", "Allow for this chat"
  (repeat at the scope shown) and "Always allow this tool". No server-wide grant. `readOnlyHint` and the other
  annotations are untrusted and never allow a call.
- Chat: the tool catalog is frozen per turn and refreshed on the next turn. Revocation applies at once, at dispatch.
- Background runs and extensions need an explicit persistent grant per caller and tool. Background never prompts.
- v1 is stdio plus Streamable HTTP with static credentials. The v1 remote journey is Linear with an API key.

## 1. Layers

Layers: `platform < store, logx, safego < design < search < features < backend < ai, ext < jobs ... < palette < cmd`.

| Piece | Layer | Where |
|---|---|---|
| Start a configured local program with an explicit environment and talk over its standard streams | platform | new port `platform.LocalPrograms` (real + fake) |
| Reach a tool server over HTTP with destination checks | platform | new port `platform.ToolServerHTTP` (real + fake) |
| Config, import, credential bindings, grants, generations, MCP client, invocation policy core | features | `internal/features/toolservers` |
| Chat host tools and the per-turn catalog adapter | ai | `internal/ai/tools/mcptools.go` |
| Code-mode gate rules for prepared management operations | ai | `internal/ai/codemode/toolserver_rules.go` |
| `toolServers` service, API types, secret-entry action | ext | `ext/protocol`, `ext/api/services_toolservers.go`, `ext/services/toolservers.go` |
| "MCP Servers" command | ext builtins | `ext/builtins/toolservers` |
| Idle sweep | jobs | host job on the existing scheduler |

`features/toolservers` defines the interfaces it needs (`Caller`, `Presence`, `PrivateSink`, `Asker`) and the root
wires `ai` and `ext` adapters into them. It imports only platform, store, logx, safego and the SDK.

## 2. Configuration

### 2.1 File

`mcp.json` in the shared folder, found with the same resolver as `extensions/` (`sharedDir()`), never a hard-coded
`~/.config` path. Written with the `internal/portable` pattern: reread the file, apply the change to that copy, write
atomically with mode 0600, keep unknown keys, never write over an invalid or newer file. `store.Commit` is not used for
it, because it does not detect external edits.

```json
{ "mcpServers": {
  "github": { "command": "npx", "args": ["-y", "@modelcontextprotocol/server-github@2.1.0"],
              "env": { "GITHUB_PERSONAL_ACCESS_TOKEN": "${secret:token}" } },
  "linear": { "type": "http", "url": "https://mcp.linear.app/mcp",
              "headers": { "Authorization": "Bearer ${secret:api-key}" } } } }
```

Supported subset per server: `command`, `args`, `env`, `cwd`, `type` (`stdio`, `http`; `streamable-http` reads as
`http`), `url`, `headers`, `disabled`, `timeout`. `sse` and unknown transports load as unavailable with a reason.
`alwaysAllow` is read only as a proposed grant (2.3). Every other key is kept on write and ignored.

### 2.2 Import contract

- Sources: Claude Desktop and Cursor (`mcpServers`), VS Code (`servers`), pasted JSON. Import never writes the source.
- A missing source file hides its import row. An invalid one shows its parse error and imports nothing.
- Keys are slugged to `^[a-z0-9-]{1,24}$`. A slug that collides with an existing server or another imported one gets
  `-2`, `-3`; the preview shows the final id.
- The preview lists, per server, exactly what will activate (the launch plan of 3.1), secret slots that need values,
  literal secrets that will move to the keychain, and proposed grants. Nothing activates until the user saves.
- Literal secret values found in the source (env names ending in `TOKEN`, `KEY`, `SECRET`, `PASSWORD`, and
  `Authorization` or `*-Key` headers) are written to the keychain as slots of that server and replaced by
  `${secret:<slot>}`. The literal never enters `mcp.json`, logs or the AI.

### 2.3 Credentials, environment bindings and grants

- `${secret:<slot>}` is scoped to its server. The keychain item is `Nevermind MCP / <server-id>/<slot>`, and the host
  stores its binding: server id plus the approved destination (launch fingerprint, or HTTP origin and path). A
  reference from another server, or a destination that changed, does not resolve; the server shows "Needs credential".
- `${env:NAME}` resolves only after the user binds `NAME` to that server in the palette ("Use NAME from my login
  environment"). Until then the server shows "Needs binding". The app's own environment is never a source.
- Grants (per tool, per caller) live in the app store, never in `mcp.json`. Each grant is bound to the launch
  fingerprint, the credential bindings and the tool definition fingerprint (name, description, input schema). A change
  of any of them drops the grant.

### 2.4 Redaction

Secret values, header values and env values are redacted from logs, diagnostics, journals, transcript rows, approval
text and extension payloads. Server stderr and server error messages are untrusted: they are scrubbed of resolved
secret values, capped, wrapped as untrusted text, and never used as approval wording.

## 3. Launch and network

### 3.1 Launch plan

A **launch plan** is the canonical, host-computed form of one server config:

- stdio: resolved absolute executable (found with the PATH resolution of `platform/real/commands.go`, not its
  environment merge), argv, working directory, env overrides (names and literal non-secret values), credential
  bindings (env name to slot).
- HTTP: full endpoint (scheme, host, port, path; query values redacted), header names and their credential bindings.

Its fingerprint is a hash of that form. Approvals, grants and credential bindings refer to it.

An unversioned package-manager command (`npx -y pkg`, `uvx pkg`, `bunx pkg`, `pipx run pkg`) runs whatever the
registry serves later. It is a **standing grant**: the approval question and the server row say so, and the palette
offers to pin the version it resolved.

### 3.2 `platform.LocalPrograms`

Starts one program with an **explicit** environment: the user's login `PATH`, `HOME`, locale variables, and the plan's
env. Nothing from the app's environment is inherited. It owns process groups (terminate, then kill), Windows `.cmd`
shim resolution, stdin and stdout pipes with a line-frame limit, and a 64 KiB stderr ring.

### 3.3 `platform.ToolServerHTTP`

Neither `HTTP` (backend, authenticated) nor `PublicHTTP` (refuses private destinations, no credentials) fits. The new
port is a separate client, never sharing the backend client's transport or headers:

- validates the destination at dial time: `https`, or `http` only to loopback; the resolved address class must match
  the approved one (a public host that resolves to a private or loopback address is refused);
- sends credential headers and the `Mcp-Session-Id` only to the approved endpoint origin and path;
- follows no redirects in v1;
- covers the POST of each message, the GET stream with reconnect (`Last-Event-ID`) and the session DELETE;
- limits each response body and each stream event before decoding.

### 3.4 Recheck at dispatch

Before each start, the host rereads `mcp.json`, recomputes the plan and its fingerprint, re-resolves the executable or
endpoint, and compares with what the grants and credential bindings name. A mismatch does not start the server. The
watcher's revision is only a hint for refreshing the UI.

## 4. Client and lifecycle

### 4.1 SDK and bounds

The go-sdk version is pinned in `go.mod`. The groundwork PR verifies, for that version: stdio frames are read through
the port's limited reader (4 MiB per message), HTTP bodies and events are capped by the port (4 MiB), `tools/list`
pagination stops at 10 pages or 512 tools per server, and decoding never starts on an oversized frame. Client
capabilities advertised: none (no sampling, roots or elicitation). Tool arguments are validated against the server's
**original** input schema with the SDK's JSON Schema validator; schemas over 64 KiB, deeper than 32, or with non-local
`$ref` make the tool unavailable with that reason.

### 4.2 Generations

Each start of a server is a **generation**, tied to one launch fingerprint.

- One shared startup per generation; concurrent first calls wait on it.
- Idle stop (10 min, estimate) only when queued plus active calls are zero, checked by an idle sweep on the existing
  job scheduler.
- Disable, remove or reconfigure first retires the generation: new calls are refused, in-flight calls are cancelled,
  and late results are dropped.
- Grants are revalidated at dispatch, and again after any approval wait.
- A crash ends the generation. The next call starts a new one, with backoff 1 s, 4 s, 16 s; after 3 failures in 10 min
  the server is "Failed" until the user tests or edits it.
- A call whose outcome is unknown (the transport broke after the request was sent) returns "outcome unknown" and is
  never replayed automatically.
- Timeouts: `initialize` 30 s, `tools/list` 15 s, a call 60 s (config `timeout`, at most 10 min), counting active time
  only. A stopped chat sends `notifications/cancelled`. At most 4 calls in flight per server.
- App quit retires every generation and terminates process groups.

## 5. One invocation policy

`toolservers.Invoke(ctx, caller, toolRef, arguments)` is the only way to call an MCP tool. The caller is host-derived
by the adapter, never declared by the payload: kind (interactive chat, code-mode program, extension, background run),
extension or job id, user presence (#362), and the turn's `PrivateData`.

| Caller | No grant | Grant exists |
|---|---|---|
| Interactive chat or its code-mode program | Ask (Allow once / for this chat / always for this tool) | Runs |
| Extension in a user-started run | Refused, with "Grant access in MCP Servers" | Runs |
| Background run (jobs, extension background, follow-ups) | Refused, never prompts | Runs |
| Any caller, turn already read private data | Ask every time with `PrivateTurnDisclosure`, even with a grant | Same: asks |
| Background, turn already read private data | Refused | Refused |

- MCP results are private data: the call marks `PrivateData`, and the result is live-only (`Event.Private`).
- An extension needs a user grant before the host lends it a configured server's identity and credentials at all;
  then a grant per tool.
- Results go inside the untrusted-content block of #362, capped at 16 KiB. `isError` is a failed call with the
  server's text, wrapped as untrusted.
- Per turn: at most 20 MCP calls; code mode also stays under its 50 service calls.

## 6. MCP in the chat

- The chat registers two fixed host tools, `find_mcp_tools {query}` and `call_mcp_tool {id, arguments}`. Their names
  and schemas never change, so the pi `sessionKeyOf` stays stable and no session rebuild happens.
- At turn start the adapter builds one **immutable catalog** from the cached tool lists of enabled, ready servers and
  shares it with the Go dispatcher. `find_mcp_tools` ranks it host-side and returns at most 8 tools with title, a
  sanitized and attributed description (`From MCP server "<name>":`, hidden characters removed, 1 KiB cap) and the
  original input schema. Each tool has a turn-bound id that is only valid in that turn.
- `call_mcp_tool` checks the id against the turn's catalog, then calls `Invoke`, which checks the live generation,
  fingerprints and grants. A revoked grant or a disabled server refuses at once.
- A server with no cached list is started by `find_mcp_tools` when the query names it or the catalog is empty (still
  lazy: started by use).
- **Later, measured:** direct exposure of chosen tools needs definition fingerprints in the session key, history
  replay in step with tool changes, and tests for a same-name schema change and for a follow-up turn after a change.
  Any schema rewriting it adds (wrapping a top-level union) must document and test its inverse in the dispatcher.

### 6.1 Pi and backend contract tests

Run against real pi outbound requests in the sidecar test harness, for each configured API: OpenAI Chat Completions,
OpenAI Responses, Anthropic Messages and Gemini. Each test checks the registration of both host tools as `function`
tools, a completed `tool_result` round trip, and admission of the request against the aggregate tool plus history
budget. A backend test pins that these bodies pass `containsUnpricedProviderTool` without new fields, so
`v2026.1202.3` and other released clients are unaffected.

## 7. The AI manages servers

Operations on the `toolServers` service, reached from code mode through the gate:

| Op | Class | Notes |
|---|---|---|
| `list`, `tools` | read | names, status, plan summary, slot names; no values |
| `add`, `update`, `enable` | setting, asks | prepared plan (below) |
| `disable` | write | transcript row; retires the generation |
| `remove` | destructive, asks | also deletes its keychain slots and grants |
| `test` | read | only for an enabled server with a valid approval; starts it and lists tools |
| `requestSecret` | write | shows the secret-entry action (8.2) in the chat; returns status only |

**Prepared approval.** The host canonicalizes the requested change against the current on-disk config and builds a
host-owned, single-use prepared change: the launch plan, its fingerprint, the base file hash and an expiry. The
question shows only host data: the resolved executable, argv, working directory, env overrides and credential
bindings, or the full redacted endpoint and header bindings, plus the standing-grant warning when it applies. On
"Allow", the change is consumed once; the host rereads the file, refuses if its hash moved or the executable resolves
differently, then writes. AI arguments may name secret slots but never carry values: a literal in a header or a
secret-looking env name is refused with "Ask the user with requestSecret".

## 8. What the user sees

### 8.1 "MCP Servers" built-in

- One row per server: name; subtitle = executable or host; accessories = status (Ready, Idle, Failed, Needs
  credential, Needs binding, Changed since approval, Disabled, Unavailable) and tool count. Cached state paints first
  and updates in place.
- When the list is the active result list and empty: "Add MCP server", "Paste config", and one "Import from <app>" row
  per detected source.
- Enter on a server opens its tools: title, description, annotations as plain badges, grant state.
- Cmd+K on a server: Enable or Disable, Test, Set credential (secret-entry action), Bind environment variable, Pin
  package version, Edit JSON (editor on that entry, validated on save), Show log (redacted, untrusted), Grants
  (nested list per caller and tool, with Revoke), Remove (confirmation row).
- Import and paste open the preview of 2.2 as rows, with one Save row.

### 8.2 Secret-entry action

`ctx.Input().Prompt` cannot collect secrets: its answers go to the extension's action handler. A new declarative
action kind, host-owned, names a server and a credential slot. The host shows a password prompt in the palette (no
history, learning or drafts), writes the keychain item with its binding, and returns only `set` or `cancelled` to the
caller. The built-in, code mode (`requestSecret`) and later user extensions use the same action. Its real
extension-child fixture lands in the same PR.

## 9. Extensions

User extensions get `ctx.ToolServers()` with `List`, `Tools` and `Call` in PR 5. Management stays with the built-in
and the AI. `Call` goes through `Invoke` with the extension as caller, so it needs the user's grant for that extension
and tool. A request-access action lets an extension ask the user to grant from a user-started run. The compact builder
reference includes only these three methods. MCP prompts as commands, resources as search provider items, elicitation,
sampling, and Nevermind as an MCP server are later plans.

## 10. Security summary

- Stdio servers run arbitrary programs as the user. Hand edits are the user's choice. Every AI change is an exact,
  single-use, host-prepared approval, rechecked before write and before each start.
- Credentials go only to the approved destination: scoped slots, dial-time checks, no redirects, explicit child env.
- Tool descriptions, results, stderr and server errors are untrusted. Annotations never allow a call.
- Payloads that cross process boundaries are plain JSON: ids, names, statuses, redacted fields; no handles, no secret
  values. New shapes get round-trip tests.

## 11. Pull requests, in order

CI runs for each: `go vet ./...`, `go test ./...` (layers test, size ratchet), `go generate ./...` with no diff,
`-race` on touched packages, `pnpm check:changed <base>`; sidecar tests where touched. Go is never run locally.
Deferred for all: packaged macOS and Windows checks with real `npx` servers and the keychain, and the live Linear
journey.

1. **Inert groundwork.** `LocalPrograms`, `ToolServerHTTP`, config read and portable write, import contract, launch
   plans and fingerprints, credential bindings, generations, pinned SDK with verified limits, a test-only echo server
   in `features/toolservers/testdata`. Nothing is wired into the app.
   Acceptance: tests for explicit env (no app env), dial-time refusal of rebinding, no redirect, headers only to the
   approved origin, session DELETE, frame limits before decode, pagination stop, slug collisions, invalid and missing
   sources, unknown keys kept, external edit between read and write, single shared startup, retire drops late
   results, no replay of unknown outcomes, fingerprint change drops grants.
2. **Host service and "MCP Servers".** `toolServers` service for the built-in, the built-in UI, secret-entry action,
   environment binding, grant management, import preview, idle sweep job. Fixture
   `ext/testdata/extensions/acme.toolservers` (real extension child): empty, populated, failed, needs credential,
   loading, tool list, grants, secret-entry action.
   Acceptance: goldens light and dark, 1x and 2x; palette tests for navigation, Cmd+K, shortcuts, dismissal and focus;
   secret value never reaches the handler, drafts or logs; fixture not packaged.
3. **Chat calls.** `Invoke` and its policy, the two host tools, per-turn catalog, private-data marking, pi and backend
   contract tests (6.1).
   Acceptance: the policy table of section 5 as tests, revocation mid-turn, stale turn id refused, re-check after an
   approval wait, per-turn call limit.
4. **AI management.** Code-mode gate rules with prepared single-use approvals, `requestSecret`, references and budgets.
   Acceptance: question text comes only from host data, moved file or executable refuses, a consumed approval cannot
   run twice, literal secrets in arguments are refused.
5. **Extension host point.** `List`, `Tools`, `Call`, request-access action, per-extension grants, fixture updates.
   Acceptance: no call without a grant, background never prompts, payload round-trip tests.
6. **OAuth for remote servers.** Authorization code with PKCE and `state`, a loopback redirect (fallback `nvm://`),
   issuer and resource binding of tokens to the approved endpoint, refresh serialized per server, tokens in the
   keychain, sign-out.
   Acceptance: tests against an `httptest` authorization server for mismatched state, wrong issuer, wrong resource,
   concurrent refresh, and revocation.

## 12. Open questions

1. Idle stop after 10 min, the 20 calls per turn, and 8 results per search are estimates; PR 3 measures them.
2. Should the system proxy apply to tool server HTTP, given that destination checks must then trust the proxy?
