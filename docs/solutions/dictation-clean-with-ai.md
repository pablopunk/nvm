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

- Hesitations leave without a model, so the fallback text is never worse than the transcript. "um" is also a German
  and Portuguese word: it goes only in English, or before a comma with the language detected. A dictation of three
  words or fewer skips the model unless it takes words back, may use a dictionary term or is written without spaces.
- The model gets a fixed system prompt with rules and examples for fillers, self-corrections, spoken line breaks and
  never answering the dictation; the terms and transcript travel in tags.
- An answer that adds, translates or drops most of the dictation is refused, and the tidied text is pasted.
- An answer that changes a dictated number without a spoken correction is refused.
- A route resolved for an account and tier serves that tier's calls for ten minutes; another account, even on the same
  backend, looks its own up.
- Use Screen Text is checked again right before the screen is read and right before its words join the prompt, so
  turning it off mid-dictation applies at once. One stop owns a recording; a key press while it stops does nothing.
- Each dictation logs its stop-to-paste stages as `Dictation timing`.

## Validation

- Corpus benchmark on the production fast model: 155 of 160 runs passed after, 80 before. The one failing case asks
  for a screen identifier spelled from speech ("clean transcript" → `cleanTranscript`).
- Not yet validated: the end-to-end wait on the Mac. Read the `Dictation timing` log lines after a few dictations.

## Next lever

The backend preflight before the model starts (routing, rate limit, credit reservation) costs about 500 ms at p50,
every query a round trip from Vercel to the homelab database. That cost is now larger than the model's own first
token.
