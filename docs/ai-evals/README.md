# AI builder evals

The CI workflow runs the chat evals on relevant pull requests, nightly, and on demand. It saves logs and updates one PR comment. Workflows such as disabling an extension or copying an invoice from history run against disposable fixtures and pass when the requested action takes effect. Other cases check tool choice or the reply. The builder benchmarks below are opt-in Linux rig runs because they make billed model calls and execute generated extensions.

## What the builder evals cover

- [Builder surface cases](../../src/native/cmd/aieval/builder_cases.go) include 16 single-turn extensions covering search, lists, widgets, the menu bar, actions, and automation. The harness checks installation and startup, then probes the requested surface. An optional Decisions judge scores source and rendered palette screenshots.
- [Builder conversations](../../src/native/cmd/aieval/builder_task.go) test three-turn edits to a bill splitter and a reading queue. The bill splitter tests coupons, cent rounding and copying. The reading queue tests filtering, saved read state and pinned order across edits and a child restart.
- [Release Readiness](../../src/native/cmd/aieval/builder_release_task.go) uses real `cat` and `git status` in disposable worktrees and fixture HTTP responses for healthy CI, outage and recovery. The 15 checks include opening a list before I/O, combining Git and CI status, detecting a newly dirty worktree, preserving a pin across edits and restart, filtering blocked releases, and copying the summary.

From `src/native` on an isolated Linux rig, replace the token file, backend origin, and output directory with your own paths:

```sh
go run ./cmd/aieval -bill-my-account -token-file /path/to/eval-token \
  -base-url http://127.0.0.1:4321 -tiers smart -task release-check -out-dir /tmp/release-check
```

Use `-task shared-bill` or `-task reading-queue` for the other conversations. Use `-builder -out-dir DIR` for the surface suite, with optional `-cases` to select cases. `TestRenderEvalExtensions` reads a builder output directory through `NVM_EVAL_RENDER_DIR`. With screenshots in that directory, `-judge DIR` evaluates them and the generated source. The token must belong to a dedicated eval account. The model and thinking level come from the backend route.

## Surface results

The first production batch measured installation and startup for 12 prompts per tier. Smart started 11 of 12 and Fast started 2 of 12. The matched four-case comparison below used a stricter requested-surface score.

| Model | Surface checks | Median build time | Median visual score for passing cases |
| --- | ---: | ---: | ---: |
| Muse Spark 1.3 | 4/4 | 161 s | 4.43/5 |
| Claude Sonnet 5.5 | 4/4 | 19 s | 4.00/5 |
| Gemini 3.8 Flash | 2/4 | 41 s | 4.08/5 |
| DeepSeek V4 Flash 0731 | 2/4 | 63 s | 4.05/5 |

The matched cases were the unit converter, world clock, todo list, and reading list. Gemini and DeepSeek passed the converter and clock. Visual scores come from an automated judge on successful surfaces, so the last two rows cover fewer screens. [Per-case surface results and follow-up attempts](builder-surfaces.csv)

## Multi-turn model comparison

These are totals for the bill splitter and reading queue at Low thinking. Both tasks had eight checks. The final bill score uses a replay of the saved extension after the zero-total probe was corrected. The reading queue was rerun after fixing the scorer to handle a dormant extension child.

| Model | Bill splitter | Reading queue | Builder time | Provider cost | Credits |
| --- | ---: | ---: | ---: | ---: | ---: |
| GPT-6.2 Sol | 8/8 | 8/8 | 150 s | $0.419 | 216 |
| GPT-6.1 Terra | 8/8 | 8/8 | 164 s | $0.311 | 164 |
| DeepSeek V4.1 Flash 1214 | 8/8 | 8/8 | 269 s | $0.055 | 44 |
| Claude Sonnet 5.5 | 8/8 | 5/8 | 163 s | $1.399 | 707 |
| Muse Spark 1.3 | 8/8 | 0/8 | 213 s | $0.011 | 18 |

[Per-task results, including the first attempts and replay](builder-conversations.csv)

## Thinking-level sweep

| Model | Low | Medium | High |
| --- | ---: | ---: | ---: |
| GPT-6.2 Sol | 16/16 | 16/16 | 14/16 |
| GPT-6.1 Terra | 16/16 | 8/16 | 8/16 |
| DeepSeek V4.1 Flash 1214 | 16/16 | 8/16 | 0/16 |
| Claude Sonnet 5.5 | 13/16 | 8/16 | 13/16 |
| Muse Spark 1.3 | 8/16 | 0/16 | 8/16 |

The sweep reused the Low runs and added one run per task for Medium and High. Those settings ran with more concurrency. The eval ended a conversation when a turn hit the three-minute limit. DeepSeek Medium timed out on the reading queue, and High timed out on both tasks. Cost and time for a timed-out run cover the attempt. These samples help compare the observed setups, and a matched-concurrency repeat is needed to isolate the effect of effort. [Per-task results with cost, time, output and reasoning tokens](thinking-levels.csv)

## Release Readiness results

| Model at Low | Checks | Builder time | Provider cost | Credits |
| --- | ---: | ---: | ---: | ---: |
| GPT-6.2 Sol | 15/15 | 91 s | $0.199 | 103 |
| GPT-6.1 Terra | 15/15 | 96 s | $0.152 | 81 |
| DeepSeek V4.1 Flash 1214 | 15/15 | 106 s | $0.025 | 20 |

The first attempts exposed a common mistake. Sol and Terra returned completed lists through `Command.InitialView`, which is a loading hint. Later runs clarified the `RunAction` contract, aligned the fixture home directory, and made the scorer recognize a primary Pin action. The table shows the final run after those changes. DeepSeek passed all 15 checks in the preceding run as well. [All four rounds, including failed checks and rejected writes](release-readiness.csv)

## Evidence and limits

The surface study was recorded through `e017765e1`, the conversation and thinking studies through `73ca2ea2a`, and the final release dashboard run at `31ba22dac`. Builder time sums the model turns, including tool calls and repairs. Provider cost comes from the development usage ledger and includes catalog estimates where provider cost was unavailable.

The rig exercised the native builder, extension child, and host capabilities on Linux. Packaged-app keyboard, permission, and visual behavior remain outside these results.
