# Nevermind interface audit

Reviewed commit `1ec93cacb` against [Pablo’s preferences](../.agents/skills/ui-design/preferences.md) and the [review checklist](../.agents/skills/ui-design/checklist.md). The numbers below refer to the nine preferences.

The strongest pattern is the ordinary result row. The eye can find the title, the selection and the next action without reading the whole window. The weakest moments occur when that same visual language promises something the user cannot do. Start with sign-in and the shared palette controls. Keep the existing visual system.

## Fix first

### 1. Make sign-in recovery actionable (1, 2, 7)

In [expired sign-in](../src/native/internal/app/testdata/golden/palette/account-expired.light.1x.png), the highlight surrounds “Sign-in code expired”. The footer offers no Enter action. The next row has the only useful next step. [Ended sign-in states](../src/native/internal/palette/account/signin_rows.go) repeat this pattern for denial, cancellation and failure.

Put the reason in the subtitle of “Start a new sign-in” and select that action when available. For browser failure, prioritize “Open verification page” while keeping the manual code available. Leave an ordinary pending approval quiet. Verify that one Enter starts recovery and passive updates respect a selection the user has moved.

### 2. Tell the truth about device approval (2, 5, 7)

The [device page](../src/backend/src/pages/auth/device.astro#L76) announces “Copied!” before the clipboard promise settles. A rejected approval request can leave “Approving…” indefinitely. The approval button remains available after success.

Reuse the [profile copy fallback](../src/backend/src/pages/profile.astro#L155). On failure leave the code selectable. Protect against duplicate submits, offer retry after network failure and replace the completed form with the return-to-app instruction. Check denied clipboard access, offline submission, retry and successful approval with keyboard focus and status announcements.

### 3. Match footer shortcuts to the current selection (2, 4)

[No matching characters](../src/native/internal/app/testdata/golden/palette/emoji-no-results.light.1x.png) offers Paste and Copy with no character to act on. The [picker](../src/native/internal/ext/builtins/emoji/picker.go#L52) supplies a general hint and the [footer](../src/native/internal/palette/footer_status.go#L82) falls back to it without an actionable row.

Keep Category while empty. Restore only supported actions when a character becomes selectable. Check cold loading, zero results, category changes and restored matches with paste available and unavailable. Preserve legitimate page-level commands on other empty views.

## Improve the shared experience next

### 4. Keep root personality out of recovery flows (2, 8)

The [floating note conflict](../src/native/internal/app/testdata/golden/floating/note-conflict.light.1x.png) asks the user to reconcile drafts while saying “I cannot do that... Oh, nevermind.” The [placeholder fallback](../src/native/internal/palette/render.go#L135) reaches any view without a hint. [Conflict choices](../src/native/internal/ext/api/services_notes.go#L62) supply a title and subtitle.

Scope rotating prompts to root. Show “Choose a version” for this decision, or “Filter versions” only if typing filters. Check both note windows, extension companions and grids with no explicit placeholder. Preserve the two previews and the recovery actions.

### 5. Protect readable rows at large type (3, 6)

The [200% palette](../src/native/internal/app/testdata/golden/palette/root-zoom-200.light.1x.png) shows the action bar across a clipboard command. Even [normal settings](../src/native/internal/app/testdata/golden/palette/settings.light.1x.png) puts a partial row behind the footer. This establishes overlap in a still, not that a selected row is unreachable.

Keep the floating footer. Ensure the scrollable region can bring the entire selected row above it at every scale. Check the last result, long shortcut labels, RTL, and a narrow split preview before changing shared spacing.

### 6. Name the consequence where Enter is shown (1, 2, 8)

The [confirmation](../src/native/internal/app/testdata/golden/views/confirmation.light.1x.png) selects Delete but labels Enter “Confirm”. [Both confirmation helpers](../src/native/internal/palette/confirm.go) use the same generic label. Use a short action verb such as “Delete” or “Log out” in the footer. Keep the target and consequence in the body. Verify Cancel and Escape preserve the original item and repeated Enter cannot accidentally accept an irreversible action.

### 7. Keep the user in place after creating a token (5, 7)

[Closing the token panel](../src/backend/src/pages/profile.astro#L147) clears the secret and reloads the document. Preserve secret clearing and the warning before dismissal. Refresh only the list and move focus to its heading, following [token revocation](../src/backend/src/components/ConsoleTokenList.tsx#L48). Check that dismissal never reveals the secret again or loses unrelated page state.

### 8. Respect reduced motion in the interactive demo (6, 9)

[Choosing a demo tab](../src/backend/src/components/landing-palette/LandingPalette.tsx#L105) clears the query and types it character by character on a timer. The indicator’s CSS motion override cannot stop this timer. Set the complete example immediately when motion is reduced. Verify rapid tab changes and user typing always win over the example.

### 9. Give failed invitations a way forward (5, 7, 8)

The [invite page](../src/backend/src/pages/invite.astro) removes the URL fragment and displays a dead-end message on network failure. Reloading then loses the invitation. Keep the token out of the URL and persistent storage. Offer an in-page retry for transient failures and a clear request-new-invite path for invalid links. Use the site’s typography and a live status region.

## Coverage and regression priorities

Reviewed contact sheets of all 198 checked-in native 1× light snapshots and their 198 dark counterparts, including fixtures, design samples and alternate states. Inspected selected frames at full size and traced relevant source paths. These are stored examples, not 396 unique screens or a fresh render. Web and menu observations come from source. Use the following as a map of what to preserve and what still needs direct observation.

| Surface | Keep | Check in CI, rig or supported environment |
| --- | --- | --- |
| Root, app launch, search, widgets, action panels, fallback and onboarding | Recent result ready for Enter, compact secondary actions | Arrow direction, widget right-click parity, submenu Escape, shortcut conflicts and focus on return |
| Calculator, files, semantic search, clipboard, links, previews and emoji | Results alongside detail, local fallback, specific empty guidance | Slow preview after selection changes, paste failure, account limits and finding 3 |
| Notes, floating windows, snippets, quicklinks and editors | Draft recovery, visible values, native resource pickers | Save and reopen, multiline input, conflict and focus restoration across windows |
| Settings, permissions, shortcuts, Hyper and window management | Recorded chord shown at large size, inherited values named | One edit returns to its row, OS permission return, large type and platform key labels |
| Account, updates, release notes, diagnostics and background jobs | Recovery information and a single changing update row | Expiry, interrupted download, retry, long errors and history refresh without selection loss |
| Extension manager, capability review, tool servers and sign-in | Explicit capabilities and approval target, nearby details | Long paths, disabled actions, grants, cancellation and stale approvals |
| Extension lists, grids, detail, forms, progress, camera, webview and companion windows | Warm data stays visible, field errors beside values, camera denial guidance | Reordering by keyboard, narrow layouts, password masking, camera switch, unavailable webview and focus on close |
| AI chat, history, tiers, attachments, markdown, tools and builder preview | Stable live status, quiet detail, side-by-side result | Observe actual motion, approval pause, final transcript, composer reset, stop and preview focus. Historical tool-row fixtures alone do not prove a live regression |
| Dictation, AI commands and transient feedback | Small status panel and a specific paste fallback | Long microphone names, reduced motion, permissions, timeout and return to the target app |
| Menu bar and OS integrations | [One update slot](../src/native/internal/menubar/menu.go), familiar OS commands | Native menus, notifications, pickers, screen capture, OCR and multi-display placement need platform evidence |
| Other built-ins including dictionary, timers, scheduled prompts, scripts, places, system actions and web search | Shared host presentation, distinct empty and unavailable states where provided | Individual command outcomes lack dedicated visual evidence in this review. Check long arguments, disabled targets and return paths |
| Home, feature demos, downloads and pricing | Interactive examples, bold comparison terms, explicit billing cadence | Mobile wrapping, keyboard-only demo, reduced motion, download feedback and plan variants |
| Device, invite, profile, dashboard redirect and admin | Account-specific controls, inline status, guarded admin table updates | Findings 2, 7 and 9, account switching, refresh while editing and billing return |
| Privacy, terms and refund | Shared layout and section headings | Long-form reading width, zoom, link focus and contrast in both themes |

No live app, deployed pages, private extensions, hardware, provider flows or assistive technology were exercised. Contrast, animation timing, focus order and actual keyboard outcomes remain unverified. For repairs, compare the affected state at the same size in both themes and capture transitions through the final usable frame.
