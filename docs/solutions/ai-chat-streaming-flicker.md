# AI Chat Streaming Flicker

**Status: Fixed, awaiting CI and packaged-app validation** (2026-12-11)

## Problem

While a reply was thinking or streaming, the whole message flickered: it blanked and faded back in at every token.

## Root cause

The transcript is a keyed `ui.List`, which makes a row anew whenever its item changes under the same key. The row's item was the whole message, so every streamed token remade the reply's row. That made a fresh `markdown.Stream` view each time. Its reveal began at zero bytes and faded everything in again, and the row was measured again from scratch.

## Contract

- A streamed token must not change the arriving reply's list item. The row keeps what shapes it: whether it has text or reasoning yet, and its status. The reply's Markdown and reasoning read the live text through a binding.
- One Markdown view lives for the whole stream, so the reveal paces new words in and never starts over. The row is made again only when its shape changes: the first text or reasoning, and the end of the turn.
- `TestAStreamedReplyKeepsItsViewWhileTokensArrive` covers it.
