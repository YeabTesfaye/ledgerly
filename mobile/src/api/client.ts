import { z } from 'zod';

import { SessionManager } from '@/auth/session';
import { secureTokenStorage, type TokenStorage } from '@/auth/storage';
import { apiUrl } from '@/config';

import { ApiError } from './errors';
import { send, type Method } from './http';
import { tokensSchema } from './schemas';

/** For 204 replies, which have no body. */
export const empty = z.undefined();

export function createClient(baseUrl: () => string, storage: TokenStorage) {
  const session = new SessionManager(storage, (refreshToken) =>
    send(baseUrl(), 'POST', '/v1/auth/refresh', tokensSchema, { body: { refreshToken } }),
  );

  /** A request without credentials (register, login, logout). */
  function anonymous<T>(method: Method, path: string, schema: z.ZodType<T>, body?: unknown) {
    return send(baseUrl(), method, path, schema, { body });
  }

  /**
   * SEC: auth-auto-refresh
   * An authenticated request. On 401 it refreshes once and retries once.
   */
  async function request<T>(method: Method, path: string, schema: z.ZodType<T>, body?: unknown): Promise<T> {
    const token = session.getAccessToken() ?? (await session.refresh());
    try {
      return await send(baseUrl(), method, path, schema, { body, token });
    } catch (error) {
      if (!(error instanceof ApiError) || error.status !== 401) throw error;
      // Another request may have refreshed while this one was in the air.
      const current = session.getAccessToken();
      const next = current && current !== token ? current : await session.refresh();
      return send(baseUrl(), method, path, schema, { body, token: next });
    }
  }

  return { session, anonymous, request };
}

export const client = createClient(apiUrl, secureTokenStorage);
