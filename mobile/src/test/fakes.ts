/** Test doubles for the network and the keychain. */
import type { TokenStorage } from '@/auth/storage';

export const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

export const tokens = (n: number) => ({ accessToken: `access-${n}`, expiresIn: 900, refreshToken: `refresh-${n}` });

type Handler = (init: RequestInit) => Response | Promise<Response>;

/** Replaces fetch. Keys look like "POST /v1/auth/login". */
export function fakeFetch(routes: Record<string, Handler>) {
  const log: { key: string; init: RequestInit }[] = [];
  globalThis.fetch = jest.fn(async (url: string | URL | Request, init: RequestInit = {}) => {
    const key = `${init.method} ${new URL(String(url)).pathname}`;
    log.push({ key, init });
    const handler = routes[key];
    if (!handler) throw new Error(`unexpected request ${key}`);
    return handler(init);
  }) as typeof fetch;
  return {
    total: () => log.length,
    count: (key: string) => log.filter((c) => c.key === key).length,
    body: (key: string) => JSON.parse(String(log.find((c) => c.key === key)?.init.body)) as unknown,
  };
}

export function memoryStorage(initial: string | null = null): TokenStorage & { value: string | null } {
  return {
    value: initial,
    async read() {
      return this.value;
    },
    async write(token) {
      this.value = token;
    },
    async clear() {
      this.value = null;
    },
  };
}

export function secureStoreMock() {
  const items = new Map<string, string>();
  return {
    WHEN_UNLOCKED_THIS_DEVICE_ONLY: 1,
    getItemAsync: jest.fn(async (key: string) => items.get(key) ?? null),
    setItemAsync: jest.fn(async (key: string, value: string) => void items.set(key, value)),
    deleteItemAsync: jest.fn(async (key: string) => void items.delete(key)),
  };
}
