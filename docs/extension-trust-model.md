# Trusted local extension model

Nevermind local extensions, including AI-generated extensions, are trusted code. AI-generated extensions validate and execute immediately when written; there is no approval, apply, or sandbox stage. Once written, an extension runs locally with full access to the user’s computer.

`capabilities` are review metadata. They communicate intended behavior in the Extensions surface and generated-source review, but they are not a sandbox, permission prompt, or runtime access-control mechanism. Enabled extensions receive the complete host extension context whether their capability list is populated, empty, or omitted.

No extension API enables an extension, and that includes the built-in AI. `Extensions().OpenReview` only opens the capability review in the palette, and the user enables the extension there. Any extension that declares `extensions.write` may open a review, because the review itself is the safeguard; an extension cannot review or turn off itself.

An extension may declare AI tools that Nevermind's AI can call. Each tool declares a class, and the host raises it to the extension's floor: the tools of a folder extension, or of an extension that declares `clipboard.history` or `secrets`, never run unasked. The host writes each question from the declaration and the arguments; no extension code runs, and no extension sees the arguments, before the user allows a call. A tool that removes data, acts outside Nevermind or changes a setting asks every time; a sensitive read asks once per exact call in a turn. Each answer allows the one call the user read, with the same arguments and the same loaded extension: a reload in between refuses it, and the tool's own confirming service calls still ask. Arguments that read two ways, such as a key given twice, are refused. Tools of a disabled extension are not offered. The `tools` capability lets an extension call other extensions' tools, under the same questions.

A chat turn reads private data when it reads the clipboard or its history, a file, a sensitive read, or any result of a folder extension's tool or of one that declares `clipboard.history` or `secrets`, including what such a tool reads through other tools. From then to its end the turn is private:

- No extension code runs: no extension tool or job, no menu bar item renderer, and no setting delivered to an extension. The host's own reads still run.
- Saving host content, such as a note, and sending data out, such as opening a link or copying text, ask every time, and the question says it may disclose private data.
- Everything the turn produces is live-only. The model and the open chat read it in that turn; the saved chat keeps stubs, so later turns, forks, retries and copies never carry it.

The legacy `permissions` manifest field remains a read-only compatibility alias for existing local source. When `capabilities` is absent, Nevermind displays legacy values as declared capabilities. New built-in and generated extension source must use `capabilities`.

The only permissions enforced by the host are genuine platform boundaries, such as Chromium webview allowlists and operating-system privacy grants for camera, microphone, screen recording, accessibility, and similar OS services. Those concepts must not be described as extension capability enforcement.

Generated source is validated, persisted, and activated as one immediate trusted write. The host evaluates and prepares the candidate once, then atomically swaps host-managed actions, jobs, file watchers, and shortcuts. A failed activation restores the previous source, enabled state, and live runtime.

## Accepted risks

Owners have accepted the following risks as consequences of this model. They are not bugs to be fixed by adding enforcement at the current stage.

- **Web content steering the AI builder.** Pages fetched by the builder's `web_search` and `fetch_content` tools during a build are untrusted and could steer the code the builder writes. Generated extensions are trusted code that validate and activate immediately, by design, because the user asked the builder to automate something. This prompt-injection path is an accepted consequence of that model. An approval step would change the builder UX and is a deliberate non-goal for now.
- **Extension webview permissions.** Webview HTML runs in a sandboxed `srcDoc` iframe without `allow-same-origin`, popups, or top navigation. Camera, microphone, display capture, and clipboard are reachable only when the extension delegates them through `webviewPermissions` (Permissions Policy `allow`). The host permission handler gates OS-level access for the palette page only. Per-frame host checks are intentionally not added.
