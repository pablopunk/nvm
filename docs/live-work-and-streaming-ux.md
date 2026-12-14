# Live Work and Streaming UX

How Nevermind looks while it works for the user: AI replies streaming in, the steps of a turn, and any status of work in progress. The goal is calm. Things arrive and change in place. Nothing jumps, blinks or starts over.

## Streaming content

- **Content only grows.** A view that streams in is made once and follows its text to the end. A token, or the end of the stream, never rebuilds it, blanks it or swaps it for another view.
- **The last streamed frame is the final frame.** When a stream ends, the text still waiting finishes at the same pace instead of popping in.
- **Even pace, no fade.** Text reveals word by word at a steady speed. Do not fade text in: faded words read as grey ghost text.
- **Nothing moves what the user is reading.** Status, progress and controls have fixed homes and fixed heights. A turn that starts, moves between steps or ends never shifts the transcript.

## Status of work in progress

- **One line, in words.** Say what is happening in a short present-tense phrase ("Reading a file", "Thinking"), with what it works on as a quieter detail. Each new step replaces the last; there is no growing log.
- **No icon per step.** Rows of icons, spinners and labels read as clutter. The single glyph is the Nevermind bolt, which breathes slowly while the app works.
- **Motion is light, not decoration.** A soft band of light crosses the step's name now and then and rests in between. It never flashes or pulses fast.
- **Steps morph, they do not blink.** One step's name morphs into the next: shared letters glide, the others cross-fade. Its detail comes in only once the name settles, so the two never overlap.
- **Time is honest.** After a few seconds, show how long the turn has run.
- **Waiting is still.** While the app waits for the user, such as for an approval, nothing animates.
- **Live only.** Reasoning and tool steps show while they run and leave nothing behind in the conversation. The history holds what the user and the AI said.

## Hierarchy

- The step's name always reads stronger than its detail, at every point of its animation.
- Brand color goes on the mark, not on the words.

## Motion and accessibility

- Honor Reduce Motion everywhere: no shimmer, no breathing, no morph. Text simply changes.
- Every animation settles. Nothing keeps drawing frames once the work is done or while it waits.
- Prefer design-system primitives (`design.ShimmerText`, `design.BreathingBolt`) and MyGo's content transitions over one-off animation code.

## Taste references

These products set the bar: Claude Code and Codex for the shimmering status line, Cursor for collapsing steps, Zed for no-fade streaming and stable scrolling, and streamdown and assistant-ui for streaming Markdown without flicker. Before inventing a new pattern, check how they solve it.

See `docs/solutions/ai-chat-streaming-flicker.md` for the root causes behind these rules.
