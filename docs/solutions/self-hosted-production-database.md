# Self-hosted production database

## Problem or symptoms

Every production sign-in returned `Authentication failed; please restart.` after a successful WorkOS login. Callback logs showed `auth_callback_provisioning_failed`; Postgres itself answered `Your account or project has exceeded the quota` (`53000`). The Neon free plan had run out of monthly compute, so every database call failed until the next reset.

## Intent

Production data lives on Postgres in the owner's homelab, so a hosting quota cannot lock the owner out. Preview and development keep using Neon.

## Shape

- Postgres 17 runs with Neon's open-source `wsproxy` in front of it and a nightly `pg_dump` beside it. `.agents/skills/production-debugger/database.md` records where it runs.
- `https://nvmdb.notflix.us/v1` is published through the homelab Cloudflare tunnel. Only the proxy is public, and it dials only that database.
- `DATABASE_URL` names `nvmdb.notflix.us`. The backend keeps the Neon serverless driver: any non-`*.neon.tech` host is reached through that host's `/v1` proxy (`src/backend/src/db/neon-socket.ts`), so the app, migrations and scripts share one URL.
- Vercel functions run in `cdg1`, close to the database.

## Verification

After a configuration change, run a query through the public proxy with the Neon driver, then complete a fresh production sign-in. A healthy container or a `400` from `/v1` without a WebSocket upgrade is only partial evidence.

## Keywords

Neon quota, `53000`, exceeded the quota, wsproxy, self-hosted Postgres, Cloudflare tunnel, `Authentication failed; please restart`, `auth_callback_provisioning_failed`.
