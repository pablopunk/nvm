# Palette-first extension UI

Nevermind's palette is the canonical interaction surface, not a launcher that
opens conventional forms. Short input, choices, confirmation, and follow-up
actions should preserve the palette's single focus target and keyboard model.

## Rules

- Input that is mostly one value is one input. Put that value first and mark it
  required; every other field is optional and shows as a row under the input
  that the user can skip. Enter saves from the input. Default what can be
  derived (a title from the first line) instead of asking for it. A form whose
  fields all look the same hides which one matters.
- Collect short scalar values with `ctx.input.prompt`. The host presents each
  field through the palette input and result rows rather than stacked controls.
- Represent choices and confirmations as result rows. `Enter` accepts the
  selected row, filtering stays in the palette input, and `Escape` goes back.
- Use `ctx.ui.editor` for long-form text or Markdown. Note-like documents should
  use `format: 'markdown'` for in-place rich Markdown rendering and
  `titleFromContent` instead of adding a separate title or rename workflow.
- Use native pickers for files, folders, permissions, and other OS-owned
  resources; return to the palette after the native interaction completes.
- Keep one primary action per step. Secondary actions belong in the action
  panel with visible shortcuts.
- Cmd+K action menus and nested submenus appear in a compact bottom-right
  overlay on every palette and independent window, preserving the current
  results, query, and selection. `actionPanelPresentation` is retained only for
  source compatibility and is ignored. In independent windows, confirmations
  remain in that compact overlay; prompts expand to the full keyboard-first
  surface when they need input.
- List or choice results launched inside those windows may use
  `windowPresentation: 'compact'` to reuse the overlay without replacing the
  base editor; normal palette launches still render the list at full size.

## Exceptions

A dense dashboard, live media surface, or rich document may need another
host-owned view, but its commands, navigation, and follow-up choices still
belong in the palette. Custom webviews are a last resort, not a way to recreate
forms that the palette primitives already cover.

`ctx.ui.form` is for genuinely structured workflows. The host shows fields as
searchable list rows with current values and one save row; opening a field uses
the palette input, choice rows, editor, or native picker as appropriate. Values
stay in a draft until submission. Do not use forms for lightweight arguments
that fit `ctx.input.prompt`.

Settings are not drafts: a user who changes a setting expects it saved, and a
save row at the bottom of a long form is easy to miss. Settings forms set
`SaveOnChange`, which saves every change as it is made and shows no save row.
Keep the draft-and-save form for creating or sending something, where the
submit is the point.
