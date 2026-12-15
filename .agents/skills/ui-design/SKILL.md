---
name: ui-design
description: Apply Pablo's design preferences when adding a user-facing feature, changing an interaction, writing interface copy, or reviewing visuals. Covers Nevermind's native Go app, extensions, dashboard, and website, including requests that never mention design.
---

# Design for Nevermind

Before coding, read [Pablo's design preferences](preferences.md). For new surfaces, visual reviews and redesigns, also read [the visual language](visual-language.md) and inspect the nearest full-window example. Identify the closest shipped interaction, what the user came to do, and what pressing Enter should accomplish. Start from that interaction’s components and behavior. Evaluate its composition, density, contrast and depth before inheriting its appearance. If several surfaces share a flaw, fix the shared primitive. Keep unrelated surfaces intact.

## Apply the preferences here

- **Native app.** Preserve the tactile, layered glass surfaces, raised icon tiles and compact selection treatment. Light comes from above. Use the system font and existing tokens in `src/native/internal/design`. Match neighboring rows, insets, nested corners and selection tint. Keep chrome compact, with a default cursor on buttons and selectable content where useful. Preserve visible focus, native shortcuts and contrast in both themes.
- **Palette and extensions.** Follow [list-first UI](../../../docs/list-first-extension-ui.md) and [palette-first input](../../../docs/palette-first-extension-ui.md). Searchable choices are rows. For a single edit, Enter saves and returns to the originating selection. For a genuine multi-field task, make the active field and remaining values legible within the host's supported flow. Never present typing as search when it edits a value. Use editors for documents and native pickers for OS resources.
- **Actions.** Put secondary actions in Command-K. Right-click on an equivalent target, including a widget, should offer the same applicable actions. Render shortcuts via `shortcutLabel`. Keep arrows spatially predictable, preserve window shortcuts, and restore focus on dismissal. Hide scrollbars throughout palette subviews while retaining scrolling.
- **Live work.** Follow [streaming UX](../../../docs/live-work-and-streaming-ux.md). One breathing bolt anchors a single morphing step name with quieter detail. Stop motion while waiting for input. Keep tool history out of the transcript. On send, return the composer to its resting height.
- **Dashboard and site.** Refresh cached values in place. Keep account boundaries intact. For feature pages, show the capability in the actual product, such as a builder conversation beside its resulting preview. Give pricing benefits and conditions enough weight to scan.

Use the [review checklist](checklist.md) before handoff. For background, consult [visual fundamentals](fundamentals.md), [palette patterns](command-palette.md), [motion](motion.md) or [UX heuristics](laws-of-ux.md) as needed. Treat legacy CSS, Electron examples and numeric scales as illustrations. Current host contracts, tokens and project guidance take precedence.
