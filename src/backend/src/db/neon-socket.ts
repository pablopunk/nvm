import { neonConfig } from '@neondatabase/serverless';
import ws from 'ws';

const NEON_HOST_SUFFIX = '.neon.tech';

export function selfHostedProxyHost(connectionString: string | undefined) {
  if (!connectionString) return undefined;
  let host: string;
  try {
    host = new URL(connectionString).hostname;
  } catch {
    return undefined;
  }
  return host.endsWith(NEON_HOST_SUFFIX) ? undefined : host;
}

export function selfHostedProxyUrl(host: string, port: number | string) {
  return `${host}/v1?address=${host}:${port}`;
}

// Neon hosts accept the driver's WebSocket directly. Any other host is a
// self-hosted Postgres behind Neon's wsproxy, served over TLS at
// https://<host>/v1, which dials that same host name on its private network.
export function configureNeonSockets(connectionString: string | undefined) {
  neonConfig.webSocketConstructor = ws;
  if (!selfHostedProxyHost(connectionString)) return;
  neonConfig.wsProxy = selfHostedProxyUrl;
  neonConfig.useSecureWebSocket = true;
  neonConfig.pipelineConnect = false;
}
