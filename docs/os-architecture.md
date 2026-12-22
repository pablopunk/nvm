# OS architecture

Nevermind should treat operating-system behavior as product capabilities, not as incidental platform branches. Features should describe what the user wants to do, ask whether that intent is supported on the current system, and present the best palette-native experience for that system.

## Intention

- Keep the app cross-platform by default and OS-specific only by explicit choice.
- Make every desktop integration explainable as a user-facing capability.
- Let each OS choose the right interaction for the same intent: a toggle, a selector, a nested view, a direct action, or no visible item.
- Keep unsupported capabilities out of normal discovery surfaces.
- Preserve the command-k model: OS choices, warnings, confirmations, and settings belong inside the palette.
- Keep extension failures palette-safe when generated commands assume desktop behavior that is unavailable on the current OS.

## Capability mindset

A capability is a user intent the operating system may help fulfill. It should be named after the outcome, not after the mechanism used to achieve it.

Good capability framing:

- Open an installed app.
- Preview a file.
- Reveal a file in the system file manager.
- Paste into the frontmost app.
- Lock the computer.
- Open system settings.
- Configure a global shortcut.
- Start the app after sign-in.
- Change an OS appearance setting.

Bad capability framing:

- Run AppleScript.
- Call a specific command-line tool.
- Parse one desktop file format.
- Use a specific macOS, Linux, or Windows API as the product concept.

Implementation mechanisms can change. The product capability should remain stable.

## Product rules

- If a capability is unsupported, do not show it in the root command list.
- If an unsupported action is reached from old state, a shortcut, or an extension, fail inside the palette with a clear message.
- Prefer omission over disabled clutter unless the unavailable state teaches the user something useful.
- Use OS-neutral labels in shared UI. OS-specific words such as Finder, Quick Look, Spotlight, System Settings, or Start Menu should come from the OS capability that owns that experience.
- Different platforms may expose different UI for the same intent. Do not force every OS into the macOS interaction model.
- Linux desktop-environment differences should be modeled as capability differences, not as renderer special cases.
- A desktop that needs its own handling gets one adapter that owns all of it. An unknown desktop gets the standard behavior, and nothing outside the adapter can tell the difference.
- Windows support should be explicit. A missing Windows implementation is not the same as a deliberately unsupported capability.

## Engineering rules

- OS checks belong in the OS capability layer, packaging code, or one-time startup selection only.
- Shared command, renderer, extension, and model code should ask for capability behavior instead of branching by platform.
- First-party OS primitives should be generic enough for built-in commands and extensions to share.
- Capability results should be palette-ready: labels, descriptions, warnings, and available actions should already reflect the current OS.
- Extension APIs should stay focused on user intents and palette actions, not private platform internals.
- Defensive execution is still required because saved shortcuts, old state, and generated extensions may reference actions that are no longer supported.

## Desired state

All desktop integrations are owned by OS capabilities. The rest of the app describes user intent and receives palette-ready behavior for the current system.

- App discovery, app launching, and app watching are one capability family.
- Extensions may run when apps start or quit only where the system reports both as events (today, macOS). One event is one app process, background and menu-bar apps included; a burst, such as the apps that open at sign-in, runs a command once. The extension learns the app's identity and an opaque handle for that process, never its path. Systems without such events omit the triggers instead of polling the process list.
- Built-in system commands such as lock, sleep, restart, settings, and quit-related affordances are capability-driven.
- macOS root search exposes the System Settings panes available on the current computer and opens a selected pane directly; other platforms omit these macOS-specific results.
- File actions such as preview, reveal, open with, trash, drag, thumbnails, and selected files use OS-owned labels and availability. Open with must honor the selected application on macOS, Windows, and Linux; platforms may return all discovered applications when reliable per-file compatibility metadata is unavailable.
- Frontmost-app interactions such as paste are offered only when the current system can perform them reliably.
- Windows desktop text control must reject higher-privilege source apps and report when the native helper is unavailable; Linux X11, Sway, and Hyprland can support text control when their session tools are available, while other Wayland sessions must explain the missing capability instead of claiming a selected-text result. On X11, temporary clipboard writes must not replace the Primary selection.
- Selected-text reads use accessibility first, then a clipboard-preserving Copy fallback only after the palette loses focus; the fallback must never copy palette input or leave temporary clipboard entries behind.
- Copy capture must finish before restoring the original clipboard; old clipboard content is never evidence of selected text. Report denied access, lost focus, and failed native tools separately from an empty capture. Permission status must include the native process that performs the work, and an unavailable check must not appear as allowed.
- Selected-text writes report success only after the target app's text reflects the change, and fall back to the clipboard-preserving paste path otherwise; accessibility delivery is not application success.
- Every selection read (Fix with AI, the extension `Selection` API and the built-in AI's `read_selection`) goes through one reader: give the keyboard back to the app the palette was summoned over, ask Accessibility, else send the copy gesture with a concealed marker and put the whole clipboard back. A password or secure field is refused before any copy where the system can tell one.
- The built-in AI reads the selection only after the user allows that read. The palette then lends the keyboard to the app it opened over without ending its summon, and presents the same chat again after the read. A question about a read belongs to its summon and to the app and window it names: once the palette closes or opens again, or another app or window is in front, an allowed read reads nothing. Its copy fallback runs only after a positive check that the focused field is not a password field, takes the copy only as the one clipboard change after its marker, never writes over a change it cannot attribute, and keeps Nevermind's own clipboard history out of the borrow. Systems without these checks and a clipboard change counter (today, every system but macOS) do not offer the read at all; Fix with AI keeps its own copy gesture there.
- Camera access for host-owned extension views is capability-gated, uses OS privacy prompts where required, and must include platform packaging metadata such as macOS camera usage descriptions.
- Dictation can temporarily mute system output while recording. Supported systems must restore the exact prior mute state before transcription, on cancellation, after microphone errors, and when the app quits; unsupported systems continue dictation without changing system audio.
- Palette window behavior such as focus, taskbar/dock visibility, all-workspaces behavior, and desktop-window-manager quirks is not spread through generic window lifecycle code.
- A keyboard answer that a held key must never repeat, such as the AI's Allow, is offered only where the system tells a key pressed anew from the repeat of a key held down, including one held before the palette took focus. Elsewhere, as on X11, the answer is a click and its button shows no key.
- Shortcut behavior such as default accelerators, conflicts, formatting, and keyboard-settings guidance reflects the current OS.
- Login startup behavior appears only on platforms that can own it and should keep the palette hidden until the user invokes it.
- Update availability and packaging-dependent messaging are presented as platform capabilities, not as generic promises.
- Extensions that invoke unavailable OS-dependent actions fail safely inside the palette.
- macOS app results may offer a private **Uninstall…** action. It remains available while an app is running and lets users review associated data before moving selected items to Trash. Exact bundle-ID data is selected by default when no conflicting app is found; uncertain matches are left unchecked. Shared group data, launch agents, system locations, and privileged deletion are excluded. A running app is asked to quit gracefully before removal. When an individual item cannot be moved, other selected items are still attempted and the result identifies what remains. Discovery can be incomplete due to macOS permissions and naming conventions.
- The built-in AI changes files only after the user allows each change, and the question shows the exact effect: the full path, and for a write the whole text. It writes, renames and moves to the Trash only in the plain folders of the home folder, never in hidden folders (Nevermind's own included), the system's folders or apps, and it never deletes permanently: a system without a Trash refuses. Text the question cannot show as it would be written is refused. The host checks the path and the item again right before the change, and refuses when either changed since the user was asked; a move never replaces anything, and a path on another volume than the home folder is refused. Atomic no-replace rename and file identity (volume and file object) are platform capabilities.
- A global shortcut that targets an app shows it, and puts it away when it is already in front. Only systems that can name the app in front and hide an app (today, macOS) put it away; elsewhere the shortcut only shows the app, because a compositor offers no portable way to tell which app is meant.
- Window management of other apps (halves, maximize, center, and later layouts) is offered only where the system can resize another app's focused window and the user has granted the required access. Results are verified against the window's real frame; refused or partial changes are reported inside the palette, and unsupported systems omit the commands.
- The built-in AI controls apps and windows through the same desktop operations and effect policy as extensions. It quits, hides and arranges without asking, force quits only on macOS and only after the user allows the exact processes, and asks before it reads window titles. Opening an app stays with its own tool, which asks.
- Shared UI contains no hard-coded OS wording for behavior owned by a capability.

## Documentation rules

When adding or changing an OS capability, document only:

- the user intent;
- when it should appear;
- what the user should experience on supported systems;
- how unsupported systems should behave;
- any product-level platform caveats future contributors must preserve.

Do not document file names, functions, command invocations, API calls, or other implementation details here. The code owns implementation; docs own intent, guidelines, and rules.
