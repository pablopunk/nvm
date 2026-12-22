# Agent Guidelines

## Workflow

* Run pnpm through mise as `mise exec -- pnpm <command>`. Do not use npm, yarn, bun, or bare pnpm directly.
* Leverage existing primitives, formatters, and OS capabilities instead of creating one-off helpers.
* Respect manual file changes and stop the app before editing its state files to prevent overwrites.
* Before handing off a locally started backend, follow `src/backend/README.md` setup and check that the requested pages respond, not just that Astro started.
* For every user-visible change, put matched before/after screenshots in the PR description. Upload them as GitHub attachments. Never commit screenshots, including on separate branches.
* Commit frequently and use history to guide changes.
* Do not fix symptoms, fix diseases. After two successive symptom patches in the same code path, stop patching and audit the architecture.

## Architecture

* Never hardcode model IDs anywhere in code.
* **Dogfood the Extension API as the app's primary development model. Treat extension APIs as declarative host points, not backdoors; fix missing primitives in the API instead of bypassing it with bespoke native code, and keep commands and provider items distinct to avoid duplication in search. When adding background or automation primitives, migrate an existing Nevermind host job first, then expose the extension API.**
* Keep files small and focused. Refactor slow patterns when encountered.
* Model OS/desktop integrations as intent-named capabilities; keep platform checks in the capability layer and see `docs/os-architecture.md`.
* Code for one Linux desktop (Hyprland, Omarchy, Umbriel…) lives in its adapter under `src/native/internal/desktop`, behind that package's neutral contract. Regular code never names a desktop; a bug that merely shows on one is fixed at its source.
* Maintain native behavioral contracts (shortcuts, icons, async lifecycle) when migrating features to extensions.
* Treat keyboard commands, displayed action shortcuts, panel guards, and focus restoration as one contract: opening or dismissing Command-K must preserve window-local shortcuts and never strand focus in hidden or unmounted controls.
* Keep every action/search/view payload that crosses a process boundary (extension child, helper, sidecar) serializable and privilege-safe; strip handlers, tokenize privileged actions or expose opaque host-owned handles, and cover new payload shapes with tests.
* Keep backend changes compatible with supported released desktop clients, not just current `main`. New pricing, admission, auth, or provider prerequisites are behavioral contract changes: before merge-triggered deployment, verify existing configured routes satisfy them and cover released-client requests without new optional fields. A desktop release is not a substitute for compatibility; see `docs/backend-api-compatibility.md`.
* Ship features directly; do not add feature flags or staged rollouts. Use kill switches only for emergency shutdowns.
* User and AI-generated extensions live in `~/.config/nevermind/extensions` on all platforms; existing extensions are not migrated automatically. Read that directory directly to inspect an extension's source instead of searching the filesystem.
* When fixing bugs, evaluate how the system would look if built from scratch and propose improvements.

## Product and UX

* Use [.agents/skills/ui-design/SKILL.md](.agents/skills/ui-design/SKILL.md) before designing, implementing, or reviewing user-facing changes, including new features.

* Use the Command-K palette for all interactions. Avoid `window.confirm`, `alert`, or dedicated settings windows.
* Treat the palette input and result rows as the canonical UI for short input and choices; avoid stacked form controls. Use an editor for long-form content and native pickers for OS resources. See `docs/palette-first-extension-ui.md`.
* Show cached snapshots immediately and refresh in place. Do not disrupt navigation history with passive loading states.
* Do not block palette first paint, typing, or command execution on decoration/enrichment work such as running status, icons, thumbnails, metadata, or heavy refreshes.
* Reset filters and search during navigation unless inheritance is explicit.
* Reserve empty states for active result lists; do not show them in passive surfaces.
* Keep streaming content and work-in-progress status calm: content only grows, status is one morphing line, nothing jumps or blinks. See `docs/live-work-and-streaming-ux.md`.
* Hide scrollbars throughout the palette, including subviews, while preserving scrolling and keyboard navigation.
* Use canonical storage (`Command+Alt+K`) and symbol display (`⌘⌥K`) formats via `shortcutLabel`.

## Style and Documentation

* Prefer descriptive function naming over comments.
* Prefer named functions over anonymous arrow functions.
* Keep `AGENTS.md` concise. Move detailed guides to `docs/`. Document intention, NEVER implementation.
* Before debugging recurring architecture issues, search `docs/solutions/` for prior root causes and verification notes.
* Treat the Go extension API in `src/native/internal/ext/api` as the self-documenting source of truth for the app's extension platform: runtime contract, validation types, author guidance, and AI builder context (the builder's reference is generated from it). Update its types and comments with every API change and do not recreate API reference markdown. `src/native/testdata/parity/nevermind-extension-api.d.ts` is the frozen 1.x TypeScript contract the parity ledger compares against; do not edit it to follow new API.
* For selectable or multi-item extension and fixture UI, follow the list-first rule in `docs/list-first-extension-ui.md`; only use its documented exceptions.
* Every extension API endpoint that renders UI must have a dev-only fixture; see `docs/extension-api-ui-fixtures.md`.
* Use the design tokens in `src/native/internal/design` for colors, radii and spacing. Avoid hardcoded colors or radii.

## Verification

* **CI-only runtime verification.** Local linters and formatter checks or fixes are allowed. Do not run tests, typechecks, builds, app launches, or other commands that may open or surface the app on the user's computer. Leave runtime verification to CI and report it as intentionally skipped unless the user explicitly asks for local verification.
* **Bootstrap first.** Trust the checked-out `mise.toml` when prompted, then install with `mise exec -- pnpm install --frozen-lockfile` when dependencies or tools are missing. Treat absent dependencies or tools as bootstrap/tooling failures before interpreting test failures; call a failure “pre-existing” only after it reproduces from this state or baseline/CI evidence corroborates it.
* **Match checks to scope.** Backend-only changes run `mise exec -- pnpm -C src/backend check` and `mise exec -- pnpm -C src/backend test`. Go app changes run `go vet ./... && go test ./...` and `go generate ./...` (no diff) from `src/native` through `src/native/scripts/boxgo.sh`; use `mise exec -- pnpm verify` for repo tooling, workflow or cross-cutting changes when practical. For applicable palette or interaction changes, also verify navigation, action panels, shortcuts, and dismissal behavior.
* **Gate PR readiness.** Before pushing, run `mise exec -- pnpm check:changed <base-ref>`, where `<base-ref>` is the PR target/base SHA. It runs Biome on the changed root files; Go and backend changes are covered by their own checks above. Diagnostics in every touched file are blocking, including pre-existing lines surfaced by the changed-file policy; use behavior-preserving formatting or narrowly justified suppressions only when appropriate. This package command is the agent-facing default, not the exact CI changed-file implementation; claim CI parity only when using CI’s exact base-SHA diff, path filtering, and Biome options.
* **Keep completion state truthful.** A repository issue stays active while a linked PR is open, review has requested changes, required CI is pending or failing, or a required reported-user journey is failing or unverified; pushed code, local checks, and draft or open PRs are progress, not completion. When user testing fails, return the work to active implementation or review, record the terminal failure and narrow repair, and keep it open until the repair is independently reviewed and the journey is re-verified or explicitly deferred. Final handoffs must say `ready for review`, `approved awaiting merge`, `merged awaiting external/user validation`, or `complete`; use `done` only for `complete`, never because a PR was opened, superseded, or partially merged.
* **Bind evidence to its artifact and boundary.** Identify the branch or commit and automated checks that prove repository behavior separately from packaged-app, permission-bound, external, or user-reported journeys. A later repair or follow-up must earn its own evidence; a previous PR’s green result does not prove it. Name the strongest boundary actually validated and record anything beyond it as deferred.
* **Report external/deferred validation.** Final handoffs must list the exact commands actually run separately from credential, deployed-preview, packaged-app, or hardware checks that were deferred. Describe deferred coverage as outstanding validation, never as a full verification pass.
* **Operational work.** Before code or a PR, classify work as repository code, external configuration, or both in the first durable update. Restate the remaining acceptance criteria, target service/project/environment, and split safe agent work from confirmation-required changes and genuinely dashboard/human-only steps. Before calling vendor work inaccessible, read the relevant `production-debugger` playbook and use its safe read-only capability, authentication, and project-scope probes; an unlinked worktree or absent local config is not proof of missing access. Prefer test/preview targets, confirm destructive, security-sensitive, billing, release, or live changes, and verify intended public aliases after configuration or deployment changes. Do not open incidental code or documentation PRs that do not meet an acceptance criterion. Report code and external validation separately; completion requires evidence for every requested outcome and plainly lists anything remaining.
* **External CLIs and live journeys.** For code that drives an external CLI or provider, verify the supported command and arguments against the installed tool, add contract coverage, and run the closest safe authenticated smoke when practical. Cover material identity and permission variants, including upstream-owner/direct-write and contributor/fork paths; mocked success is not end-to-end proof. For a live journey, name its terminal outcome and target host/environment, then report the last boundary actually verified. Redirects, invalid or synthetic callbacks, state probes, healthy APIs, and Ready deployments are useful partial evidence—not proof of a successful user journey.

## Go app (src/native)

* The Go rewrite lives in `src/native` (MyGo, Go 1.27). Read `src/native/PLAN.md` before any Go work; its work packages say what to build and which checks each must pass.
* Go is not installed locally. Run Go through `src/native/scripts/boxgo.sh <slot> '<command>'`, using your WP id as the slot. The script syncs the tree to the shared test box.
* Launching the app, screenshots and rig runs happen only in the rig container or CI, never on a maintainer's desktop.
* Layers, lowest first: platform < store, logx, safego < design < search < features < backend < ai, ext < jobs, shortcuts, desktop, windowmgmt, dictation, update, diag < palette < cmd. `internal/layers` fails on upward imports and import cycles.
* `internal/layers/size-baseline.json` ratchets files over 400 lines. Split a file instead of growing it, and lower its entry when it shrinks; entries never go up.
* `internal/app` is the prototype and may import any layer; new code goes in the planned packages, not in `internal/app`.
