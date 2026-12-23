import { and, eq, sql } from 'drizzle-orm';
import { db } from '../db/client';
import { creditReservations, requestDedup } from '../db/schema';
import { backendVersion } from './compatibility';
import { finalizeReservation } from './credit-reservations';
import { withRequestId } from './request-response';

const DEDUP_STALE_MS = 7 * 60 * 1000;

export type DedupClaim = {
  userId: string;
  idempotencyKey: string;
  requestId: string;
  requestHash: string;
};

export async function markDedupFailed(claim?: DedupClaim) {
  if (!claim) return;
  const [updated] = await db
    .update(requestDedup)
    .set({ status: 'failed', completedAt: new Date() })
    .where(
      and(
        eq(requestDedup.userId, claim.userId),
        eq(requestDedup.idempotencyKey, claim.idempotencyKey),
        eq(requestDedup.requestId, claim.requestId),
        eq(requestDedup.requestHash, claim.requestHash),
        eq(requestDedup.status, 'in_flight'),
      ),
    )
    .returning({ id: requestDedup.id });
  if (!updated) {
    throw new Error(`Missing matching idempotency claim ${claim.requestId}`);
  }
}

export async function handleDedup(
  idempotencyKey: string,
  userId: string,
  requestHash: string,
  requestId: string,
): Promise<Response | undefined> {
  const [inserted] = await db
    .insert(requestDedup)
    .values({
      userId,
      idempotencyKey,
      requestHash,
      status: 'in_flight',
      requestId,
    })
    .onConflictDoNothing()
    .returning();

  if (inserted) return undefined;

  const [existing] = await db
    .select()
    .from(requestDedup)
    .where(
      and(
        eq(requestDedup.userId, userId),
        eq(requestDedup.idempotencyKey, idempotencyKey),
      ),
    )
    .limit(1);

  if (!existing) {
    return withRequestId(
      Response.json(
        {
          error: {
            type: 'idempotency_conflict',
            message: 'Idempotency claim is unavailable',
          },
        },
        { status: 409 },
      ),
      requestId,
    );
  }

  if (existing.requestHash !== requestHash) {
    return withRequestId(
      Response.json(
        {
          error: {
            type: 'idempotency_conflict',
            message: 'Idempotency key was used for a different request',
          },
        },
        { status: 409 },
      ),
      requestId,
    );
  }

  if (existing.status === 'completed') {
    if (existing.responseJson !== null) {
      return replayDedupResponse(existing, requestId);
    }
    return withRequestId(
      Response.json(
        {
          error: {
            type: 'idempotency_conflict',
            message: 'Request already processed',
          },
        },
        { status: 409 },
      ),
      requestId,
    );
  }

  if (existing.status === 'in_flight') {
    const createdAt = new Date(existing.createdAt).getTime();
    if (Date.now() - createdAt > DEDUP_STALE_MS) {
      const [reservation] = existing.requestId
        ? await db
            .select({
              status: creditReservations.status,
              expiresAt: creditReservations.expiresAt,
            })
            .from(creditReservations)
            .where(eq(creditReservations.requestId, existing.requestId))
            .limit(1)
        : [];
      if (reservation?.status === 'pending') {
        if (new Date(reservation.expiresAt).getTime() > Date.now()) {
          return withRequestId(
            Response.json(
              {
                error: {
                  type: 'idempotency_conflict',
                  message: 'Request reservation is still active',
                },
              },
              { status: 409 },
            ),
            requestId,
          );
        }
        const release = await finalizeReservation({
          requestId: existing.requestId!,
          outcome: 'release',
          expectedExpiredAtBefore: new Date(),
          dedup: {
            userId,
            idempotencyKey,
            requestHash,
            status: 'failed',
          },
        });
        if (release === 'not_expired') {
          return withRequestId(
            Response.json(
              {
                error: {
                  type: 'idempotency_conflict',
                  message: 'Request reservation is still active',
                },
              },
              { status: 409 },
            ),
            requestId,
          );
        }
        return handleDedup(idempotencyKey, userId, requestHash, requestId);
      }
      const [reclaimed] = await db
        .update(requestDedup)
        .set({
          status: 'in_flight',
          requestId,
          createdAt: new Date(),
          responseJson: null,
          responseHeaders: null,
          upstreamStatus: null,
          completedAt: null,
        })
        .where(
          and(
            eq(requestDedup.id, existing.id),
            eq(requestDedup.requestId, existing.requestId!),
            eq(requestDedup.requestHash, requestHash),
            eq(requestDedup.status, 'in_flight'),
            sql`not exists (
          select 1
          from ${creditReservations}
          where ${creditReservations.requestId} = ${existing.requestId}
            and ${creditReservations.status} = 'pending'
        )`,
          ),
        )
        .returning();
      if (!reclaimed) {
        return withRequestId(
          Response.json(
            {
              error: {
                type: 'idempotency_conflict',
                message: 'Request already reclaimed',
              },
            },
            { status: 409 },
          ),
          requestId,
        );
      }
      return undefined;
    }
    return withRequestId(
      Response.json(
        {
          error: {
            type: 'idempotency_conflict',
            message: 'Request already in progress',
          },
        },
        { status: 409 },
      ),
      requestId,
    );
  }

  const [reclaimed] = await db
    .update(requestDedup)
    .set({
      status: 'in_flight',
      requestId,
      createdAt: new Date(),
      responseJson: null,
      responseHeaders: null,
      upstreamStatus: null,
      completedAt: null,
    })
    .where(
      and(
        eq(requestDedup.id, existing.id),
        eq(requestDedup.requestId, existing.requestId!),
        eq(requestDedup.requestHash, requestHash),
        eq(requestDedup.status, 'failed'),
      ),
    )
    .returning({ id: requestDedup.id });
  if (reclaimed) return undefined;
  return withRequestId(
    Response.json(
      {
        error: {
          type: 'idempotency_conflict',
          message: 'Request already reclaimed',
        },
      },
      { status: 409 },
    ),
    requestId,
  );
}

function replayDedupResponse(
  existing: typeof requestDedup.$inferSelect,
  requestId: string,
): Response {
  const headers = new Headers();
  if (
    existing.responseHeaders &&
    typeof existing.responseHeaders === 'object'
  ) {
    for (const [key, value] of Object.entries(
      existing.responseHeaders as Record<string, unknown>,
    )) {
      headers.set(key, String(value));
    }
  }
  headers.set('x-request-id', requestId);
  headers.set('x-nevermind-backend-version', backendVersion());
  return new Response(JSON.stringify(existing.responseJson), {
    status: existing.upstreamStatus ?? 200,
    headers,
  });
}
