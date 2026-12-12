import type { APIRoute } from 'astro';
import { normalizeProviderRecipients, processProviderEvent, verifyProviderWebhook } from '../../../lib/email';

export const POST: APIRoute = async ({ request }) => {
  const raw = await request.text();
  if (!verifyProviderWebhook(raw, request.headers)) return new Response('Invalid signature', { status: 401 });
  let body: { id?: string; type?: string; data?: { to?: string[]; email_id?: string } };
  try { body = JSON.parse(raw); } catch { return new Response('Invalid payload', { status: 400 }); }
  const eventId = request.headers.get('svix-id');
  if (!eventId || !body.type) return new Response('Invalid event', { status: 400 });
  await processProviderEvent({ id: eventId, type: body.type, emails: normalizeProviderRecipients(body.data?.to), messageId: body.data?.email_id, raw });
  return new Response(null, { status: 204 });
};
