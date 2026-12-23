import { backendVersion } from './compatibility';

export function withRequestId(res: Response, requestId: string): Response {
  res.headers.set('x-request-id', requestId);
  res.headers.set('x-nevermind-backend-version', backendVersion());
  return res;
}
