## Summary


## Before and after

<!-- For UI changes, embed matching GitHub attachments for the base and head. Never commit screenshots. Remove this section for changes with no visible effect. -->

| Before | After |
| --- | --- |
| | |

## Verification

- [ ] `mise exec -- pnpm test`

## Backend API compatibility

If this PR changes backend routes, proxy/auth/token/device flows, model descriptors, rate limits, billing errors, or desktop compatibility headers:

- [ ] Updated route-level contract tests.
- [ ] Updated `src/backend/src/fixtures/contracts/` fixtures when supported desktop clients depend on the changed shape.
- [ ] Confirmed the change is additive, versioned, shimmed, or has explicit unsupported-client update UX.
