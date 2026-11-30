# Production database (self-hosted Postgres)

Use for production database connectivity, migrations, health-check DB failures, balance/ledger checks, and backups. Preview and development still use Neon; see `neon.md`.

## Where it lives

- Postgres 17 runs in the owner's homelab: Proxmox host `maximus` (`192.168.1.100`), LXC CT 139 `nvm-db` (Alpine, `192.168.1.173`), Docker Compose stack `/opt/stacks/nvm-db`.
- Services in the stack:
  - `postgres`: user and database `nvm`; data in `./data`; the password exists only in the stack's `.env`.
  - `wsproxy`: Neon's open-source WebSocket proxy on host port `8080`; it dials only the database.
  - `backup`: nightly `pg_dump -Fc` at 03:00 UTC into `./backups`, keeping 14 dumps, each checked with `pg_restore -l`.
- The public path is `https://nvmdb.notflix.us/v1` → Cloudflare tunnel `Notflix` (connector LXC CT 214) → `192.168.1.173:8080` → `postgres:5432`. The postgres container has the network alias `nvmdb.notflix.us`, so the proxy dials it by that name.
- Production `DATABASE_URL` (Vercel production and the `database-production` GitHub environment) is `postgres://nvm:<password>@nvmdb.notflix.us:5432/nvm`. The backend keeps the Neon serverless driver; `src/backend/src/db/neon-socket.ts` routes any non-`*.neon.tech` host through that host's `/v1` proxy.
- Vercel functions run in `cdg1`, next to the database.
- Whole-guest backups: the Proxmox vzdump job covers every guest, including CT 139, to PBS.
- The old Neon project `lively-moon-78028651` stays as a cold fallback. It is not kept in sync.

## Operational flow

1. Start from evidence: Axiom/Vercel logs (`auth_callback_provisioning_failed`, `health_db_failed`, pool errors), PostHog exceptions, or a failing migration run.
2. Check the chain from the outside in:
   - `https://nvmdb.notflix.us/v1` returns `400` to a plain GET (proxy up, no upgrade).
   - The Notflix tunnel is healthy.
   - `docker compose ps` in `/opt/stacks/nvm-db` shows postgres healthy.
   - Disk on CT 139 has room.
3. To query directly, SSH to `root@192.168.1.173` and run `docker compose exec postgres psql -U nvm nvm`. Start with read-only queries and redact data.
4. To restore, pick a dump from `./backups` and run `pg_restore --no-owner --no-acl` into a scratch database first. Restore over `nvm` only after confirming.

## Pitfalls

- The homelab being down (power, internet, tunnel) takes production down. Check the host before suspecting app code.
- A healthy container or a `400` from `/v1` only proves part of the chain. Prove a real query with the Neon driver, or an authenticated API request.

Confirm before prod DB writes, migrations, restores, admin grants, credit edits, or destructive SQL.
