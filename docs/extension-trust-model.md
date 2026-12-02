# Trusted local extension model

Nevermind local extensions, including AI-generated extensions, are trusted code. AI-generated extensions validate and execute immediately when written; there is no approval, apply, or sandbox stage. Once written, an extension runs locally with full access to the user’s computer.

`capabilities` are review metadata. They communicate intended behavior in the Extensions surface and generated-source review, but they are not a sandbox, permission prompt, or runtime access-control mechanism. Enabled extensions receive the complete host extension context whether their capability list is populated, empty, or omitted.

No extension API enables an extension, and that includes the built-in AI. `Extensions().OpenReview` only opens the capability review in the palette, and the user enables the extension there. Any extension that declares `extensions.write` may open a review, because the review itself is the safeguard; an extension cannot review or turn off itself.

An extension may declare AI tools that Nevermind's AI can call. Each tool declares a class, and the host raises it to the extension's floor: the tools of a folder extension, or of an extension that declares `clipboard.history` or `secrets`, never run unasked. The host writes each question from the declaration and the arguments; no extension code runs, and no extension sees the arguments, before the user allows a call. A tool that removes data, acts outside Nevermind or changes a setting asks every time; a sensitive read asks once per exact call in a turn. Each answer allows the one call the user read: the question shows the whole argument object as JSON, and the call runs with those arguments on the same load of the extension. A reload the host makes in between refuses it, and the tool's own confirming service calls still ask. Arguments that read two ways, such as a key given twice or two keys that differ only by case, are refused, in the app and in the pi host before it parses them. Tools of a disabled extension are not offered. The `tools` capability lets an extension call other extensions' tools, under the same questions.

The legacy `permissions` manifest field remains a read-only compatibility alias for existing local source. When `capabilities` is absent, Nevermind displays legacy values as declared capabilities. New built-in and generated extension source must use `capabilities`.

The only permissions enforced by the host are genuine platform boundaries, such as Chromium webview allowlists and operating-system privacy grants for camera, microphone, screen recording, accessibility, and similar OS services. Those concepts must not be described as extension capability enforcement.

Generated source is validated, persisted, and activated as one immediate trusted write. The host evaluates and prepares the candidate once, then atomically swaps host-managed actions, jobs, file watchers, and shortcuts. A failed activation restores the previous source, enabled state, and live runtime.

## Private chat turns

The private-turn rules protect against one threat: an AI that a prompt injection steers, or that makes a mistake, moving private data off the device or into extension code without the user's approval. They do not protect against trusted host code keeping data on the same user's disk, such as temporary files and local logs, and they do not protect against the user or an extension changing extension source files on disk, because local extensions are trusted code with file system access.

A chat turn reads private data when it reads the clipboard or its history, the selected text, a file, a sensitive read, or any result of a folder extension's tool or of one that declares `clipboard.history` or `secrets`, including what such a tool reads through other tools. From then to its end the turn is private:

- No extension code runs: no extension tool or job, no menu bar item renderer, and no setting delivered to an extension. An extension tool's own nested call to another tool, a setting change, a job or a menu bar item is refused before it runs once anything under that tool read private data. The host's own reads still run.
- The pi host's web search and page fetch do not run.
- Changing a note, and sending data out, such as opening a link or copying text, ask every time, and the question says it may disclose private data.
- The clipboard history stays reachable, because the AI reaches it through host operations, not extension code. A search asks once per exact call and returns each item under a handle that only that turn accepts. Copying an item back and deleting items each ask one question the host writes from the history, and the answer is the only confirmation.
- Everything the turn produces is live-only. The model and the open chat read it in that turn; the saved chat keeps stubs, with call IDs the host writes and the catalog's tool names, so later turns, forks, retries and copies never carry it. An extension that reads the chat through `AI().Chats().Get` gets the stubs too, while the turn runs and after it.
- A failure of the turn, and the diagnostics report of an AI tool's failure, which can leave the device when technical diagnostics are on, carry codes only.

## Accepted risks

Owners have accepted the following risks as consequences of this model. They are not bugs to be fixed by adding enforcement at the current stage.

- **Web content steering the AI builder.** Pages fetched by the builder's `web_search` and `fetch_content` tools during a build are untrusted and could steer the code the builder writes. Generated extensions are trusted code that validate and activate immediately, by design, because the user asked the builder to automate something. This prompt-injection path is an accepted consequence of that model. An approval step would change the builder UX and is a deliberate non-goal for now.
- **Extension webview permissions.** Webview HTML runs in a sandboxed `srcDoc` iframe without `allow-same-origin`, popups, or top navigation. Camera, microphone, display capture, and clipboard are reachable only when the extension delegates them through `webviewPermissions` (Permissions Policy `allow`). The host permission handler gates OS-level access for the palette page only. Per-frame host checks are intentionally not added.
- **Local copies of a private turn's data.** Trusted host code may keep private data on the user's own disk: a `run_program` source is staged in a temporary file before it runs, and local logs, such as an extension's standard error, are not filtered. This is outside the private-turn threat model, which covers data leaving the device or reaching extension code.
- **Extension source changed between an approval and its run.** An answer binds the call to the extension's load as the host knows it. An extension child that reads changed source from disk between the question and the run is not detected, because local extensions are trusted code with file system access.
