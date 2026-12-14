# Dictation Clean with AI

**Status: Fixed in the repository, awaiting validation on the Mac** (2026-12-14)

## Problem

Clean with AI was slow, left fillers ("um", "uh") in the text, and pasted spoken self-corrections verbatim ("Tuesday,
no wait, Wednesday").

## Root causes

- The prompt told the model to keep the speaker's wording, which forbids removing fillers and applying corrections. On
  a 32-dictation corpus the production fast model passed 80 of 160 runs, with 10 of 45 corrections applied.
- Prepare at recording start resolved the fast route and threw the result away, so every cleanup paid a second route
  lookup (p50 300 ms, p90 690 ms) before the reply request.
- The screen words were sent unbounded (hundreds of terms) and read only after the user stopped, so a fast on-device
  transcription could wait for OCR.

## Contract

- Nothing is deleted without the model. Every filler list turned out to delete real words ("um" in German, "Umm
  Kulthum"), so the model sees the whole transcript and a failure pastes it as heard.
- The model gets a fixed system prompt with rules and examples for fillers, self-corrections, spoken line breaks and
  never answering the dictation; the terms and transcript travel in tags.
- An answer in place of the dictation is refused, and the transcript is pasted as heard. A cleanup removes words and
  fixes a few, while an answer brings its own: the cleaned text may add at most one word in four that was not dictated
  (the prompt's dictionary and screen terms count as dictated), a dictated question must stay a question, an answer may not replace every word, and a long
  dictation keeps most of its letters unless the speaker took words back. The guard only tells a cleanup from an
  answer; whether each fix is right is the prompt's job. A numeric-only reply to an English question can be rejected
  even when the question mark is missing. An answer that repeats most of an unpunctuated question
  ("日本の首都は東京です" for "日本の首都はどこですか") still passes.
- A route resolved for an account and tier serves that tier's calls for ten minutes; another account, even on the same
  backend, looks its own up.
- Consent is settled once, when the transcript is ready: an opt-in applies to a dictation only when it was on both
  when the recording started and when the transcript arrived, and the cleanup request carries only what it allowed.
  Turning one off later applies from the next dictation, as turning one on mid-recording does. Rechecking consent
  "right before the send" was tried and dropped: the AI call can look its route up after any such check, so it only
  moved the window. The screen is read only while both opt-ins are on. The three-second deadline travels with the AI
  request and covers route lookup and streaming, so a late route lookup cannot trigger a transcript upload.
  One key press runs at a time: a press while the microphone opens or while a dictation stops does nothing.
- Screen words are optional: a stopped dictation waits at most 300 ms for a screen read still running.
- Each dictation logs its stop-to-paste stages as `Dictation timing`.

## Validation

- Corpus benchmark on the production fast model: 80 of 160 runs passed before and 155 passed on an intermediate
  implementation that removed some fillers locally. The final implementation leaves filler removal to the model,
  so the after score needs a fresh run.
- Not yet validated: the end-to-end wait on the Mac. Read the `Dictation timing` log lines after a few dictations.

## Next lever

The backend preflight before the model starts (routing, rate limit, credit reservation) costs about 500 ms at p50,
every query a round trip from Vercel to the homelab database. That cost is now larger than the model's own first
token.
