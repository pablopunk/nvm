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

- Hesitations that are no word in any language (uh, umm, erm, hmm) leave without a model, so the fallback text is
  never worse than the transcript. A bare "um" is German and Portuguese too, so only the model, reading context,
  removes it. A dictation of three words or fewer skips the model unless it takes words back, breaks a line, holds an
  "um", may use a dictionary term or is written without spaces.
- The model gets a fixed system prompt with rules and examples for fillers, self-corrections, spoken line breaks and
  never answering the dictation; the terms and transcript travel in tags.
- An answer that adds, translates or drops most of the dictation is refused, and the tidied text is pasted. The guard
  only tells a cleanup from an answer; whether each fix (a number, a spelling) is right is the prompt's job.
- A route resolved for an account and tier serves that tier's calls for ten minutes; another account, even on the same
  backend, looks its own up.
- The opt-ins are checked again right before the screen is read and right before the request leaves, so turning
  one off mid-dictation applies at once. One key press runs at a time: a press while the microphone opens or while a
  dictation stops does nothing.
- Each dictation logs its stop-to-paste stages as `Dictation timing`.

## Validation

- Corpus benchmark on the production fast model: 155 of 160 runs passed after, 80 before. The one failing case asks
  for a screen identifier spelled from speech ("clean transcript" → `cleanTranscript`).
- Not yet validated: the end-to-end wait on the Mac. Read the `Dictation timing` log lines after a few dictations.

## Next lever

The backend preflight before the model starts (routing, rate limit, credit reservation) costs about 500 ms at p50,
every query a round trip from Vercel to the homelab database. That cost is now larger than the model's own first
token.
