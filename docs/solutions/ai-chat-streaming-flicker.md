# AI Chat Streaming Flicker

**Status: Fixed, awaiting CI and packaged-app validation** (2026-12-14)

## Problem

While a reply streamed, the chat flickered:

- The transcript jumped a line up and down.
- Words showed as grey "ghost" text.
- Text showed, went away, and faded in again.
- The finished reply popped in when the turn ended.

## Root cause

- The activity row above the composer came and went at every switch between text and a tool step. That changed the transcript's height, so following the end moved every row.
- A reply's list row held its streaming state. When the stream ended, the row was made again and swapped the streaming Markdown view for a new static one. Words still waiting showed all at once.
- Each word faded in over 300 ms behind a 250 ms catch-up, so whole lines were half transparent.

## Contract

The product rules behind this live in `docs/live-work-and-streaming-ux.md`.

- A reply's row holds only what shapes it: it has text, it stopped. Its Markdown reads the text and the done state live, so neither a token nor the end of the stream makes the row again. One `markdown.Stream` view lives from the first word to the last, and words that still wait finish at the same pace.
- Replies reveal word by word with no fade.
- The status line above the composer has a fixed height and keeps its room while the chat shows. A turn that starts, moves between steps or ends never moves the transcript.
- Reasoning and tool steps show only in the status line while the turn runs. The status line shows the breathing bolt, the step's name, which shimmers and morphs into the next step's, and what it works on: the newest line of reasoning or the tool's request. The conversation never keeps them.
- `TestAStreamedReplyKeepsItsViewWhileTokensArrive` and `status_line_test.go` cover this.

## Still open

- Anchoring the user's turn to the top so a reply grows down without scrolling needs top-anchor support in MyGo's `ui.List`.
- A side page that opens mid-turn still narrows the chat column.
