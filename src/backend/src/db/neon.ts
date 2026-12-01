import { Pool } from '@neondatabase/serverless';
import { drizzle } from 'drizzle-orm/neon-serverless';
import { captureBackendException } from '../lib/error-tracking';
import { log } from '../lib/log';
import { configureNeonSockets } from './neon-socket';
import * as schema from './schema';

function isAdministrativeTermination(error: unknown) {
  return (
    error instanceof Error &&
    error.message.includes(
      'terminating connection due to administrator command',
    )
  );
}

export function createNeonDb(connectionString?: string) {
  configureNeonSockets(connectionString);
  const pool = new Pool({ connectionString });
  pool.on('error', (error: unknown) => {
    if (isAdministrativeTermination(error)) {
      log.warn('neon_idle_connection_terminated', { error });
      return;
    }
    log.error('neon_pool_error', { error });
    captureBackendException(error, { source: 'neon_pool' });
  });
  return { db: drizzle(pool, { schema }), pool };
}
