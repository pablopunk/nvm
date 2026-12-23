import { handleDedup, markDedupFailed } from '../src/lib/request-dedup';
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import { and, eq, or } from 'drizzle-orm';
import { Pool } from 'pg';
import type { Database } from '../src/db/client';
import { createPostgresDb } from '../src/db/postgres';
import {
  adminMutationResults,
  apiTokens,
  appSettings,
  authIntents,
  creditLedger,
  creditReservations,
  deviceCodes,
  emailOutbox,
  emailSuppressions,
  freeSpendCapConfig,
  freeSpendMonthlyBudgets,
  invites,
  requestDedup,
  stripeEvents,
  usage,
  users,
} from '../src/db/schema';
import { executeAdminMutation } from '../src/lib/admin-mutations';
import { recordAuditStrict } from '../src/lib/audit';
import { CREDIT_USD, MARKUP } from '../src/lib/cost';
import {
  finalizeReservation,
  reconcileStaleReservations,
  reserveCredits as reserveCreditsWithEstimate,
  resizeReservation,
} from '../src/lib/credit-reservations';
import { exchangeApprovedDeviceCode } from '../src/lib/device-auth';
import { leaseOutbox, processProviderEvent } from '../src/lib/email';
import { aiRequestHash } from '../src/lib/proxy';
import { reenableRouteBreaker } from '../src/lib/route-breaker-admin';
import { isRouteTripped } from '../src/lib/route-breakers';
import { getSignupsEnabled, SignupsPolicyError } from '../src/lib/settings';
import { createApiToken } from '../src/lib/tokens';
import {
  createUserFromInviteIntent,
  InviteRequiredError,
} from '../src/lib/users';
import {
  createInvite,
  createInviteIntent,
  readInviteIntentCookie,
} from '../src/lib/waitlist';
import { runPostgresMigrations } from './migrate-postgres';
import { runAudioReservationAssertions } from './audio-reservation-assertions';
import { runAudioJourneyAssertions } from './audio-journey-assertions';
import { runModelPerformanceAssertions } from './model-performance-assertions';
import { runFreeSpendAttributionAssertions } from './free-spend-attribution-assertions';
import { runPricingOverrunCapAssertions } from './pricing-overrun-cap-assertions';

if (process.env.NVM_DB_DRIVER !== 'postgres')
  throw new Error('Postgres integration requires NVM_DB_DRIVER=postgres');

const adminUrl =
  process.env.NVM_TEST_ADMIN_DATABASE_URL ||
  (() => {
    throw new Error('NVM_TEST_ADMIN_DATABASE_URL is required');
  })();
const productionUrl = process.env.DATABASE_URL;
const admin = new URL(adminUrl);
if (!['localhost', '127.0.0.1', '::1', 'postgres'].includes(admin.hostname))
  throw new Error(
    `Test admin host is not local/service-scoped: ${admin.hostname}`,
  );
if (productionUrl && new URL(productionUrl).toString() === admin.toString())
  throw new Error('Test admin URL must not equal DATABASE_URL');

const worker = (process.env.TEST_WORKER_INDEX || '0').replace(
  /[^a-zA-Z0-9_]/g,
  '_',
);
const databaseName = `nvm_test_${worker}_${crypto.randomBytes(6).toString('hex')}`;
if (!/^nvm_test_[a-zA-Z0-9_]+$/.test(databaseName))
  throw new Error('Unsafe test database name');

type IntegrationReservationInput = Omit<
  Parameters<typeof reserveCreditsWithEstimate>[0],
  'estimatedProviderCostUsd' | 'estimateCostSource'
> &
  Partial<
    Pick<
      Parameters<typeof reserveCreditsWithEstimate>[0],
      'estimatedProviderCostUsd' | 'estimateCostSource'
    >
  >;

function reserveCredits(input: IntegrationReservationInput) {
  return reserveCreditsWithEstimate({
    ...input,
    estimatedProviderCostUsd: input.estimatedProviderCostUsd ?? 0,
    estimateCostSource: input.estimateCostSource ?? 'catalog_estimate',
  });
}

function quotedIdentifier(value: string) {
  return `"${value.replaceAll('"', '""')}"`;
}

function databaseUrl(name: string) {
  const url = new URL(adminUrl);
  url.pathname = `/${name}`;
  return url.toString();
}

async function fingerprint(pool: Pool) {
  const { rows } = await pool.query(
    `SELECT table_schema, table_name, column_name, data_type, is_nullable
       FROM information_schema.columns
      WHERE table_schema = 'public'
      ORDER BY table_schema, table_name, ordinal_position`,
  );
  return crypto.createHash('sha256').update(JSON.stringify(rows)).digest('hex');
}

async function migrationMetadata(pool: Pool) {
  const { rows } = await pool.query(
    'SELECT hash, created_at FROM "drizzle"."__drizzle_migrations" ORDER BY id',
  );
  return rows;
}

async function expectUniqueViolation(action: () => Promise<unknown>) {
  await assert.rejects(action, (error: unknown) => {
    if (!error || typeof error !== 'object') return false;
    const record = error as { code?: unknown; cause?: { code?: unknown } };
    return record.code === '23505' || record.cause?.code === '23505';
  });
}

async function runAssertions() {
  process.env.DATABASE_URL = databaseUrl(databaseName);
  const { withTestDb, closeDefaultDb } = await import('../src/db/client');
  const { db, pool } = createPostgresDb(databaseUrl(databaseName));
  try {
    await withTestDb(db as unknown as Database, async () => {
      const [user] = await db
        .insert(users)
        .values({
          workosUserId: `integration-${databaseName}`,
          email: `${databaseName}@example.test`,
        })
        .returning();
      assert.ok(user);
      await runModelPerformanceAssertions(user.id);
      await runFreeSpendAttributionAssertions();
      await runPricingOverrunCapAssertions(databaseName);

      // Admission is serialized on the user row with no overdraft grace.
      await db.insert(creditLedger).values({
        userId: user.id,
        delta: 100,
        kind: 'paid',
        reason: 'integration.reservation_grant',
        refId: databaseName,
      });

      const [splitUser] = await db
        .insert(users)
        .values({
          workosUserId: `split-${databaseName}`,
          email: `split-${databaseName}@example.test`,
        })
        .returning();
      assert.ok(splitUser);
      await db.insert(creditLedger).values([
        {
          userId: splitUser.id,
          delta: 30,
          kind: 'free',
          reason: 'integration.split_grant',
          refId: `${databaseName}:free`,
        },
        {
          userId: splitUser.id,
          delta: 50,
          kind: 'paid',
          reason: 'integration.split_grant',
          refId: `${databaseName}:paid`,
        },
      ]);
      const splitAdmissions = await Promise.all([
        reserveCredits({
          requestId: `split-a-${databaseName}`,
          userId: splitUser.id,
          credits: 60,
        }),
        reserveCredits({
          requestId: `split-b-${databaseName}`,
          userId: splitUser.id,
          credits: 60,
        }),
      ]);
      assert.equal(
        splitAdmissions.filter((result) => result.ok).length,
        1,
        'concurrent split-pool reservations serialize against the combined balance',
      );
      const splitAdmission = splitAdmissions.find((result) => result.ok);
      assert.ok(splitAdmission?.ok);
      assert.equal(splitAdmission.reservation.reservedFreeCredits, 30);
      assert.equal(splitAdmission.reservation.reservedPaidCredits, 30);

      const [legacyUser] = await db
        .insert(users)
        .values({
          workosUserId: `legacy-${databaseName}`,
          email: `legacy-${databaseName}@example.test`,
        })
        .returning();
      assert.ok(legacyUser);
      await db.insert(creditLedger).values([
        {
          userId: legacyUser.id,
          delta: 20,
          kind: 'free',
          reason: 'integration.legacy_grant',
          refId: `${databaseName}:legacy-free`,
        },
        {
          userId: legacyUser.id,
          delta: 50,
          kind: 'paid',
          reason: 'integration.legacy_grant',
          refId: `${databaseName}:legacy-paid`,
        },
      ]);
      const legacyRequestId = `legacy-pending-${databaseName}`;
      await db.insert(creditReservations).values({
        requestId: legacyRequestId,
        userId: legacyUser.id,
        kind: 'paid',
        reservedCredits: 40,
        status: 'pending',
        expiresAt: new Date(Date.now() + 60_000),
      });
      const afterLegacy = await reserveCredits({
        requestId: `legacy-next-${databaseName}`,
        userId: legacyUser.id,
        credits: 30,
      });
      assert.ok(afterLegacy.ok);
      assert.equal(afterLegacy.reservation.reservedFreeCredits, 20);
      assert.equal(
        afterLegacy.reservation.reservedPaidCredits,
        10,
        'legacy pending paid reservation reduces paid availability before split allocation',
      );

      const [negativeUser] = await db
        .insert(users)
        .values({
          workosUserId: `negative-${databaseName}`,
          email: `negative-${databaseName}@example.test`,
        })
        .returning();
      assert.ok(negativeUser);
      await db.insert(creditLedger).values([
        {
          userId: negativeUser.id,
          delta: -1,
          kind: 'free',
          reason: 'integration.legacy_deficit',
          refId: `${databaseName}:negative-free`,
        },
        {
          userId: negativeUser.id,
          delta: 100,
          kind: 'paid',
          reason: 'integration.legacy_deficit',
          refId: `${databaseName}:negative-paid`,
        },
      ]);
      const negativeAdmission = await reserveCredits({
        requestId: `negative-${databaseName}`,
        userId: negativeUser.id,
        credits: 1,
      });
      assert.deepEqual(
        negativeAdmission,
        { ok: false, reason: 'insufficient_credits', balance: 99, reserved: 0 },
        'legacy negative pool blocks new admission instead of being silently offset',
      );
      const admissions = await Promise.all([
        reserveCredits({
          requestId: `reserve-a-${databaseName}`,
          userId: user.id,
          kind: 'paid',
          credits: 80,
        }),
        reserveCredits({
          requestId: `reserve-b-${databaseName}`,
          userId: user.id,
          kind: 'paid',
          credits: 80,
        }),
      ]);
      assert.equal(
        admissions.filter((result) => result.ok).length,
        1,
        'only one near-empty concurrent reservation may succeed',
      );
      const admitted = admissions.find((result) => result.ok);
      assert.ok(admitted?.ok);
      const requestId = admitted.reservation.requestId;
      const cost = {
        provider: 'integration',
        modelId: 'reservation-model',
        inputUsdPerMtok: 1,
        outputUsdPerMtok: 1,
      };
      await finalizeReservation({
        requestId,
        outcome: 'settle',
        model: cost.modelId,
        provider: cost.provider,
        tokens: { inputTokens: 10, outputTokens: 10 },
        costRow: cost,
        status: 200,
        latencyMs: 1,
      });
      assert.equal(
        await finalizeReservation({
          requestId,
          outcome: 'settle',
          model: cost.modelId,
          provider: cost.provider,
          tokens: { inputTokens: 10, outputTokens: 10 },
          costRow: cost,
          status: 200,
          latencyMs: 1,
        }),
        'already_terminal',
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditReservations)
            .where(eq(creditReservations.requestId, requestId))
        ).length,
        1,
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditLedger)
            .where(
              and(
                eq(creditLedger.reason, 'ai_usage'),
                eq(creditLedger.refId, `${requestId}:paid`),
              ),
            )
        ).length,
        1,
        'settlement retries must create one ledger charge',
      );
      const [underReservationDebit] = await db
        .select()
        .from(creditLedger)
        .where(
          and(
            eq(creditLedger.reason, 'ai_usage'),
            eq(creditLedger.refId, `${requestId}:paid`),
          ),
        );
      assert.ok(underReservationDebit);
      assert.equal(
        underReservationDebit.delta,
        -1,
        'settlement charges measured cost below the reserved amount',
      );
      assert.equal(
        (await db.select().from(usage).where(eq(usage.requestId, requestId)))
          .length,
        1,
        'settlement retries must create one usage row',
      );
      assert.deepEqual(
        await reserveCredits({
          requestId,
          userId: user.id,
          kind: 'paid',
          credits: 80,
        }),
        {
          ok: false,
          reason: 'request_already_reserved',
          balance: 0,
          reserved: 80,
        },
        'a settled execution identity must never authorize more upstream work',
      );

      const [billingUser] = await db
        .insert(users)
        .values({
          workosUserId: `billing-${databaseName}`,
          email: `billing-${databaseName}@example.test`,
        })
        .returning();
      assert.ok(billingUser);
      await db.insert(creditLedger).values({
        userId: billingUser.id,
        delta: 10,
        kind: 'paid',
        reason: 'integration.billing_grant',
        refId: databaseName,
      });
      const exactRequestId = `exact-cost-${databaseName}`;
      assert.equal(
        (
          await reserveCredits({
            requestId: exactRequestId,
            userId: billingUser.id,
            credits: 1,
          })
        ).ok,
        true,
      );
      await finalizeReservation({
        requestId: exactRequestId,
        outcome: 'settle',
        model: 'reported-cost-model',
        provider: 'openrouter',
        routeSlot: 'reported-cost',
        tokens: { inputTokens: 1, outputTokens: 1 },
        providerCostUsd: CREDIT_USD / MARKUP / 2,
        status: 200,
        latencyMs: 1,
      });
      const [exactUsage] = await db
        .select()
        .from(usage)
        .where(eq(usage.requestId, exactRequestId));
      assert.ok(exactUsage);
      assert.equal(exactUsage.costCredits, 1);
      assert.equal(exactUsage.upstreamCostSource, 'provider_reported');
      assert.equal(exactUsage.costOverrun, false);

      const exactCatalogId = `exact-catalog-${databaseName}`;
      assert.equal(
        (
          await reserveCredits({
            requestId: exactCatalogId,
            userId: billingUser.id,
            credits: 1,
          })
        ).ok,
        true,
      );
      await finalizeReservation({
        requestId: exactCatalogId,
        outcome: 'settle',
        model: 'exact-catalog-model',
        provider: 'integration',
        routeSlot: 'exact-catalog',
        tokens: { inputTokens: 1, outputTokens: 1 },
        costRow: {
          provider: 'integration',
          modelId: 'exact-catalog-model',
          inputUsdPerMtok: 0.1,
          outputUsdPerMtok: 0.1,
        },
        status: 200,
        latencyMs: 1,
      });
      const [exactCatalogUsage] = await db
        .select()
        .from(usage)
        .where(eq(usage.requestId, exactCatalogId));
      assert.ok(exactCatalogUsage);
      assert.equal(exactCatalogUsage.upstreamCostSource, 'catalog_estimate');
      assert.equal(exactCatalogUsage.costOverrun, false);

      const providerOverrunId = `provider-overrun-${databaseName}`;
      const dispatchedBeforeTripId = `in-flight-${databaseName}`;
      assert.equal(
        (
          await reserveCredits({
            requestId: providerOverrunId,
            userId: billingUser.id,
            credits: 1,
          })
        ).ok,
        true,
      );
      assert.equal(
        (
          await reserveCredits({
            requestId: dispatchedBeforeTripId,
            userId: billingUser.id,
            credits: 1,
          })
        ).ok,
        true,
      );
      await finalizeReservation({
        requestId: providerOverrunId,
        outcome: 'settle',
        model: 'provider-overrun-model',
        provider: 'openrouter',
        routeSlot: 'provider-overrun',
        tokens: { inputTokens: 10, outputTokens: 10 },
        providerCostUsd: 1,
        status: 200,
        latencyMs: 1,
      });
      assert.equal(
        await isRouteTripped(
          'provider-overrun',
          'openrouter',
          'provider-overrun-model',
        ),
        true,
      );
      const [providerOverrunUsage] = await db
        .select()
        .from(usage)
        .where(eq(usage.requestId, providerOverrunId));
      assert.ok(providerOverrunUsage);
      assert.equal(providerOverrunUsage.costOverrun, true);
      assert.equal(
        providerOverrunUsage.upstreamCostSource,
        'provider_reported',
      );
      assert.equal(
        providerOverrunUsage.upstreamCostMicrocents,
        100_000_000,
        'full provider cost remains recorded despite the capped user debit',
      );
      await finalizeReservation({
        requestId: dispatchedBeforeTripId,
        outcome: 'settle',
        model: 'provider-overrun-model',
        provider: 'openrouter',
        routeSlot: 'provider-overrun',
        tokens: { inputTokens: 1, outputTokens: 1 },
        providerCostUsd: CREDIT_USD / MARKUP / 2,
        status: 200,
        latencyMs: 1,
      });
      const [inFlightUsage] = await db
        .select()
        .from(usage)
        .where(eq(usage.requestId, dispatchedBeforeTripId));
      assert.ok(inFlightUsage);
      assert.equal(
        inFlightUsage.costCredits,
        1,
        'already-dispatched work may still settle after the breaker trips',
      );

      const catalogOverrunId = `catalog-overrun-${databaseName}`;
      assert.equal(
        (
          await reserveCredits({
            requestId: catalogOverrunId,
            userId: billingUser.id,
            credits: 1,
          })
        ).ok,
        true,
      );
      await finalizeReservation({
        requestId: catalogOverrunId,
        outcome: 'settle',
        model: 'catalog-overrun-model',
        provider: 'integration',
        routeSlot: 'catalog-overrun',
        tokens: { inputTokens: 1_000_000, outputTokens: 0 },
        costRow: {
          provider: 'integration',
          modelId: 'catalog-overrun-model',
          inputUsdPerMtok: 1,
          outputUsdPerMtok: 0,
        },
        status: 200,
        latencyMs: 1,
      });
      const [catalogUsage] = await db
        .select()
        .from(usage)
        .where(eq(usage.requestId, catalogOverrunId));
      assert.ok(catalogUsage);
      assert.equal(catalogUsage.costOverrun, true);
      assert.equal(catalogUsage.upstreamCostSource, 'catalog_estimate');
      assert.equal(catalogUsage.upstreamCostMicrocents, 100_000_000);
      assert.equal(
        catalogUsage.costCredits,
        1,
        'customer debit remains capped at the reserved allocation',
      );
      assert.equal(
        await isRouteTripped(
          'catalog-overrun',
          'integration',
          'catalog-overrun-model',
        ),
        true,
      );

      await assert.rejects(
        reenableRouteBreaker({
          actorUserId: '22222222-2222-2222-2222-222222222222',
          routeSlot: 'provider-overrun',
          provider: 'openrouter',
          modelId: 'provider-overrun-model',
        }),
        'audit insert failure must abort breaker re-enable',
      );
      assert.equal(
        await isRouteTripped(
          'provider-overrun',
          'openrouter',
          'provider-overrun-model',
        ),
        true,
        'failed audit insert rolls back breaker deletion',
      );
      await reenableRouteBreaker({
        actorUserId: billingUser.id,
        routeSlot: 'provider-overrun',
        provider: 'openrouter',
        modelId: 'provider-overrun-model',
      });
      assert.equal(
        await isRouteTripped(
          'provider-overrun',
          'openrouter',
          'provider-overrun-model',
        ),
        false,
      );
      const billingBalances = await db
        .select({ kind: creditLedger.kind, delta: creditLedger.delta })
        .from(creditLedger)
        .where(eq(creditLedger.userId, billingUser.id));
      for (const kind of ['free', 'paid']) {
        assert.ok(
          billingBalances
            .filter((entry) => entry.kind === kind)
            .reduce((sum, entry) => sum + entry.delta, 0) >= 0,
          `${kind} ledger must never go negative`,
        );
      }

      const releasedRequestId = `released-${databaseName}`;
      assert.equal(
        (
          await reserveCredits({
            requestId: releasedRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 20,
          })
        ).ok,
        true,
      );
      assert.equal(
        await finalizeReservation({
          requestId: releasedRequestId,
          outcome: 'release',
        }),
        'released',
      );
      assert.equal(
        await finalizeReservation({
          requestId: releasedRequestId,
          outcome: 'release',
        }),
        'already_terminal',
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditLedger)
            .where(
              and(
                eq(creditLedger.reason, 'ai_usage'),
                eq(creditLedger.refId, releasedRequestId),
              ),
            )
        ).length,
        0,
        'release retries must never debit',
      );
      assert.equal(
        (
          await db
            .select()
            .from(usage)
            .where(eq(usage.requestId, releasedRequestId))
        ).length,
        0,
        'release retries must never record usage',
      );
      assert.deepEqual(
        await reserveCredits({
          requestId: releasedRequestId,
          userId: user.id,
          kind: 'paid',
          credits: 20,
        }),
        {
          ok: false,
          reason: 'request_already_reserved',
          balance: 0,
          reserved: 20,
        },
        'a released execution identity must never authorize more upstream work',
      );

      const resizeRequestId = `resize-${databaseName}`;
      assert.equal(
        (
          await reserveCredits({
            requestId: resizeRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 20,
          })
        ).ok,
        true,
      );
      const resized = await resizeReservation(resizeRequestId, 90);
      assert.ok(resized.ok);
      assert.equal(resized.reservation.reservedCredits, 90);
      assert.deepEqual(await resizeReservation(resizeRequestId, 110), {
        ok: false,
        reason: 'insufficient_credits',
        balance: 99,
        reserved: 0,
      });
      assert.equal(
        await finalizeReservation({
          requestId: resizeRequestId,
          outcome: 'release',
        }),
        'released',
      );
      assert.deepEqual(await resizeReservation(resizeRequestId, 20), {
        ok: false,
        reason: 'request_already_reserved',
        balance: 0,
        reserved: 90,
      });

      const terminalRaceRequestId = `terminal-race-${databaseName}`;
      assert.equal(
        (
          await reserveCredits({
            requestId: terminalRaceRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 20,
          })
        ).ok,
        true,
      );
      const terminalRace = await Promise.all([
        finalizeReservation({
          requestId: terminalRaceRequestId,
          outcome: 'settle',
          model: cost.modelId,
          provider: cost.provider,
          tokens: { inputTokens: 10, outputTokens: 10 },
          costRow: cost,
          status: 200,
          latencyMs: 1,
        }),
        finalizeReservation({
          requestId: terminalRaceRequestId,
          outcome: 'release',
        }),
      ]);
      assert.equal(
        terminalRace.filter((result) => result === 'already_terminal').length,
        1,
        'settle/release race must have one terminal winner',
      );
      const [terminalRaceReservation] = await db
        .select()
        .from(creditReservations)
        .where(eq(creditReservations.requestId, terminalRaceRequestId));
      assert.ok(terminalRaceReservation);
      const terminalRaceCharges = await db
        .select()
        .from(creditLedger)
        .where(
          and(
            eq(creditLedger.reason, 'ai_usage'),
            or(
              eq(creditLedger.refId, `${terminalRaceRequestId}:free`),
              eq(creditLedger.refId, `${terminalRaceRequestId}:paid`),
            ),
          ),
        );
      const terminalRaceUsage = await db
        .select()
        .from(usage)
        .where(eq(usage.requestId, terminalRaceRequestId));
      assert.ok(
        terminalRaceReservation.status === 'settled' ||
          terminalRaceReservation.status === 'released',
      );
      assert.equal(
        terminalRaceCharges.length,
        terminalRaceReservation.status === 'settled' ? 1 : 0,
      );
      assert.equal(
        terminalRaceUsage.length,
        terminalRaceReservation.status === 'settled' ? 1 : 0,
      );

      const lockRaceRequestId = `lock-race-${databaseName}`;
      assert.equal(
        (
          await reserveCredits({
            requestId: lockRaceRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 20,
          })
        ).ok,
        true,
      );
      const userLock = await pool.connect();
      try {
        await userLock.query('BEGIN');
        await userLock.query('SELECT id FROM users WHERE id = $1 FOR UPDATE', [
          user.id,
        ]);
        const finalization = finalizeReservation({
          requestId: lockRaceRequestId,
          outcome: 'settle',
          model: cost.modelId,
          provider: cost.provider,
          tokens: { inputTokens: 10, outputTokens: 10 },
          costRow: cost,
          status: 200,
          latencyMs: 1,
        });
        const admission = reserveCredits({
          requestId: lockRaceRequestId,
          userId: user.id,
          kind: 'paid',
          credits: 20,
        });

        for (let attempt = 0; attempt < 50; attempt += 1) {
          const { rows } = await pool.query(
            `select count(*)::int as count from pg_stat_activity
             where datname = current_database() and wait_event_type = 'Lock'`,
          );
          if (rows[0]?.count >= 2) break;
          await new Promise((resolve) => setTimeout(resolve, 10));
          if (attempt === 49)
            assert.fail(
              'admission and finalization did not both reach the user lock',
            );
        }

        const reservationProbe = await pool.connect();
        try {
          await reservationProbe.query('BEGIN');
          await reservationProbe.query(
            'SELECT request_id FROM credit_reservations WHERE request_id = $1 FOR UPDATE NOWAIT',
            [lockRaceRequestId],
          );
          await reservationProbe.query('ROLLBACK');
        } finally {
          reservationProbe.release();
        }
        await userLock.query('COMMIT');
        const [finalizationResult, admissionResult] = await Promise.all([
          finalization,
          admission,
        ]);
        assert.equal(finalizationResult, 'settled');
        assert.deepEqual(admissionResult, {
          ok: false,
          reason: 'request_already_reserved',
          balance: 0,
          reserved: 20,
        });
      } finally {
        await userLock.query('ROLLBACK').catch(() => undefined);
        userLock.release();
      }

      const reconciliationNow = new Date();
      const staleRequestIds = [1, 2, 3].map(
        (index) => `stale-${index}-${databaseName}`,
      );
      const freshRequestId = `fresh-${databaseName}`;
      for (const staleRequestId of staleRequestIds) {
        assert.equal(
          (
            await reserveCredits({
              requestId: staleRequestId,
              userId: user.id,
              kind: 'paid',
              credits: 10,
              now: new Date(reconciliationNow.getTime() - 10 * 60_000),
            })
          ).ok,
          true,
        );
      }
      assert.equal(
        (
          await reserveCredits({
            requestId: freshRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 10,
            now: reconciliationNow,
          })
        ).ok,
        true,
      );
      assert.deepEqual(
        await reconcileStaleReservations(2, reconciliationNow),
        { released: 2 },
        'first bounded reconciliation page releases two stale rows',
      );
      assert.deepEqual(
        await reconcileStaleReservations(2, reconciliationNow),
        { released: 1 },
        'second page releases the remaining stale row',
      );
      assert.deepEqual(
        await reconcileStaleReservations(2, reconciliationNow),
        { released: 0 },
        'repeat reconciliation is idempotent',
      );
      const reconciliationRows = await db
        .select()
        .from(creditReservations)
        .where(eq(creditReservations.userId, user.id));
      assert.equal(
        reconciliationRows.find((row) => row.requestId === freshRequestId)
          ?.status,
        'pending',
        'fresh reservations must be skipped',
      );
      assert.ok(
        staleRequestIds.every(
          (staleRequestId) =>
            reconciliationRows.find((row) => row.requestId === staleRequestId)
              ?.status === 'released',
        ),
      );

      function integrationAiRequest(content: string) {
        return new Request('https://api.nvm.fyi/v1/chat/completions', {
          method: 'POST',
          headers: {
            'content-type': 'application/json',
            'x-nevermind-ai-model': 'smart',
          },
          body: JSON.stringify({ messages: [{ role: 'user', content }] }),
        });
      }

      async function integrationRequestHash(content: string) {
        const request = integrationAiRequest(content);
        return aiRequestHash(
          request,
          new Uint8Array(await request.arrayBuffer()),
        );
      }

      const admissionKey = `admission-${databaseName}`;
      const admissionHash = await integrationRequestHash('same request');
      const admissionsForSameKey = await Promise.all([
        handleDedup(
          admissionKey,
          user.id,
          admissionHash,
          `admission-a-${databaseName}`,
        ),
        handleDedup(
          admissionKey,
          user.id,
          admissionHash,
          `admission-b-${databaseName}`,
        ),
      ]);
      assert.equal(
        admissionsForSameKey.filter((result) => result === undefined).length,
        1,
        'same-key same-hash admission has one winner',
      );
      assert.equal(
        admissionsForSameKey.filter(
          (result) => result instanceof Response && result.status === 409,
        ).length,
        1,
        'same-key same-hash admission rejects concurrent execution',
      );

      const activeClaimRequestId = `active-claim-${databaseName}`;
      const activeClaimKey = `active-claim-key-${databaseName}`;
      const activeClaimHash = await integrationRequestHash('active claim');
      assert.equal(
        await handleDedup(
          activeClaimKey,
          user.id,
          activeClaimHash,
          activeClaimRequestId,
        ),
        undefined,
      );
      assert.equal(
        (
          await reserveCredits({
            requestId: activeClaimRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 5,
          })
        ).ok,
        true,
      );
      await db
        .update(requestDedup)
        .set({
          createdAt: new Date(Date.now() - 8 * 60_000),
        })
        .where(
          and(
            eq(requestDedup.userId, user.id),
            eq(requestDedup.idempotencyKey, activeClaimKey),
          ),
        );
      const activeClaimRetry = await handleDedup(
        activeClaimKey,
        user.id,
        activeClaimHash,
        `active-claim-retry-${databaseName}`,
      );
      assert.ok(activeClaimRetry instanceof Response);
      assert.equal(
        activeClaimRetry.status,
        409,
        'a pending reservation prevents stale claim reclaim',
      );
      assert.equal(
        await finalizeReservation({
          requestId: activeClaimRequestId,
          outcome: 'release',
          dedup: {
            userId: user.id,
            idempotencyKey: activeClaimKey,
            requestHash: activeClaimHash,
            status: 'failed',
          },
        }),
        'released',
      );

      const expiredClaimRequestId = `expired-claim-${databaseName}`;
      const expiredClaimKey = `expired-claim-key-${databaseName}`;
      const expiredClaimHash = await integrationRequestHash('expired claim');
      assert.equal(
        await handleDedup(
          expiredClaimKey,
          user.id,
          expiredClaimHash,
          expiredClaimRequestId,
        ),
        undefined,
      );
      assert.equal(
        (
          await reserveCredits({
            requestId: expiredClaimRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 5,
            now: new Date(Date.now() - 10 * 60_000),
          })
        ).ok,
        true,
      );
      await db
        .update(requestDedup)
        .set({
          createdAt: new Date(Date.now() - 8 * 60_000),
        })
        .where(
          and(
            eq(requestDedup.userId, user.id),
            eq(requestDedup.idempotencyKey, expiredClaimKey),
          ),
        );
      assert.equal(
        await handleDedup(
          expiredClaimKey,
          user.id,
          expiredClaimHash,
          `expired-claim-retry-${databaseName}`,
        ),
        undefined,
        'an expired reservation is released before its stale claim is retried',
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditReservations)
            .where(eq(creditReservations.requestId, expiredClaimRequestId))
        )[0]?.status,
        'released',
      );

      const staleRaceRequestId = `stale-race-${databaseName}`;
      const staleRaceRetryId = `stale-race-retry-${databaseName}`;
      const staleRaceKey = `stale-race-key-${databaseName}`;
      const staleRaceHash = await integrationRequestHash(
        'stale settlement race',
      );
      assert.equal(
        await handleDedup(
          staleRaceKey,
          user.id,
          staleRaceHash,
          staleRaceRequestId,
        ),
        undefined,
      );
      assert.equal(
        (
          await reserveCredits({
            requestId: staleRaceRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 5,
            now: new Date(Date.now() - 10 * 60_000),
          })
        ).ok,
        true,
      );
      await db
        .update(requestDedup)
        .set({
          createdAt: new Date(Date.now() - 8 * 60_000),
        })
        .where(
          and(
            eq(requestDedup.userId, user.id),
            eq(requestDedup.idempotencyKey, staleRaceKey),
          ),
        );
      const [staleRetryResult, staleSettlementResult] = await Promise.all([
        handleDedup(staleRaceKey, user.id, staleRaceHash, staleRaceRetryId),
        finalizeReservation({
          requestId: staleRaceRequestId,
          outcome: 'settle',
          model: cost.modelId,
          provider: cost.provider,
          tokens: { inputTokens: 10, outputTokens: 10 },
          costRow: cost,
          status: 200,
          latencyMs: 1,
          dedup: {
            userId: user.id,
            idempotencyKey: staleRaceKey,
            requestHash: staleRaceHash,
            status: 'completed',
            upstreamStatus: 200,
          },
        }),
      ]);
      const [staleRaceReservation] = await db
        .select()
        .from(creditReservations)
        .where(eq(creditReservations.requestId, staleRaceRequestId));
      const [staleRaceDedup] = await db
        .select()
        .from(requestDedup)
        .where(
          and(
            eq(requestDedup.userId, user.id),
            eq(requestDedup.idempotencyKey, staleRaceKey),
          ),
        );
      const staleRaceCharges = await db
        .select()
        .from(creditLedger)
        .where(
          and(
            eq(creditLedger.reason, 'ai_usage'),
            eq(creditLedger.refId, `${staleRaceRequestId}:paid`),
          ),
        );
      const staleRaceUsage = await db
        .select()
        .from(usage)
        .where(eq(usage.requestId, staleRaceRequestId));
      if (staleRaceReservation?.status === 'settled') {
        assert.equal(staleSettlementResult, 'settled');
        assert.ok(staleRetryResult instanceof Response);
        assert.equal(staleRaceDedup?.status, 'completed');
        assert.equal(staleRaceCharges.length, 1);
        assert.equal(staleRaceUsage.length, 1);
      } else {
        assert.equal(staleRaceReservation?.status, 'released');
        assert.equal(staleSettlementResult, 'already_terminal');
        assert.equal(staleRetryResult, undefined);
        assert.equal(staleRaceDedup?.status, 'in_flight');
        assert.equal(staleRaceDedup?.requestId, staleRaceRetryId);
        assert.equal(staleRaceCharges.length, 0);
        assert.equal(staleRaceUsage.length, 0);
      }

      const reclaimedKey = `reclaimed-key-${databaseName}`;
      const formerOwner = {
        userId: user.id,
        idempotencyKey: reclaimedKey,
        requestHash: await integrationRequestHash('reclaimed claim'),
        requestId: `former-owner-${databaseName}`,
      };
      const replacementId = `replacement-owner-${databaseName}`;
      assert.equal(await handleDedup(reclaimedKey, user.id, formerOwner.requestHash, formerOwner.requestId), undefined);
      await markDedupFailed(formerOwner);
      assert.equal(await handleDedup(reclaimedKey, user.id, formerOwner.requestHash, replacementId), undefined);
      await assert.rejects(markDedupFailed(formerOwner), /Missing matching idempotency claim/);
      const [replacementClaim] = await db.select().from(requestDedup).where(
        and(eq(requestDedup.userId, user.id), eq(requestDedup.idempotencyKey, reclaimedKey)),
      );
      assert.equal(replacementClaim?.requestId, replacementId);
      assert.equal(replacementClaim?.status, 'in_flight');

      const changedHashResult = await handleDedup(
        admissionKey,
        user.id,
        await integrationRequestHash('different request'),
        `admission-changed-${databaseName}`,
      );
      assert.ok(changedHashResult instanceof Response);
      assert.equal(changedHashResult.status, 409);
      assert.equal(
        ((await changedHashResult.json()) as any).error.type,
        'idempotency_conflict',
        'same key with another hash never replays',
      );

      const atomicRequestId = `atomic-${databaseName}`;
      const atomicKey = `atomic-key-${databaseName}`;
      const atomicHash = await integrationRequestHash('atomic success');
      assert.equal(
        await handleDedup(atomicKey, user.id, atomicHash, atomicRequestId),
        undefined,
      );
      assert.equal(
        (
          await reserveCredits({
            requestId: atomicRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 5,
          })
        ).ok,
        true,
      );
      assert.equal(
        await finalizeReservation({
          requestId: atomicRequestId,
          outcome: 'settle',
          model: cost.modelId,
          provider: cost.provider,
          tokens: { inputTokens: 10, outputTokens: 10 },
          costRow: cost,
          status: 200,
          latencyMs: 1,
          dedup: {
            userId: user.id,
            idempotencyKey: atomicKey,
            requestHash: atomicHash,
            status: 'completed',
            responseJson: { result: 'cached' },
            responseHeaders: { 'content-type': 'application/json' },
            upstreamStatus: 200,
          },
        }),
        'settled',
      );
      const atomicReplay = await handleDedup(
        atomicKey,
        user.id,
        atomicHash,
        `atomic-retry-${databaseName}`,
      );
      assert.ok(atomicReplay instanceof Response);
      assert.equal(atomicReplay.status, 200);
      assert.deepEqual(await atomicReplay.json(), { result: 'cached' });
      assert.equal(
        (
          await db
            .select()
            .from(creditLedger)
            .where(
              and(
                eq(creditLedger.reason, 'ai_usage'),
                eq(creditLedger.refId, `${atomicRequestId}:paid`),
              ),
            )
        ).length,
        1,
        'committed settlement retry has one charge',
      );

      const rollbackRequestId = `rollback-${databaseName}`;
      const rollbackKey = `rollback-key-${databaseName}`;
      const rollbackHash = await integrationRequestHash('rollback');
      assert.equal(
        await handleDedup(
          rollbackKey,
          user.id,
          rollbackHash,
          rollbackRequestId,
        ),
        undefined,
      );
      assert.equal(
        (
          await reserveCredits({
            requestId: rollbackRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 5,
          })
        ).ok,
        true,
      );
      await assert.rejects(
        () =>
          finalizeReservation({
            requestId: rollbackRequestId,
            outcome: 'settle',
            model: cost.modelId,
            provider: cost.provider,
            tokens: { inputTokens: 10, outputTokens: 10 },
            costRow: cost,
            status: 200,
            latencyMs: 1,
            dedup: {
              userId: user.id,
              idempotencyKey: rollbackKey,
              requestHash: 'mismatched-hash',
              status: 'completed',
            },
          }),
        /Missing matching idempotency claim/,
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditLedger)
            .where(
              and(
                eq(creditLedger.reason, 'ai_usage'),
                eq(creditLedger.refId, `${rollbackRequestId}:paid`),
              ),
            )
        ).length,
        0,
        'failure before commit rolls back the charge',
      );
      assert.equal(
        (
          await db
            .select()
            .from(usage)
            .where(eq(usage.requestId, rollbackRequestId))
        ).length,
        0,
        'failure before commit rolls back usage',
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditReservations)
            .where(eq(creditReservations.requestId, rollbackRequestId))
        )[0]?.status,
        'pending',
      );
      assert.equal(
        (
          await db
            .select()
            .from(requestDedup)
            .where(
              and(
                eq(requestDedup.userId, user.id),
                eq(requestDedup.idempotencyKey, rollbackKey),
              ),
            )
        )[0]?.status,
        'in_flight',
      );
      assert.equal(
        await finalizeReservation({
          requestId: rollbackRequestId,
          outcome: 'release',
          dedup: {
            userId: user.id,
            idempotencyKey: rollbackKey,
            requestHash: rollbackHash,
            status: 'failed',
          },
        }),
        'released',
      );
      const [retryableRow] = await db
        .select()
        .from(requestDedup)
        .where(
          and(
            eq(requestDedup.userId, user.id),
            eq(requestDedup.idempotencyKey, rollbackKey),
          ),
        );
      assert.equal(retryableRow?.requestHash, rollbackHash);
      assert.equal(
        await handleDedup(
          rollbackKey,
          user.id,
          rollbackHash,
          `rollback-retry-${databaseName}`,
        ),
        undefined,
        'retryable failure retains and reuses the original hash',
      );

      const reconcileDedupRequestId = `reconcile-dedup-${databaseName}`;
      const reconcileDedupKey = `reconcile-dedup-key-${databaseName}`;
      const reconcileDedupHash =
        await integrationRequestHash('reconcile dedup');
      assert.equal(
        await handleDedup(
          reconcileDedupKey,
          user.id,
          reconcileDedupHash,
          reconcileDedupRequestId,
        ),
        undefined,
      );
      assert.equal(
        (
          await reserveCredits({
            requestId: reconcileDedupRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 5,
            now: new Date(Date.now() - 10 * 60_000),
          })
        ).ok,
        true,
      );
      assert.deepEqual(await reconcileStaleReservations(10), { released: 1 });
      const [reconciledDedup] = await db
        .select()
        .from(requestDedup)
        .where(
          and(
            eq(requestDedup.userId, user.id),
            eq(requestDedup.idempotencyKey, reconcileDedupKey),
          ),
        );
      assert.equal(reconciledDedup?.status, 'failed');
      assert.equal(reconciledDedup?.requestHash, reconcileDedupHash);

      const dedupRaceRequestId = `dedup-race-${databaseName}`;
      const dedupRaceKey = `dedup-race-key-${databaseName}`;
      const dedupRaceHash = await integrationRequestHash('terminal race');
      assert.equal(
        await handleDedup(
          dedupRaceKey,
          user.id,
          dedupRaceHash,
          dedupRaceRequestId,
        ),
        undefined,
      );
      assert.equal(
        (
          await reserveCredits({
            requestId: dedupRaceRequestId,
            userId: user.id,
            kind: 'paid',
            credits: 5,
          })
        ).ok,
        true,
      );
      const terminalInput = {
        requestId: dedupRaceRequestId,
        outcome: 'settle' as const,
        model: cost.modelId,
        provider: cost.provider,
        tokens: { inputTokens: 10, outputTokens: 10 },
        costRow: cost,
        status: 200,
        latencyMs: 1,
        dedup: {
          userId: user.id,
          idempotencyKey: dedupRaceKey,
          requestHash: dedupRaceHash,
          status: 'completed' as const,
          upstreamStatus: 200,
        },
      };
      const dedupTerminalRace = await Promise.all([
        finalizeReservation(terminalInput),
        finalizeReservation(terminalInput),
      ]);
      assert.equal(
        dedupTerminalRace.filter((result) => result === 'settled').length,
        1,
      );
      assert.equal(
        dedupTerminalRace.filter((result) => result === 'already_terminal')
          .length,
        1,
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditLedger)
            .where(
              and(
                eq(creditLedger.reason, 'ai_usage'),
                eq(creditLedger.refId, `${dedupRaceRequestId}:paid`),
              ),
            )
        ).length,
        1,
      );
      assert.equal(
        (
          await db
            .select()
            .from(usage)
            .where(eq(usage.requestId, dedupRaceRequestId))
        ).length,
        1,
      );
      assert.equal(
        (
          await db
            .select()
            .from(requestDedup)
            .where(
              and(
                eq(requestDedup.userId, user.id),
                eq(requestDedup.idempotencyKey, dedupRaceKey),
              ),
            )
        )[0]?.status,
        'completed',
      );

      const currentTime = new Date();
      const admissionTime = new Date(
        Date.UTC(
          currentTime.getUTCFullYear(),
          currentTime.getUTCMonth(),
          0,
          23,
          59,
          59,
          999,
        ),
      );
      const admissionMonth = `${admissionTime.getUTCFullYear()}-${String(admissionTime.getUTCMonth() + 1).padStart(2, '0')}`;
      const currentMonth = `${currentTime.getUTCFullYear()}-${String(currentTime.getUTCMonth() + 1).padStart(2, '0')}`;
      await db
        .update(freeSpendCapConfig)
        .set({ capMicrocents: 75, updatedBy: user.id, updatedAt: currentTime })
        .where(eq(freeSpendCapConfig.id, 'global'));
      try {
        async function createCapUser(label: string, paidCredits = 0) {
          const [capUser] = await db
            .insert(users)
            .values({
              workosUserId: `free-cap-${label}-${databaseName}`,
              email: `free-cap-${label}-${databaseName}@example.test`,
            })
            .returning();
          assert.ok(capUser);
          await db.insert(creditLedger).values({
            userId: capUser.id,
            delta: 10,
            kind: 'free',
            reason: 'integration.free_cap_grant',
            refId: `${databaseName}:free-cap:${label}`,
          });
          if (paidCredits > 0) {
            await db.insert(creditLedger).values({
              userId: capUser.id,
              delta: paidCredits,
              kind: 'paid',
              reason: 'integration.paid_credit_grant',
              refId: `${databaseName}:free-cap-paid:${label}`,
            });
          }
          return capUser;
        }

        const capUserA = await createCapUser('a');
        const capUserB = await createCapUser('b');
        const capRequestA = `free-cap-a-${databaseName}`;
        const capRequestB = `free-cap-b-${databaseName}`;
        const capAdmissionInput = {
          credits: 1,
          estimatedProviderCostUsd: 0.0000005,
          estimateCostSource: 'catalog_estimate' as const,
          now: admissionTime,
        };
        const concurrentCapAdmissions = await Promise.all([
          reserveCredits({
            ...capAdmissionInput,
            userId: capUserA.id,
            requestId: capRequestA,
          }),
          reserveCredits({
            ...capAdmissionInput,
            userId: capUserB.id,
            requestId: capRequestB,
          }),
        ]);
        assert.equal(
          concurrentCapAdmissions.filter((result) => result.ok).length,
          1,
          'global cap admission must serialize across different users when their combined holds exceed capacity',
        );
        const winnerIndex = concurrentCapAdmissions.findIndex(
          (result) => result.ok,
        );
        const winnerRequestId = winnerIndex === 0 ? capRequestA : capRequestB;
        const winnerUser = winnerIndex === 0 ? capUserA : capUserB;
        const losingAdmission = concurrentCapAdmissions[1 - winnerIndex];
        assert.ok(losingAdmission);
        assert.equal(
          losingAdmission.ok ? 'unexpected_success' : losingAdmission.reason,
          'free_spend_cap_reached',
        );

        const exactReplay = await reserveCredits({
          ...capAdmissionInput,
          userId: winnerUser.id,
          requestId: winnerRequestId,
          allowExistingPending: true,
        });
        assert.ok(
          exactReplay.ok,
          'an exact pending replay returns its original reservation',
        );
        await assert.rejects(
          () =>
            reserveCredits({
              ...capAdmissionInput,
              userId: winnerUser.id,
              requestId: winnerRequestId,
              estimatedProviderCostUsd: 0.0000006,
              allowExistingPending: true,
            }),
          /reused with different billing parameters/,
          'replay with a different estimate must not change the stored hold',
        );

        const resizeUser = await createCapUser('resize', 2);
        const resizeRequestId = `free-cap-resize-${databaseName}`;
        const resizeAdmission = await reserveCredits({
          ...capAdmissionInput,
          userId: resizeUser.id,
          requestId: resizeRequestId,
          estimatedProviderCostUsd: 0.00000025,
        });
        assert.ok(
          resizeAdmission.ok,
          'the remaining exact capacity admits a 25-microcent hold',
        );
        const [currentBudgetBefore] = await db
          .select()
          .from(freeSpendMonthlyBudgets)
          .where(eq(freeSpendMonthlyBudgets.monthKey, currentMonth));

        assert.equal(
          await finalizeReservation({
            requestId: winnerRequestId,
            outcome: 'settle',
            model: 'free-cap-overrun-model',
            provider: 'openrouter',
            tokens: { inputTokens: 1, outputTokens: 1 },
            providerCostUsd: 0.000001,
            status: 200,
            latencyMs: 1,
          }),
          'settled',
        );
        const [admissionBudgetAfterSettlement] = await db
          .select()
          .from(freeSpendMonthlyBudgets)
          .where(eq(freeSpendMonthlyBudgets.monthKey, admissionMonth));
        assert.ok(admissionBudgetAfterSettlement);
        assert.equal(
          admissionBudgetAfterSettlement.actualFreeCostMicrocents,
          100,
        );
        assert.equal(
          admissionBudgetAfterSettlement.reservedFreeCostMicrocents,
          25,
        );
        assert.equal(
          admissionBudgetAfterSettlement.halted,
          true,
          'free-attributed overrun halts the admission month',
        );
        const [currentBudgetAfterSettlement] = await db
          .select()
          .from(freeSpendMonthlyBudgets)
          .where(eq(freeSpendMonthlyBudgets.monthKey, currentMonth));
        assert.equal(
          currentBudgetAfterSettlement?.actualFreeCostMicrocents ?? null,
          currentBudgetBefore?.actualFreeCostMicrocents ?? null,
          'settlement after UTC rollover updates the reservation admission month, not the settlement month',
        );

        const paidOnlyResize = await resizeReservation(
          resizeRequestId,
          2,
          0,
          'catalog_estimate',
        );
        assert.ok(
          paidOnlyResize.ok,
          'a halted month can resize onto paid credits when they cover the request',
        );
        if (paidOnlyResize.ok) {
          assert.equal(paidOnlyResize.reservation.reservedFreeCredits, 0);
          assert.equal(paidOnlyResize.reservation.reservedPaidCredits, 2);
          assert.equal(paidOnlyResize.reservation.kind, 'paid');
        }
        const [budgetAfterPaidOnlyResize] = await db
          .select()
          .from(freeSpendMonthlyBudgets)
          .where(eq(freeSpendMonthlyBudgets.monthKey, admissionMonth));
        assert.equal(
          budgetAfterPaidOnlyResize?.reservedFreeCostMicrocents,
          0,
          'paid-only resize releases the prior free-spend hold',
        );
        assert.deepEqual(
          await resizeReservation(resizeRequestId, 3, 0, 'catalog_estimate'),
          {
            ok: false,
            reason: 'free_spend_cap_reached',
            balance: 12,
            reserved: 0,
          },
          'a halted month rejects a larger resize when paid credits cannot cover it',
        );
        assert.equal(
          await finalizeReservation({
            requestId: resizeRequestId,
            outcome: 'release',
          }),
          'released',
        );
        assert.equal(
          await finalizeReservation({
            requestId: resizeRequestId,
            outcome: 'release',
          }),
          'already_terminal',
        );
        const [budgetAfterRelease] = await db
          .select()
          .from(freeSpendMonthlyBudgets)
          .where(eq(freeSpendMonthlyBudgets.monthKey, admissionMonth));
        assert.ok(budgetAfterRelease);
        assert.equal(
          budgetAfterRelease.reservedFreeCostMicrocents,
          0,
          'release removes the exact hold only once',
        );
      } finally {
        await db
          .update(freeSpendCapConfig)
          .set({ capMicrocents: null, updatedBy: null, updatedAt: new Date() })
          .where(eq(freeSpendCapConfig.id, 'global'));
      }

      const rollbackMutationKey = '11111111-1111-4111-8111-111111111111';
      const originalRole = user.role;
      await pool.query(`
        CREATE FUNCTION nvm_test_fail_admin_audit() RETURNS trigger AS $$
        BEGIN
          RAISE EXCEPTION 'forced admin audit insert failure';
        END;
        $$ LANGUAGE plpgsql;
        CREATE TRIGGER nvm_test_fail_admin_audit
        BEFORE INSERT ON audit_log
        FOR EACH ROW EXECUTE FUNCTION nvm_test_fail_admin_audit();
      `);
      try {
        await assert.rejects(
          () =>
            executeAdminMutation({
              actorUserId: user.id,
              idempotencyKey: rollbackMutationKey,
              payload: { role: 'admin' },
              execute: async (tx) => {
                await tx
                  .update(users)
                  .set({ role: 'admin' })
                  .where(eq(users.id, user.id));
                await recordAuditStrict(tx, {
                  actorUserId: user.id,
                  action: 'role.changed',
                  targetType: 'user',
                  targetId: user.id,
                  meta: { role: 'admin' },
                });
                return { body: { ok: true } };
              },
            }),
          (error: unknown) => {
            let current = error;
            while (current instanceof Error) {
              if (current.message.includes('forced admin audit insert failure'))
                return true;
              current = current.cause;
            }
            return false;
          },
        );
      } finally {
        await pool.query(`
          DROP TRIGGER nvm_test_fail_admin_audit ON audit_log;
          DROP FUNCTION nvm_test_fail_admin_audit();
        `);
      }
      const [afterAuditFailureUser] = await db
        .select()
        .from(users)
        .where(eq(users.id, user.id));
      assert.equal(
        afterAuditFailureUser.role,
        originalRole,
        'audit failure rolls the role mutation back',
      );
      assert.equal(
        (
          await db
            .select()
            .from(adminMutationResults)
            .where(
              and(
                eq(adminMutationResults.actorUserId, user.id),
                eq(adminMutationResults.idempotencyKey, rollbackMutationKey),
              ),
            )
        ).length,
        0,
        'audit failure rolls the idempotency result back with the state mutation',
      );

      const tokenHash = `hash-${databaseName}`;
      await db.insert(apiTokens).values({
        userId: user.id,
        tokenHash,
        prefix: 'nvm_pat_test',
        name: 'integration',
      });
      await expectUniqueViolation(() =>
        db.insert(apiTokens).values({
          userId: user.id,
          tokenHash,
          prefix: 'nvm_pat_test',
          name: 'duplicate',
        }),
      );
      const tokenRows = await db
        .select()
        .from(apiTokens)
        .where(eq(apiTokens.tokenHash, tokenHash));
      assert.equal(
        tokenRows.length,
        1,
        'token_hash uniqueness must leave one row',
      );
      async function countTokensWithName(name: string) {
        return (
          await db.select().from(apiTokens).where(eq(apiTokens.name, name))
        ).length;
      }

      const duplicateEvent = `evt-${databaseName}`;
      const firstEvent = await db
        .insert(stripeEvents)
        .values({ eventId: duplicateEvent, type: 'integration.test' })
        .onConflictDoNothing()
        .returning();
      const secondEvent = await db
        .insert(stripeEvents)
        .values({ eventId: duplicateEvent, type: 'integration.test' })
        .onConflictDoNothing()
        .returning();
      assert.equal(firstEvent.length, 1);
      assert.equal(
        secondEvent.length,
        0,
        'stripe event idempotency must ignore duplicate event_id',
      );
      const rollbackEvent = `evt-rollback-${databaseName}`;
      await assert.rejects(
        db.transaction(async (tx) => {
          await tx
            .insert(stripeEvents)
            .values({ eventId: rollbackEvent, type: 'integration.rollback' });
          await tx.insert(creditLedger).values({
            userId: user.id,
            delta: 100,
            reason: 'integration.rollback',
            refId: rollbackEvent,
          });
          throw new Error('forced integration rollback');
        }),
      );
      assert.equal(
        (
          await db
            .select()
            .from(stripeEvents)
            .where(eq(stripeEvents.eventId, rollbackEvent))
        ).length,
        0,
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditLedger)
            .where(eq(creditLedger.refId, rollbackEvent))
        ).length,
        0,
      );

      const dedupKey = `request-${databaseName}`;
      await assert.rejects(
        db.transaction(async (tx) => {
          await tx.insert(requestDedup).values({
            userId: user.id,
            idempotencyKey: dedupKey,
            requestHash: `rollback-hash-${databaseName}`,
            requestId: `req-${databaseName}`,
          });
          throw new Error('forced request-dedup rollback');
        }),
      );
      assert.equal(
        (
          await db
            .select()
            .from(requestDedup)
            .where(
              and(
                eq(requestDedup.userId, user.id),
                eq(requestDedup.idempotencyKey, dedupKey),
              ),
            )
        ).length,
        0,
      );

      const missingUserCode = `device-missing-user-${databaseName}`;
      await db.insert(deviceCodes).values({
        code: missingUserCode,
        userId: null,
        deviceLabel: `missing-user-${databaseName}`,
        approvedAt: new Date(),
        expiresAt: new Date(Date.now() + 60_000),
      });
      assert.deepEqual(await exchangeApprovedDeviceCode(missingUserCode), {
        status: 'missing_user',
      });
      assert.equal(
        (
          await db
            .select()
            .from(deviceCodes)
            .where(eq(deviceCodes.code, missingUserCode))
        )[0]?.consumedAt,
        null,
      );
      assert.equal(
        await countTokensWithName(`missing-user-${databaseName}`),
        0,
      );

      const pendingCode = `device-pending-${databaseName}`;
      await db.insert(deviceCodes).values({
        code: pendingCode,
        deviceLabel: `pending-${databaseName}`,
        expiresAt: new Date(Date.now() + 60_000),
      });
      assert.deepEqual(await exchangeApprovedDeviceCode(pendingCode), {
        status: 'pending',
      });
      assert.equal(await countTokensWithName(`pending-${databaseName}`), 0);

      const expiredConsumedCode = `device-expired-consumed-${databaseName}`;
      await db.insert(deviceCodes).values({
        code: expiredConsumedCode,
        userId: user.id,
        deviceLabel: `expired-consumed-${databaseName}`,
        approvedAt: new Date(),
        consumedAt: new Date(),
        expiresAt: new Date(Date.now() - 60_000),
      });
      assert.deepEqual(await exchangeApprovedDeviceCode(expiredConsumedCode), {
        status: 'expired',
      });
      assert.equal(
        await countTokensWithName(`expired-consumed-${databaseName}`),
        0,
      );

      const consumedCode = `device-consumed-${databaseName}`;
      await db.insert(deviceCodes).values({
        code: consumedCode,
        userId: user.id,
        deviceLabel: `consumed-${databaseName}`,
        approvedAt: new Date(),
        consumedAt: new Date(),
        expiresAt: new Date(Date.now() + 60_000),
      });
      assert.deepEqual(await exchangeApprovedDeviceCode(consumedCode), {
        status: 'consumed',
      });
      assert.equal(await countTokensWithName(`consumed-${databaseName}`), 0);

      const rollbackCode = `device-rollback-${databaseName}`;
      const rollbackLabel = `rollback-${databaseName}`;
      await db.insert(deviceCodes).values({
        code: rollbackCode,
        userId: user.id,
        deviceLabel: rollbackLabel,
        approvedAt: new Date(),
        expiresAt: new Date(Date.now() + 60_000),
      });
      await assert.rejects(
        exchangeApprovedDeviceCode(rollbackCode, {
          createTokenInTransaction: async (tx, userId, name) => {
            await createApiToken(userId, name, tx);
            throw new Error('forced device token failure after insert');
          },
        }),
        /forced device token failure after insert/,
      );
      assert.equal(
        (
          await db
            .select()
            .from(deviceCodes)
            .where(eq(deviceCodes.code, rollbackCode))
        )[0]?.consumedAt,
        null,
        'failed token creation must roll back code consumption',
      );
      assert.equal(
        await countTokensWithName(rollbackLabel),
        0,
        'failed token creation must roll back the inserted token',
      );
      assert.equal(
        (await exchangeApprovedDeviceCode(rollbackCode)).status,
        'ok',
        'a rolled-back code must remain retryable',
      );
      assert.equal(await countTokensWithName(rollbackLabel), 1);

      const concurrentCode = `device-concurrent-${databaseName}`;
      const concurrentLabel = `concurrent-${databaseName}`;
      await db.insert(deviceCodes).values({
        code: concurrentCode,
        userId: user.id,
        deviceLabel: concurrentLabel,
        approvedAt: new Date(),
        expiresAt: new Date(Date.now() + 60_000),
      });
      const exchanges = await Promise.all([
        exchangeApprovedDeviceCode(concurrentCode),
        exchangeApprovedDeviceCode(concurrentCode),
      ]);
      assert.deepEqual(
        exchanges.map((result) => result.status).sort(),
        ['consumed', 'ok'],
        'concurrent device exchange must have one winner',
      );
      assert.equal(
        await countTokensWithName(concurrentLabel),
        1,
        'concurrent exchange must persist one token',
      );
      assert.ok(
        (
          await db
            .select()
            .from(deviceCodes)
            .where(eq(deviceCodes.code, concurrentCode))
        )[0]?.consumedAt,
      );

      await db
        .delete(appSettings)
        .where(eq(appSettings.key, 'signups_enabled'));
      process.env.INVITE_GATE_ENABLED = 'false';
      assert.equal(
        await getSignupsEnabled(),
        true,
        'absent policy row must preserve legacy open signups',
      );
      process.env.INVITE_GATE_ENABLED = 'true';
      assert.equal(
        await getSignupsEnabled(),
        false,
        'absent policy row must preserve legacy closed signups',
      );
      await db
        .insert(appSettings)
        .values({ key: 'signups_enabled', value: 'true' });
      process.env.INVITE_GATE_ENABLED = 'true';
      assert.equal(
        await getSignupsEnabled(),
        true,
        'persisted policy must override legacy flag',
      );
      await db
        .update(appSettings)
        .set({ value: 'malformed' })
        .where(eq(appSettings.key, 'signups_enabled'));
      await assert.rejects(
        () => getSignupsEnabled(),
        (error: unknown) => error instanceof SignupsPolicyError,
      );
      await db
        .delete(appSettings)
        .where(eq(appSettings.key, 'signups_enabled'));
      delete process.env.INVITE_GATE_ENABLED;

      const concurrentEmail = `concurrent-${databaseName}@example.test`;
      const concurrentInvites = await Promise.all(
        [1, 2].map(() => createInvite({ email: concurrentEmail })),
      );
      assert.equal(
        (
          await db
            .select()
            .from(invites)
            .where(eq(invites.email, concurrentEmail))
        ).length,
        1,
        'concurrent issuance must leave one active invite',
      );
      assert.equal(
        concurrentInvites.filter((item) => !item.existing).length,
        1,
        'concurrent issuance must have one creator',
      );

      const leaseInvite = await createInvite({
        email: `lease-${databaseName}@example.test`,
      });
      assert.ok(leaseInvite.invite);
      const [leaseRow] = await db
        .select()
        .from(emailOutbox)
        .where(eq(emailOutbox.inviteId, leaseInvite.invite.id));
      assert.ok(leaseRow);
      const expiredLease = new Date(Date.now() - 60_000);
      await db
        .update(emailOutbox)
        .set({
          status: 'sending',
          availableAt: expiredLease,
          leaseExpiresAt: expiredLease,
          leaseOwner: 'crashed-worker',
        })
        .where(eq(emailOutbox.id, leaseRow.id));
      const reclaimed = await leaseOutbox(10, crypto.randomUUID());
      assert.equal(
        reclaimed.some((row) => row.id === leaseRow.id),
        true,
        'expired sending lease must be reclaimable',
      );
      assert.ok(reclaimed.find((row) => row.id === leaseRow.id)?.leaseOwner);

      for (const [index, eventType] of [
        'email.bounced',
        'email.complained',
      ].entries()) {
        const recipient = `suppressed-${index}-${databaseName}@example.test`;
        const issued = await createInvite({ email: recipient });
        const [providerRow] = await db
          .select()
          .from(emailOutbox)
          .where(eq(emailOutbox.inviteId, issued.invite.id));
        const [laterRow] = await db
          .insert(emailOutbox)
          .values({
            inviteId: issued.invite.id,
            recipient,
            tokenCiphertext: 'test-token',
            idempotencyKey: `later/${databaseName}/${index}`,
          })
          .returning();
        await db
          .update(emailOutbox)
          .set({ providerMessageId: `provider-${databaseName}-${index}` })
          .where(eq(emailOutbox.id, providerRow.id));
        await processProviderEvent({
          id: `provider-event-${databaseName}-${index}`,
          type: eventType,
          messageId: `provider-${databaseName}-${index}`,
          raw: JSON.stringify({
            type: eventType,
            data: { email_id: `provider-${databaseName}-${index}` },
          }),
        });
        assert.equal(
          (
            await db
              .select()
              .from(emailSuppressions)
              .where(eq(emailSuppressions.email, recipient))
          ).length,
          1,
        );
        assert.equal(
          (
            await db
              .select()
              .from(emailOutbox)
              .where(eq(emailOutbox.id, laterRow.id))
          )[0]?.status,
          'cancelled',
        );
      }

      const deliveryEmail = `delivery-${databaseName}@example.test`;
      const deliveryInvite = await createInvite({ email: deliveryEmail });
      const [deliveryRow] = await db.select().from(emailOutbox).where(eq(emailOutbox.inviteId, deliveryInvite.invite.id));
      const providerMessageId = `provider-delivery-${databaseName}`;
      await db.update(emailOutbox).set({ status: 'sent', providerMessageId }).where(eq(emailOutbox.id, deliveryRow.id));
      const providerRaw = JSON.stringify({ type: 'email.delivered', data: { email_id: providerMessageId, to: [deliveryEmail] } });
      const providerEvent = { id: `svix-${databaseName}`, type: 'email.delivered', emails: [deliveryEmail], messageId: providerMessageId, raw: providerRaw };
      const eventRace = await Promise.all([processProviderEvent(providerEvent), processProviderEvent(providerEvent)]);
      assert.equal(eventRace.filter((result) => !result.duplicate).length, 1, 'concurrent webhook deliveries must deduplicate atomically');
      assert.equal((await db.select().from(emailOutbox).where(eq(emailOutbox.id, deliveryRow.id)))[0]?.status, 'delivered');
      const bounce = { ...providerEvent, id: `retry-${databaseName}`, type: 'email.bounced' };
      await assert.rejects(processProviderEvent({ ...bounce, emails: [deliveryEmail, 'invalid\u0000recipient'] }));
      assert.equal((await db.select().from(emailOutbox).where(eq(emailOutbox.id, deliveryRow.id)))[0]?.status, 'delivered', 'a failed suppression write must roll back the delivery update');
      assert.equal((await processProviderEvent(bounce)).duplicate, false, 'a failed transaction must leave the event retryable');
      await db.update(invites).set({ status: 'redeemed' }).where(eq(invites.id, deliveryInvite.invite.id));
      await processProviderEvent({ ...providerEvent, id: `late-${databaseName}`, type: 'email.bounced', raw: JSON.stringify({ type: 'email.bounced', data: { email_id: providerMessageId } }) });
      assert.equal((await db.select().from(invites).where(eq(invites.id, deliveryInvite.invite.id)))[0]?.status, 'redeemed');

      const redemptionEmail = `redemption-${databaseName}@example.test`;
      const redemptionInvite = await createInvite({ email: redemptionEmail });
      const intent = await createInviteIntent(redemptionInvite.token!);
      assert.ok(intent);
      const cookie = readInviteIntentCookie(intent.cookie);
      assert.ok(cookie);
      const redeemedUser = await createUserFromInviteIntent({
        intentId: cookie.id,
        nonce: cookie.nonce,
        workosUserId: `redemption-${databaseName}`,
        email: redemptionEmail,
      });
      assert.equal(redeemedUser.email, redemptionEmail);
      assert.equal(
        (
          await db
            .select()
            .from(invites)
            .where(eq(invites.id, redemptionInvite.invite.id))
        )[0]?.status,
        'redeemed',
      );
      assert.equal(
        (
          await db
            .select()
            .from(creditLedger)
            .where(eq(creditLedger.userId, redeemedUser.id))
        ).length,
        1,
      );
      await assert.rejects(
        () =>
          createUserFromInviteIntent({
            intentId: cookie.id,
            nonce: cookie.nonce,
            workosUserId: `second-${databaseName}`,
            email: redemptionEmail,
          }),
        (error: unknown) => error instanceof InviteRequiredError,
        'invite intent must be one-time',
      );

      assert.equal(
        await createInviteIntent(`unknown-${databaseName}`),
        null,
        'unknown invite tokens must be rejected',
      );

      const expiredEmail = `expired-${databaseName}@example.test`;
      const expiredInvite = await createInvite({ email: expiredEmail });
      await db
        .update(invites)
        .set({ expiresAt: new Date(Date.now() - 60_000) })
        .where(eq(invites.id, expiredInvite.invite.id));
      assert.equal(
        await createInviteIntent(expiredInvite.token!),
        null,
        'expired invite tokens must be rejected',
      );

      const disabledEmail = `disabled-${databaseName}@example.test`;
      const disabledInvite = await createInvite({ email: disabledEmail });
      await db
        .update(invites)
        .set({ status: 'cancelled' })
        .where(eq(invites.id, disabledInvite.invite.id));
      assert.equal(
        await createInviteIntent(disabledInvite.token!),
        null,
        'disabled invite tokens must be rejected',
      );

      const wrongEmail = `wrong-email-${databaseName}@example.test`;
      const wrongEmailInvite = await createInvite({ email: wrongEmail });
      const wrongEmailIntent = await createInviteIntent(
        wrongEmailInvite.token!,
      );
      assert.ok(wrongEmailIntent);
      const wrongEmailCookie = readInviteIntentCookie(wrongEmailIntent.cookie);
      assert.ok(wrongEmailCookie);
      await assert.rejects(
        () =>
          createUserFromInviteIntent({
            intentId: wrongEmailCookie.id,
            nonce: wrongEmailCookie.nonce,
            workosUserId: `wrong-email-${databaseName}`,
            email: `different-${databaseName}@example.test`,
          }),
        (error: unknown) => error instanceof InviteRequiredError,
        'an invite must not grant a different email access',
      );
      assert.equal(
        (
          await db
            .select()
            .from(authIntents)
            .where(eq(authIntents.id, wrongEmailCookie.id))
        )[0]?.consumedAt,
        null,
      );

      const redeemedStatusEmail = `redeemed-status-${databaseName}@example.test`;
      const redeemedStatusInvite = await createInvite({
        email: redeemedStatusEmail,
      });
      const redeemedStatusIntent = await createInviteIntent(
        redeemedStatusInvite.token!,
      );
      assert.ok(redeemedStatusIntent);
      const redeemedStatusCookie = readInviteIntentCookie(
        redeemedStatusIntent.cookie,
      );
      assert.ok(redeemedStatusCookie);
      await db
        .update(invites)
        .set({ status: 'redeemed', redeemedAt: new Date() })
        .where(eq(invites.id, redeemedStatusInvite.invite.id));
      await assert.rejects(
        () =>
          createUserFromInviteIntent({
            intentId: redeemedStatusCookie.id,
            nonce: redeemedStatusCookie.nonce,
            workosUserId: `redeemed-status-${databaseName}`,
            email: redeemedStatusEmail,
          }),
        (error: unknown) => error instanceof InviteRequiredError,
        'an already-redeemed invite must not grant another user access',
      );

      const raceEmail = `redemption-race-${databaseName}@example.test`;
      const raceInvite = await createInvite({ email: raceEmail });
      const raceIntents = await Promise.all([
        createInviteIntent(raceInvite.token!),
        createInviteIntent(raceInvite.token!),
      ]);
      const raceCookies = raceIntents.map((item) =>
        readInviteIntentCookie(item?.cookie || null),
      );
      assert.ok(raceCookies.every(Boolean));
      const raceResults = await Promise.allSettled(
        raceCookies.map((item, index) =>
          createUserFromInviteIntent({
            intentId: item!.id,
            nonce: item!.nonce,
            workosUserId: `redemption-race-${index}-${databaseName}`,
            email: raceEmail,
          }),
        ),
      );
      assert.equal(
        raceResults.filter((result) => result.status === 'fulfilled').length,
        1,
        'concurrent redemption of one invite must have one winner',
      );
      assert.equal(
        raceResults.filter(
          (result) =>
            result.status === 'rejected' &&
            result.reason instanceof InviteRequiredError,
        ).length,
        1,
        'the losing concurrent redemption must be rejected cleanly',
      );
      const [raceUser] = await db
        .select()
        .from(users)
        .where(eq(users.email, raceEmail));
      assert.ok(raceUser);
      assert.equal(
        (
          await db
            .select()
            .from(creditLedger)
            .where(eq(creditLedger.userId, raceUser.id))
        ).length,
        1,
        'concurrent redemption must grant credits once',
      );
      assert.equal(
        (
          await db
            .select()
            .from(authIntents)
            .where(eq(authIntents.inviteId, raceInvite.invite.id))
        ).filter((item) => item.consumedAt).length,
        1,
        'concurrent redemption must consume one intent',
      );

      const rollbackEmail = `redemption-rollback-${databaseName}@example.test`;
      const rollbackInvite = await createInvite({ email: rollbackEmail });
      const rollbackIntent = await createInviteIntent(rollbackInvite.token!);
      assert.ok(rollbackIntent);
      const rollbackCookie = readInviteIntentCookie(rollbackIntent.cookie);
      assert.ok(rollbackCookie);
      await pool.query(`
        CREATE FUNCTION nvm_test_fail_credit_grant() RETURNS trigger AS $$
        BEGIN
          RAISE EXCEPTION 'forced credit grant failure';
        END;
        $$ LANGUAGE plpgsql;
        CREATE TRIGGER nvm_test_fail_credit_grant
        BEFORE INSERT ON credit_ledger
        FOR EACH ROW EXECUTE FUNCTION nvm_test_fail_credit_grant();
      `);
      try {
        await assert.rejects(() =>
          createUserFromInviteIntent({
            intentId: rollbackCookie.id,
            nonce: rollbackCookie.nonce,
            workosUserId: `redemption-rollback-${databaseName}`,
            email: rollbackEmail,
          }),
        );
      } finally {
        await pool.query(`
          DROP TRIGGER nvm_test_fail_credit_grant ON credit_ledger;
          DROP FUNCTION nvm_test_fail_credit_grant();
        `);
      }
      assert.equal(
        (await db.select().from(users).where(eq(users.email, rollbackEmail)))
          .length,
        0,
        'failed redemption must roll back the user grant',
      );
      assert.equal(
        (
          await db
            .select()
            .from(authIntents)
            .where(eq(authIntents.id, rollbackCookie.id))
        )[0]?.consumedAt,
        null,
        'failed redemption must roll back intent consumption',
      );
      assert.notEqual(
        (
          await db
            .select()
            .from(invites)
            .where(eq(invites.id, rollbackInvite.invite.id))
        )[0]?.status,
        'redeemed',
        'failed redemption must leave the invite available',
      );
      await runAudioReservationAssertions(databaseName);
      await runAudioJourneyAssertions(db as unknown as Database, databaseName);
    });
  } finally {
    await pool.end();
    await closeDefaultDb();
  }
}

const adminPool = new Pool({ connectionString: adminUrl });
const targetUrl = databaseUrl(databaseName);
let targetPool: Pool | undefined;
let cleanupError: unknown;
let cleanupVerified = false;
let result:
  | {
      databaseName: string;
      firstFingerprint: string;
      migrationCount: number;
      assertions: string;
    }
  | undefined;
try {
  await adminPool.query(`CREATE DATABASE ${quotedIdentifier(databaseName)}`);
  await runPostgresMigrations(targetUrl);
  targetPool = new Pool({ connectionString: targetUrl });
  const firstFingerprint = await fingerprint(targetPool);
  const firstMetadata = await migrationMetadata(targetPool);
  await targetPool.end();
  targetPool = undefined;
  await runPostgresMigrations(targetUrl);
  targetPool = new Pool({ connectionString: targetUrl });
  assert.equal(
    await fingerprint(targetPool),
    firstFingerprint,
    'second migration changed schema fingerprint',
  );
  assert.deepEqual(
    await migrationMetadata(targetPool),
    firstMetadata,
    'second migration changed migration metadata',
  );
  await targetPool.end();
  targetPool = undefined;
  await runAssertions();
  result = {
    databaseName,
    firstFingerprint,
    migrationCount: firstMetadata.length,
    assertions: 'passed',
  };
} finally {
  await targetPool?.end().catch(() => {});
  await adminPool
    .query(
      `DROP DATABASE IF EXISTS ${quotedIdentifier(databaseName)} WITH (FORCE)`,
    )
    .catch((error) => {
      cleanupError = error;
    });
  if (!cleanupError) {
    const { rows } = await adminPool.query(
      'SELECT 1 FROM pg_database WHERE datname = $1',
      [databaseName],
    );
    cleanupVerified = rows.length === 0;
    if (!cleanupVerified)
      cleanupError = new Error(
        `Test database still exists after cleanup: ${databaseName}`,
      );
  }
  await adminPool.end().catch(() => {});
}
if (cleanupError) throw cleanupError;
if (!result) throw new Error('Postgres integration did not produce a result');
console.log(
  JSON.stringify({
    ...result,
    cleanup: cleanupVerified ? 'verified' : 'failed',
  }),
);
