# Trusted local extension model

Nevermind local extensions, including AI-generated extensions, are trusted code. AI-generated extensions validate and execute immediately when written; there is no approval, apply, or sandbox stage. Once written, an extension runs locally with full access to the user’s computer.

`capabilities` are review metadata. They communicate intended behavior in the Extensions surface and generated-source review, but they are not a sandbox, permission prompt, or runtime access-control mechanism. Enabled extensions receive the complete host extension context whether their capability list is populated, empty, or omitted.

No extension API enables an extension, and that includes the built-in AI. `Extensions().OpenReview` only opens the capability review in the palette, and the user enables the extension there. Any extension that declares `extensions.write` may open a review, because the review itself is the safeguard; an extension cannot review or turn off itself.

An extension may declare AI tools that Nevermind's AI can call. Each tool declares a class, and the host raises it to the extension's floor: the tools of a folder extension, or of an extension that declares `clipboard.history` or `secrets`, never run unasked. The host writes each question from the declaration and the arguments; no extension code runs, and no extension sees the arguments, before the user allows a call. A tool that removes data, acts outside Nevermind or changes a setting asks every time, and each answer allows that one call alone: the tool's own confirming service calls still ask. Tools of a disabled extension are not offered. The `tools` capability lets an extension call other extensions' tools, under the same questions.

Once a chat turn reads private data, such as the clipboard or its history, no extension code runs for the rest of that turn, whatever the extension's origin; the host's own operations still run and ask as usual. The model reads private results in that turn only, and the saved chat keeps a stub, so later turns, forks and retries never send them again.

The legacy `permissions` manifest field remains a read-only compatibility alias for existing local source. When `capabilities` is absent, Nevermind displays legacy values as declared capabilities. New built-in and generated extension source must use `capabilities`.

The only permissions enforced by the host are genuine platform boundaries, such as Chromium webview allowlists and operating-system privacy grants for camera, microphone, screen recording, accessibility, and similar OS services. Those concepts must not be described as extension capability enforcement.

Generated source is validated, persisted, and activated as one immediate trusted write. The host evaluates and prepares the candidate once, then atomically swaps host-managed actions, jobs, file watchers, and shortcuts. A failed activation restores the previous source, enabled state, and live runtime.

## Accepted risks

Owners have accepted the following risks as consequences of this model. They are not bugs to be fixed by adding enforcement at the current stage.

- **Web content steering the AI builder.** Pages fetched by the builder's `web_search` and `fetch_content` tools during a build are untrusted and could steer the code the builder writes. Generated extensions are trusted code that validate and activate immediately, by design, because the user asked the builder to automate something. This prompt-injection path is an accepted consequence of that model. An approval step would change the builder UX and is a deliberate non-goal for now.
- **Extension webview permissions.** Webview HTML runs in a sandboxed `srcDoc` iframe without `allow-same-origin`, popups, or top navigation. Camera, microphone, display capture, and clipboard are reachable only when the extension delegates them through `webviewPermissions` (Permissions Policy `allow`). The host permission handler gates OS-level access for the palette page only. Per-frame host checks are intentionally not added.
