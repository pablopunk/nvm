# MCP support: tool servers for the built-in AI and extensions

Status: design only, revision 3 after review. Written against `685463bec`, PR #361 (AI tools on shared operations) and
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
5. **A durable launch approval is required before every start** (discovery, Test, restart). It binds the resolved
   executable identity or the exact HTTP request target. Credentials are bound to it separately.
6. **One host invocation policy** answers every MCP call: chat discovery calls, code mode, extensions and background.
   It applies #362's private-data contract.
7. **Chat sees three fixed host tools** (`find_mcp_tools`, `get_mcp_tool_schema`, `call_mcp_tool`) over one
   per-turn catalog of immutable per-server snapshots.
   Direct exposure of MCP tools is a later, measured step.
8. **Direct connections only in v1** (no system proxy), so the host validates the real socket destination.
   **Secrets are entered only through a host-owned secret-entry action.** No literal secret is ever in AI arguments,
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
- Direct connections, no system proxy. Limits: idle stop after 10 min, 20 dispatch attempts per turn, at most 8
  search results within a byte cap (6.2).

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
`~/.config` path. Writes extend the `internal/portable` pattern (`portable/store.go` `Update`): read the file and note
its **target identity** (the resolved path behind any symbolic link, plus device and inode or file ID) and content
hash; apply the change to that copy; stage the new file next to the target; right before the rename, recheck that the
link still resolves to the same target and that the target's identity and hash are unchanged; otherwise discard the
stage and report a conflict ("mcp.json changed while saving", with Reload and Retry). Mode 0600, unknown keys kept,
never write over an invalid or newer file. `store.Commit` is not used, because it does not detect external edits.
Documented remaining race: an editor that does not cooperate can still write between the last recheck and the rename;
the next read then shows its content, and the watcher reloads it.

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

Three separate host records, all in the app store, never in `mcp.json`:

- **Launch approval** (3.1): the approved launch fingerprint of a server. It is independent of credentials and grants.
- **Credential bindings:** a `${secret:<slot>}` or `${env:NAME}` reference, bound to one server, one launch
  fingerprint and one exact **sink**: the env variable name for stdio, or the header name for HTTP. The keychain item
  is `Nevermind MCP / <server-id>/<slot>`. `${env:NAME}` resolves only after the user binds `NAME` in the palette; the
  app's own environment is never a source. A reference from another server, another sink or another fingerprint does
  not resolve: the server shows "Needs credential" or "Needs binding".
- **Grants** (per tool, per caller): bound to the launch fingerprint, the credential bindings and the tool definition
  fingerprint (name, description, input schema). A change of any of them drops the grant.

A hand edit authorizes the config change (owner decision): a server added by hand is accepted on first sight, and an
edit of an approved server is accepted while it keeps the approved program identity (3.1). It does not carry existing
credentials over: lending a stored secret or an env binding to the changed plan needs a fresh
binding from the user (one Cmd+K action "Use existing credential" per slot). When the user submits a secret, the host
recomputes the plan and refuses if the server's target or sink changed since the prompt opened.

### 2.4 Redaction

Secret values, header values and env values are redacted from logs, diagnostics, journals, transcript rows, approval
text and extension payloads. Server stderr and server error messages are untrusted: they are scrubbed of resolved
secret values, capped, wrapped as untrusted text, and never used as approval wording.

## 3. Launch and network

### 3.1 Launch plan and launch approval

A **launch plan** is the canonical, host-computed form of one server config:

- stdio: the resolved executable and its **identity** (absolute path after symlinks, device and inode or file ID,
  size, modification time and a SHA-256 of the file; for a Windows `.cmd` or `.bat` shim, the shim file's identity and
  the interpreter's), argv, working directory, env overrides (names and literal non-secret values), credential sinks.
  The PATH lookup reuses `platform/real/commands.go`; its environment merge does not.
- HTTP: the exact canonical request target (3.3) and the header sinks.

Its **launch fingerprint** is a hash of that form. A launch approval has two parts: the **program identity** (the
resolved executable with its file identity, bytes and interpreters, or the exact request target) and the **accepted
config** (the whole fingerprint). A server starts only when its current fingerprint is the accepted one with the
approved identity.

- A server id with no record is accepted as written when it is first seen, identity included: the user wrote it in
  `mcp.json`, and hand edits need no prompt (owner decision).
- After that, the identity changes only through an explicit user approval that names the plan the user saw: Approve in
  the palette, Save of an import preview, or a prepared AI change the user allowed (section 7). Hand edits, palette
  saves, imports and refreshes only update the accepted config, and only while the identity is the approved one. A
  same-path replacement of the executable or a new endpoint therefore shows "Changed since approval" until the user
  approves it, whatever else the edit changed.
- Under the approval lock, an import marks the ids it is about to write as pending its explicit approval (with the
  preview's fingerprint, keeping a tombstone's identity) and syncs that record to disk before it writes `mcp.json`; if
  the record cannot be made durable, nothing is written and the earlier records come back. Removing a server keeps a
  tombstone of its identity. No refresh accepts a pending or tombstoned id on first sight; re-adding the same program
  is accepted, another needs approval.
- First sight needs an intact ledger. A marker beside the ledger, written and synced before the store loads an existing
  ledger, tells a true first run (no ledger, no marker: first sight on) from a ledger the store quarantined as corrupt
  or one deleted while its marker stays: then the ledger is in recovery, first sight is off, and every server in
  `mcp.json` needs the user's explicit approval of its current plan before recovery ends. A missing or empty config
  never ends it.
- Extension file operations (`desktop.files` write, move, trash, network downloads and the declarative Trash action)
  refuse `mcp.json`, the ledger's folder and every folder that holds them, after resolving symbolic links and, where
  the file system ignores it, case. This is defense in depth (see Accepted risks).

An unversioned package-manager command (`npx -y pkg`, `uvx pkg`, `bunx pkg`, `pipx run pkg`) runs whatever the
registry serves later. The fingerprint binds the package manager, not the package. It is a **standing grant**: the
approval question and the server row say so, and the palette offers to pin the version it resolved.

### 3.2 `platform.LocalPrograms`

Starts one program with an **explicit** environment: the user's login `PATH`, `HOME`, locale variables, and the plan's
env. Nothing from the app's environment is inherited. It takes the approved identity and refuses to start when the file
at the path no longer matches it, checked as close to exec as the OS allows. It owns process groups (terminate, then
kill), Windows shim resolution, stdin and stdout pipes with a line-frame limit, and a 64 KiB stderr ring.
Interpreters are resolved exactly as the child would resolve them; a form the check cannot reproduce (an `env` line with
flags or assignments, a relative `PATH` folder for `env`, a shim argument `cmd.exe` would not pass on unchanged) is
refused rather than approximated.

### 3.3 `platform.ToolServerHTTP`

Neither `HTTP` (backend, authenticated) nor `PublicHTTP` (refuses private destinations, no credentials) fits. The new
port is a separate client, never sharing the backend client's transport or headers, with **direct connections only**:
no system or environment proxy, so the host checks the real socket destination at dial time, as
`platform/real/public_http.go` does.

- **Credential destination = the exact canonical request target**: scheme, lower-cased host, port, normalized path
  and any permitted query, as approved. Credentials, the `Mcp-Session-Id` and the approved address class (public,
  private or loopback) are bound to it. A request to any other target, including the same origin with another path or
  query, carries none of them and is refused.
- Rejected in v1: userinfo in the URL, fragments, ambiguous paths (dot segments, `//`, encoded `/` or `\`, encoded dot
  segments, backslashes), and credentials in the query (keys such as `key`, `token`, `api_key`, `access_token`).
- `https`, or `http` only to loopback. The address the dialer connects to must match the approved class; a public host
  that resolves to a private or loopback address is refused.
- No redirects in v1.
- Covers the POST of each message, a response stream's reconnect (`Last-Event-ID`), and the session DELETE, all to
  the same exact target. No standalone SSE stream in v1: it takes no server-initiated messages.
- Every admitted request except the session DELETE ends when its server is retired or the app quits, and a startup's
  request also ends if the startup is cancelled before its headers arrive.
- Caps each response body and each stream event before decoding.

### 3.4 Recheck at dispatch

Before each start (first call, discovery, Test, restart), the host rereads `mcp.json`, recomputes the plan, checks the
executable identity or the request target, and compares the fingerprint with the approved launch fingerprint and with
every credential binding it would lend. A mismatch starts nothing and lends nothing. The watcher's revision is only a
hint for refreshing the UI.

## 4. Client and lifecycle

### 4.1 SDK and bounds

The go-sdk version is pinned in `go.mod`. The groundwork PR verifies, for that version: stdio frames are read through
the port's limited reader (4 MiB per message), HTTP bodies and events are capped by the port (4 MiB), `tools/list`
pagination stops at 10 pages or 512 tools per server, and decoding never starts on an oversized frame. Client
capabilities advertised: none (no sampling, roots or elicitation). Tool arguments are validated against the server's
**original** input schema with the SDK's JSON Schema validator; schemas over 64 KiB, deeper than 32, or with non-local
`$ref` make the tool unavailable with that reason.

### 4.2 Generations

The host is the one owner of server state: generations, their recorded startup outcome, admission of every process
creation and credential-bearing request, credential rotation, retirement, shutdown and import saves all change through
it in one order. Admission checks the live state (not retired, not shutting down, the approval and credential revisions
the generation was prepared with). Import saves are journaled, so a retry resumes and never overwrites a value that
changed after it was moved.

Each start of a server is a **generation**, tied to one launch fingerprint.

- One shared startup per generation; concurrent first calls wait on it.
- Idle stop (10 min, estimate) only when queued plus active calls are zero, checked by an idle sweep on the existing
  job scheduler.
- Disable, remove or reconfigure first retires the generation: new calls are refused, in-flight calls are cancelled,
  and late results are dropped.
- Grants are revalidated at dispatch, and again after any approval wait.
- A crash ends the generation. A lazy restart is allowed only when the launch fingerprint and the tool definition
  fingerprints match those the turn's catalog was built from. The next call starts a new one, with backoff 1 s, 4 s, 16 s; after 3 failures in 10 min
  the server is "Failed" until the user tests or edits it.
- A call whose outcome is unknown (the transport broke after the request was sent) returns "outcome unknown" and is
  never replayed automatically.
- Timeouts: `initialize` 30 s, `tools/list` 15 s, a call 60 s (config `timeout`, at most 10 min), counting active time
  only. A stopped chat sends `notifications/cancelled`. At most 4 calls in flight per server.
- App quit retires every generation and terminates process groups.

## 5. One invocation policy

`toolservers.Invoke(ctx, caller, toolRef, arguments)` is the only way to call an MCP tool, and `toolservers.Start` is
the only authorized startup path: discovery, Test and every call go through it before launching or lending
credentials. The caller is host-derived by the adapter, never declared by the payload: kind (interactive chat,
code-mode program, extension, background run), extension or job id, user presence (#362), and the turn's
`PrivateData`.

| Caller | Turn has not read private data | Turn has read private data |
|---|---|---|
| Interactive chat or its code-mode program, no grant | Ask (Allow once / for this chat / always for this tool) | Ask, one-shot disclosure approval (`PrivateTurnDisclosure`); no "for this chat" or "always" option |
| Interactive chat or its code-mode program, granted | Runs | One-shot disclosure approval |
| Extension code (any run) | Needs a grant; else refused with "This extension needs your grant to use this tool" | Refused, absolute, as #362 refuses extension code after a private read (`codemode/private_data.go`) |
| Background run (jobs, follow-ups) | Needs a grant; never prompts | Refused |

Per boundary:

- MCP results, discovery replies (server names, tool titles, descriptions, schemas) and server error text are private
  data. The host marks `PrivateData` **before** emitting agent events or writing code-mode journals, so they are
  live-only (`Event.Private`) and never persisted.
- AI config writes (section 7) in a private turn also need the one-shot disclosure approval, because arguments could
  persist private data into `mcp.json`.
- All server metadata and results go inside the untrusted-content block of #362. Results are capped at 16 KiB
  (`agent.DefaultMaxOutputBytes`). `isError` is a failed call with the server's text, wrapped as untrusted.
- An extension needs a user grant before the host lends it a configured server's identity and credentials at all;
  then a grant per tool.
- Per turn: at most 20 MCP dispatch attempts (refused ones count); code mode also stays under its 50 service calls.

## 6. MCP in the chat

### 6.1 Host tools and the turn catalog

- The chat registers three fixed host tools: `find_mcp_tools {query, server?}`, `get_mcp_tool_schema {id}` and
  `call_mcp_tool {id, arguments}`. Names and schemas never change, so pi's `sessionKeyOf` stays stable.
- At turn start the adapter builds the **turn catalog** from the cached tool lists of enabled servers whose launch
  approval is valid, ready or idle (a cached idle server is included; it starts lazily on call).
- **Cold discovery in the same turn.** When `find_mcp_tools` names a server, or the catalog has no entry for an
  enabled server, the host starts it through `toolservers.Start` (at most 2 starts at a time, 30 s each), lists its
  tools, and appends **one immutable per-server snapshot** to the turn catalog. A snapshot is never replaced inside
  the turn. IDs are minted only for entries the policy admits (approved launch, valid bindings, schema within bounds);
  others are listed with their unavailable reason and no ID. IDs are bound to the turn and the snapshot.
- `call_mcp_tool` checks the ID against the turn catalog, then `Invoke` checks the live generation, both fingerprints
  and the grants. A revoked grant or a disabled server refuses at once.
- Contract test: first-ever discovery of a never-started server, then a successful call, in the same turn.

### 6.2 Discovery budget

- `find_mcp_tools` returns at most 8 whole entries (ID, server, title, attributed description of at most 1 KiB) inside
  a serialized byte cap of 12 KiB, under the 16 KiB result cap; an entry that does not fit is left out whole and the
  reply says how many more matched. Schemas are not in search results.
- `get_mcp_tool_schema` returns one tool's original input schema, at most 12 KiB; a larger schema makes the tool
  unavailable with that reason (4.1 bounds still apply).
- Every server-derived string (names, titles, descriptions, schemas) is wrapped as untrusted and marked private (5).

### 6.3 Later, measured

Direct exposure of chosen tools needs definition fingerprints in the session key, history replay in step with tool
changes, and tests for a same-name schema change and a follow-up turn after a change. Any schema rewriting (wrapping a
top-level union) must document and test its inverse in the dispatcher.

### 6.4 Pi and backend contract tests

Run against real pi outbound requests in the sidecar test harness, for each configured API: OpenAI Chat Completions,
OpenAI Responses, Anthropic Messages and Gemini. Each test asserts the provider's real tool declaration shape (Chat
Completions `tools[].function`, Responses `tools[]` with `type: "function"`, Anthropic `tools[].input_schema`, Gemini
`tools[].functionDeclarations[]`) and its tool-result shape, then the **follow-up request** after tool results grew the
history, and its admission against the aggregate tool plus history budget. A **private-turn canary**: a turn that reads
an MCP result, then the next turn, asserting that the next request carries no content of the private turn (the reset
of `chat/settle.go`, which forgets the engine context of a private turn). A backend test pins that these bodies pass
`containsUnpricedProviderTool` without new fields, so `v2026.1202.3` and other released clients are unaffected.

## 7. The AI manages servers

Operations on the `toolServers` service, reached from code mode through the gate:

| Op | Class | Notes |
|---|---|---|
| `list`, `tools` | read | names, status, plan summary, slot names; no values |
| `add`, `update`, `enable` | setting, asks | prepared plan (below) |
| `disable` | write | transcript row; retires the generation |
| `remove` | destructive, asks | also deletes its keychain slots and grants |
| `test` | read | through `toolservers.Start`: only with a valid launch approval and bindings; result is private |
| `requestSecret` | write | shows the secret-entry action (8.2) in the chat; returns status only |

**Prepared approval.** The host canonicalizes the requested change against the current on-disk config and builds a
host-owned, single-use prepared change: the launch plan, its fingerprint, the base file hash and an expiry. The
question shows only host data: the resolved executable, argv, working directory, env overrides and credential
bindings, or the full redacted endpoint and header bindings, plus the standing-grant warning when it applies. On
"Allow", the change is consumed once; the host rereads the file, refuses if its hash moved or the executable resolves
differently, then writes. AI arguments may name secret slots but never carry values: a literal in a header or a
secret-looking env name is refused with "Ask the user with requestSecret". In a turn that read private data, every
write op also needs the one-shot disclosure approval (5). On "Allow" the approved fingerprint is persisted as the
server's launch approval; credentials still bind separately (2.3).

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
caller. On submit, the host rechecks that the server's launch fingerprint and the slot's sink are those shown when
the prompt opened; otherwise it stores nothing. The built-in, code mode (`requestSecret`) and later user extensions use
the same action. Its real extension-child fixture lands in the same PR.

## 9. Extensions

User extensions get `ctx.MCPTools()` with `List`, `Tools` and `Call` in PR 5 (`ctx.ToolServers()` stays the built-in's
management surface). Management stays with the built-in
and the AI. `Call` goes through `Invoke` with the extension as caller, so it needs the user's grant for that extension
and tool, and it is refused without exception in a turn or run that read private data. A request-access action lets an extension ask the user to grant from a user-started run. The compact builder
reference includes only these three methods. MCP prompts as commands, resources as search provider items, elicitation,
sampling, and Nevermind as an MCP server are later plans.

## 10. Security summary

- Stdio servers run arbitrary programs as the user. Hand edits are the user's choice. Every start needs the durable
  launch approval, which binds the executable's identity; every AI change is an exact, single-use, host-prepared
  approval, rechecked before write.
- Credentials go only to the bound sink of an approved plan and the exact request target: direct dial-time checks, no
  proxy, no redirects, explicit child env, fresh binding after a plan change.
- Tool descriptions, results, stderr and server errors are untrusted. Annotations never allow a call.
- Payloads that cross process boundaries are plain JSON: ids, names, statuses, redacted fields; no handles, no secret
  values. New shapes get round-trip tests.

### Accepted risks

- **Launch by path where the OS cannot run a checked handle.** Only native executables on Linux run from the handle
  that was fingerprinted. Elsewhere (macOS, Windows, and scripts such as `npx` and `uvx` everywhere) a server,
  credentials included, starts by path after the full fingerprint check, interpreters resolved with the launch
  environment included, and is checked again with its running executable right after the start. A file swapped in
  and back between those two checks is accepted: whoever can rewrite the user's own executables already controls the
  account. The owner decided that credential-bearing stdio servers must work on every platform.
- **Same-user code can add a server that first sight accepts.** Any code running as the user that can write files
  (a script, an app, or an enabled extension with `desktop.files`, network downloads, shell or process access) can add
  a server to `mcp.json`, and first sight then accepts it, as it accepts the user's own hand edit (owner decision). This
  sits next to the owner's decision that extensions the AI builds are enabled without a separate review. The refusal of
  extension file operations on `mcp.json`, the ledger's folder and the folders that hold them is defense in depth, not a
  guarantee; symbolic-link swaps between check and write and hard-link aliases fall under this risk. The same holds for
  deleting the ledger together with its marker, which looks like a first run.
- **Local writes after a private read.** In an AI turn that read private data, extension code may still write files
  and the clipboard: the user's disk and clipboard are theirs, and many flows need them. A file written into a synced
  folder (iCloud Drive, Dropbox, a network share) can still leave the computer that way. Only the network, model calls,
  MCP servers and processes are refused.
- **The browser after the sign-in page opens.** The host checks the authorization page's URL against the sign-in
  policy before it hands it to the browser; what the browser then does (its own redirects, and DNS answers that change
  between the check and the load, such as DNS rebinding) is outside the host's control. The browser runs as the same
  user, and the answer still has to come back to the exact loopback redirect with this sign-in's state and issuer.
- **A refresh cancelled by retirement.** When retiring a server (a sign-out, an edit) cancels a refresh in flight after
  the service already rotated the pair, the host never sees the new pair and can revoke only the old one. A service
  that applies RFC 9700 refresh-token reuse detection revokes the whole family when the old token is presented again;
  one that does not leaves the new pair alive until it expires.
- **A request admitted just before retirement.** A request admitted in the instant before its server is retired may
  still reach the transport; it carries the credential only to that server's own approved URL, so nothing leaks.

## 11. Pull requests, in order

CI runs for each: `go vet ./...`, `go test ./...` (layers test, size ratchet), `go generate ./...` with no diff,
`-race` on touched packages, `pnpm check:changed <base>`; sidecar tests where touched. Go is never run locally.
Deferred for all: packaged macOS and Windows checks with real `npx` servers and the keychain, and the live Linear
journey.

1. **Inert groundwork.** `LocalPrograms`, `ToolServerHTTP`, config read and portable write, import contract, launch
   plans, fingerprints and launch approvals, credential bindings, generations, `Start` and `Invoke` cores, pinned SDK
   with verified limits, a test-only echo server in `features/toolservers/testdata`. No app wiring (that is PR 2).
   Acceptance:
   - Launch identity: same-path replacement of the executable or of a `.cmd` shim changes the fingerprint and blocks
     start; a hand edit records a new approval but lends no existing credential; discovery, Test and restart all
     refuse without a valid approval; explicit env (no app env).
   - HTTP endpoint: same-origin path change and query change carry no credential or session ID across POST, stream
     GET, reconnect and DELETE; userinfo, fragments, ambiguous paths and query credentials are rejected; a public host
     resolving to private or loopback is refused at dial; no redirect; no proxy is used.
   - Writes: an edit and a symlink retarget during staging both produce a conflict, not a write; unknown keys kept.
   - Lifecycle: frame limits before decode, pagination stop, single shared startup, retire drops late results, no
     replay of unknown outcomes, fingerprint change drops grants, slug collisions, invalid and missing sources.
2. **Host service and "MCP Servers".** `toolServers` service for the built-in, the built-in UI, secret-entry action,
   environment binding, grant management, import preview, idle sweep job. Fixture
   `ext/testdata/extensions/acme.toolservers` (real extension child): empty, populated, failed, needs credential,
   loading, tool list, grants, secret-entry action.
   Acceptance: goldens light and dark, 1x and 2x; palette tests for navigation, Cmd+K, shortcuts, dismissal and focus;
   secret value never reaches the handler, drafts or logs; fixture not packaged.
3. **Chat calls.** Policy adapters, the three host tools, turn catalog with cold discovery, private-data marking, pi
   and backend contract tests and the private-turn canary (6.4).
   Acceptance: the table of section 5 as tests, private marking before events and journals, cold discovery then call in
   one turn, byte cap with whole entries, revocation mid-turn, stale turn ID refused, recheck after an approval wait,
   20 dispatch attempts per turn.
4. **AI management.** Code-mode gate rules with prepared single-use approvals, `requestSecret`, references and budgets.
   Acceptance: question text comes only from host data, moved file or executable refuses, a consumed approval cannot
   run twice, literal secrets in arguments are refused.
5. **Extension host point.** `List`, `Tools`, `Call`, request-access action, per-extension grants, fixture updates.
   Acceptance: no call without a grant, background never prompts, payload round-trip tests.
6. **OAuth for remote servers.** Authorization code with PKCE and `state`, a loopback redirect, issuer and resource
   binding of tokens to the approved endpoint, refresh serialized per server, tokens in the keychain, sign-out.
   Acceptance: tests against an `httptest` authorization server for mismatched state, wrong issuer, wrong resource,
   concurrent refresh, and revocation.

## 12. Open questions

None blocking. Measured values may change in PR 3: start fan-out of 2, the 12 KiB discovery cap, and the 10 min idle
stop.

Settled in PR 3:

- **Private data is tracked per source server.** A server's own tool metadata (names, descriptions, schemas) and its
  answers are private data of that server. They are no secret to the server itself, so a call back to it asks the
  normal question, with "Allow for this chat" and "Always allow" stored as grants. Data from any other server, or any
  other private read, keeps the one-shot disclosure question for that call, and the turn stays private for everything
  else (live-only output, no extension code). A source is the server's verified identity: its id, launch fingerprint
  and credential revision. A replaced program or endpoint under the same id, or a rotated credential, is another source.
  A search with no `server` reads the catalog of every server it lists, so a call after it to one of them can disclose
  the others' metadata and asks the one-shot question. That question names the other servers when they are all the
  turn read, so the user sees which data the call could carry; a search of the one server keeps the normal question.
- **Turn references are opaque host ids** (`t1`, `t2`), each bound to that identity and the tool definition's hash.
  A call is refused when any part changed, including after the server's `tools/list_changed`, which retires its
  catalog; a grant is bound to the definition hash, so a changed tool asks again.
- **Only user-initiated turns (typed, or the built-in chat page's Ask Again/Retry) are interactive.** A turn any other
  path starts (an extension's prompt, or a regenerate or retry an extension asks for) calls as that chat's background
  run: no question, no lasting answer, refused without a background grant.
- **One payload, checked for the user's sake.** Arguments are parsed once, refused when an object repeats a key or
  they nest too deep, and encoded again: the approval row shows exactly what the server receives. A best-effort
  pre-check against the tool's schema runs only on schemas inside a safe subset (no references or identifiers, no
  pattern properties, no nested combinators, bounded size) and reports a mismatch in host words: a JSON path and a
  kind. It is never a security boundary; the server validates every call.
- **Handles bind the server's own text.** A turn's handle carries the hash of the unredacted definition; the redacted
  copy is only for the model. A server that cannot send `tools/list_changed` (HTTP, or one that does not announce it)
  is listed again before each question, and a changed definition refuses the handle and drops the grants bound to it.

Settled in PR 4:

- **The chat manages servers with fixed host tools**, as it calls them: `list_mcp_servers`, `add_mcp_server`,
  `edit_mcp_server` and `change_mcp_server` (enable, disable, remove). Code-mode `toolServers` operations wait for a
  measured need.
- **An AI add or edit is an import preview.** The host computes the plan of the proposal and holds it under a token;
  the chat's question shows that plan, and Allow is the Save of that held preview, the same save as the palette's. It
  marks the id pending before mcp.json changes, so an AI write is never accepted on first sight, and it approves only
  the plan the question showed. An edit names the entry it replaces; a save after that entry changed is refused.
- **Enable is bound to the plan its question showed**; disable and remove ask with the server's host data.
- **Credential values never pass through the model.** A literal credential in a proposal is refused; the AI writes
  `${secret:<slot>}` or `${env:NAME}`, and the result tells the user to set the value in MCP Servers, whose masked
  prompt is the server's next step.
- **Only user-initiated turns can propose** (typed, or the built-in chat page's Ask Again/Retry). Any other turn fails
  before a preview is held or a question is asked.
- **Questions show the whole plan.** Each argument is quoted on its own with hidden characters written out; change
  questions and the server list never show env or header values, and the list leaves URL queries out. The chat row
  shows a request whole, wrapped to its width, or, when it is too long for the row, offers Allow only after Show Full
  Request opened it.
- **AI proposals carry no credential at all**: credential-looking arguments, a sensitive header that mixes a literal
  with a placeholder (only `Authorization: <scheme> ${secret:…}` may), token-like values, query keys that name a
  credential and any placeholder in the query (the plan never substitutes there) are refused. Argument masking and
  these checks share one list of credential words.
- **Changes and saves are bound to what was shown.** Enable, disable and remove compare the entry their question
  showed inside the config transaction; a held preview's 128-bit token saves once, and only the preview whose
  fingerprint the question showed. Remove runs under the approval lock.

Settled in PR 5:

- **Extensions call through `ctx.MCPTools()`**, behind the `mcp` capability: `List` (server ids, statuses and the
  tools granted to this installation, names scrubbed; starts nothing), `Tools` and `Call`. The payloads carry ids,
  statuses, tool text and answers scrubbed of every lent credential; never a program, endpoint, credential or
  fingerprint. A reply that would not fit one protocol line is a normal failure.
- **The caller is one installation of the extension, derived by the host**: its id and the revision of its files.
  Chat grants never reach it, and its grants never reach the chat, another extension or another revision of the same
  one; an uninstall drops them. It never prompts: a palette run, a job and a scheduled run all need its stored grant,
  and one without a grant is refused before mcp.json is read. One request makes at most 20 MCP call attempts and an
  extension 60 a minute.
- **After a private read in an AI turn, nothing is sent out.** The service boundary refuses the network, model calls,
  MCP servers (a tool list included) and processes, as it refuses nested extension code. A tool list or an answer is
  itself private data.
- **`RequestMCPToolAccess` runs only from a row or menu action the user chooses**; as a follow-up it is refused. Only
  the enabled installation that drew the row, declaring `mcp`, may ask. The question is built from the server's
  approved plan and the tools the host already listed: it starts nothing and accepts no hand edit, and a server that
  needs approval is refused with "approve it in MCP Servers first". It names the extension's title and id, the
  server's resolved program and masked arguments or its URL without the query, and the tool, with invisible
  characters written out, on a wrapping details page; Allow is offered only once that page was opened, so nothing the
  user allows is ever cut on a row. Allow rechecks the plan, credentials and definition shown, then checks the
  installation under the same lock as the write, and stores a lasting grant bound to them. MCP Servers lists the grant
  with Revoke; an uninstall revokes it from the ledger, whatever mcp.json says.
- **The child runs exactly the scanned revision.** It reads the folder once, refuses it when it no longer hashes to the
  revision the host scanned, and runs the source built from those bytes; the refusal makes the host scan again, so
  changed code loads as a new installation with none of the old one's grants.
- **`Tools` lends a server to an extension only after a grant on it**; before that it answers from the list the server
  last gave the user, and starts nothing.

Settled in PR 6:

- **Sign-in starts only from the user's choice in MCP Servers.** It is the host-owned credential action with the kinds
  `oauth` (sign in in the browser) and `oauth-client` (the masked prompt for a client ID), so only a built-in row can
  offer it and only the user's selection runs it. There is no service operation to start one: a chat, the AI's
  management tools, an extension, a follow-up and a background run can only report "Needs sign-in". Sign-out is an
  operation, because it only takes access away.
- **A server learns it needs a sign-in from its own 401.** A remote server without its own Authorization header that
  answers 401 needs a sign-in for that plan; until the user signs in, no start sends another request. The challenge's
  protected resource metadata hint is used, but the metadata must name the exact target (or its origin) as its resource;
  otherwise the server is taken as its own authorization server (the 2025-03-26 fallback).
- **The SDK's authorization handler is not used.** It re-authorizes by itself on any 401, which would start a sign-in
  from a chat call. The host uses the SDK's metadata discovery and dynamic registration and does PKCE (S256), state,
  RFC 9207 issuer checks, the RFC 8707 resource indicator on every token request, refresh and RFC 7009 revocation itself.
- **Tokens are a lent credential, valid in one credential epoch.** A server's epoch is a counter in the ledger that
  advances on every change of its entry the host sees (a timeout included, and back to an earlier entry too), every
  explicit approval and every sign-out. A sign-in captures the epoch at start; its tokens are one keychain item bound
  to the plan's fingerprint, the Authorization header and that epoch. The commit, the lease, every refresh and every
  admitted request check the same epoch, so a running server loses its token the moment the epoch moves. The session
  stores its issuer, endpoints and network policy, so sign-out revokes without the current config; the build decides
  plain http, never stored data.
- **One sign-in attempt per server.** An attempt has an id. A newer Sign In, a sign-out and a removal cancel the
  attempt under the credential lock, and the commit, under the same lock and with refreshes excluded, stores nothing
  unless its attempt is current and the plan and approval are still the ones the user signed in to.
- **Refresh keeps the revision and never loops.** Refreshes are serialized per server and with sign-out; a token is
  refreshed a minute (a quarter of a short lifetime) before it expires, and a token without a refresh token is used
  until it expires. Refusals are keyed by the bearer: a 401 for a token that is no longer current is ignored, the
  current one gets one forced refresh, and a 401 for the token that refresh produced needs a sign-in; a success or a
  scheduled refresh clears that. Only a terminal refusal (such as `invalid_grant`) needs a sign-in; a busy, failing or
  unreachable service keeps the session and backs off. Every token a server was lent is scrubbed from its output until
  a day after it expires, with no count limit.
- **Every sign-in endpoint passes one policy, the authorization page included,** before the browser opens or any
  request leaves: https, and never on a network the server is not on. Plain http to this computer is a test and
  automation capability only. Requests go through the tool server port: direct, size-capped, never redirected.
- **The answer is checked before any token request.** The redirect is a loopback listener on 127.0.0.1 with a
  system-picked port, one exact escaped path and its own Host; a redirect with another state is refused without
  ending the wait. `iss` must equal the issuer exactly; without `iss`, the authorization page and token endpoint must be
  on the issuer's origin. A registration must keep the exact redirect URI and use an authentication method the host
  supports. Errors are fixed host text.
- **Clients:** dynamic registration per sign-in for the exact redirect URI; without it, the client ID the user sets.
  Client ID metadata documents and the `nvm://` fallback are later work.
