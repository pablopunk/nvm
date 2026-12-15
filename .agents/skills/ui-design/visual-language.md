# How Nevermind should look

Start by looking at a full window at its intended size. Identify what owns the first glance, the line the eye follows next, and where the hand acts. Evaluate the composition again with the words blurred. If every row has equal weight or the brightest object is incidental, fix that before polishing individual controls.

## Read the room before choosing a component

- **Choosing.** The query establishes context. Let the search field flow directly into results or an empty state. Keep the space below the query clear of dividers and inset shadows. Use the original gently raised selection with a subtle continuous edge. Never add a colored side stripe. Repeated titles and values should make stable columns. Vary emphasis within the row before adding height. When an accessory appears, keep the leading edge and text baseline still.
- **Reading.** Give the content a clear margin and enough width. Let a document, image or calculation be the largest coherent shape. Use a quieter edge or a change of surface to separate it from navigation. A short detail should still feel attached to its source. Put related metadata near the content unless it needs a fixed home across rapidly changing selections.
- **Composing.** The transcript is the reading surface. The user's bubble and the composer provide structure. Keep prose directly on the pane. Group attachments with the draft and keep live work visually subordinate to a decision awaiting input. When a preview opens, check both halves as one composition.
- **Glancing.** A widget should read through its value, trend, artwork or list silhouette. Align neighboring cards along shared edges. A label, a badge and an icon repeating the same state compete with the value.

## Know which visual relationships to preserve

The light pane is warm paper and the dark pane is blue-grey ink. The gold bolt is a small, recognizable landmark. Give the enabled primary footer action gold glass. Keep Actions and disabled controls neutral. On white, the floating bar should look milky and luminous, with a bright upper rim and soft shadows under the keycaps. Check it over both blank space and scrolling content for a muddy gray cast. Check which wins when selection, a prominent suggestion and an emphasized footer coexist.

The [geometry](../../../src/native/internal/design/geometry.go) ties the window, controls and inset keycaps together. The window radius follows the control radius plus the surrounding inset. Reading text starts where text inside an inset control starts. Preserve these relationships when changing density. [Lens](../../../src/native/internal/design/lens.go) supplies the lit edge and drop that distinguish controls from the pane. A light source above the pane gives each object a consistent shape.

- Keep text and unselected rows on the base pane. The raised icon keys and the selected row should catch the same light.
- Use `Lens` for messages, approval groups and glass controls. A menu floats higher and casts a wider shadow.
- Use `Well` for inset content. The upper rim shades the inside and the lower lip reflects light. A switch combines a recessed track with a glossy knob that casts its own small shadow.
- Check the result at actual size. The knob should appear above the track, the preview below the pane, and the footer above scrolling content. If they all read at the same depth, revisit the lighting.

The [search field](../../../src/native/internal/design/search_row.go) uses 21-unit type. A [result](../../../src/native/internal/design/row.go) pairs a 13-unit semibold title with an 11-unit subtitle and a 12-unit accessory. A 32-unit [tile](../../../src/native/internal/design/tile.go) plus two 5-unit insets sets a typical 42-unit row rhythm. Keep each 17-unit line icon in its raised, rounded box. This gives it the same visual weight as neighboring app icons. Preserve the native shape of app icons and thumbnails.

## Compare against the original screens (before the visual pass)

| Example | What to notice | Direction to explore |
| --- | --- | --- |
| Settings (`settings.dark.1x`) | Boxed icons keep repeated settings aligned with the rest of the launcher. On/off states, counts and choices share the same quiet treatment. | Keep values right-aligned and make the state legible without relying on color. Compare how quickly you can find the disabled setting. |
| Clipboard (`clipboard-preview.light.1x`) | The boxed icons identify item types even with neutral titles. A one-line command and its metadata sit at opposite ends of the pane. | Compare neutral titles with color confined to the type cue. Try grouping a short command and its metadata. Check a long article and a large image before changing the shared preview. |
| Extension chat (`extension-chat.dark.1x`) | The divider gives each half an owner. The approval question is visually quieter than the attachment and the gold Send control. | Make the pending decision and the action that answers it read as a pair. Preserve the transcript position and stable composer footprint during the transition. |
| Action menu (`root-row-actions.light.1x`) | A small floating surface already carries depth. Its compact text and shortcut column let it sit above a busier list. | Use the shared selection treatment for actions. Check the active menu row wins attention while the underlying target remains identifiable. |

These observations describe the original design. Render the named fixtures with `-golden-review` on the same box for both revisions. Keep screenshots out of Git, including separate branches. Commit only the hashes.

## Review a visual change

1. Hold wording, sample data, selection, scale and viewport constant. For a redesign, compare genuinely different arrangements or treatments before settling on one. Name the visible improvement without quoting a label.
2. Inspect a single primitive in context and in repetition. Compare one symbol with ten, an empty pane with a full one, and an isolated control with its neighbors. Check a second consumer before changing a shared primitive.
3. Inspect default, selected, disabled and focused states in both themes. The [contrast tests](../../../src/native/internal/design/tokens_contrast_test.go) cover token pairs. Transparent overlays and nested controls need a separate look. Check foreground against the actual plate.
4. Use matched full-window evidence from permitted CI or rig renders. Include a detail crop only when it clarifies a difference. Record remaining uncertainty when only source or old captures are available. Report copy and behavior fixes separately from visual improvements.
