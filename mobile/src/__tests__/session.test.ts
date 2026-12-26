import { z } from 'zod';

import { createClient } from '@/api/client';
import type { Tokens } from '@/api/schemas';
import type { TokenStorage } from '@/auth/storage';

import { fakeFetch, json, memoryStorage, tokens } from '../test/fakes';

const BASE = 'http://localhost:8088';
const thing = z.object({ ok: z.boolean() });
const unauthorized = () => json(401, { error: { code: 'unauthorized', message: 'Sign in' } });

function setup(storage: TokenStorage & { value: string | null } = memoryStorage('refresh-0')) {
  return { storage, client: createClient(() => BASE, storage) };
}

describe('token refresh', () => {
  it('runs one refresh however many requests need it', async () => {
    const calls = fakeFetch({
      'POST /v1/auth/refresh': () => json(200, tokens(1)),
      'GET /v1/things': () => json(200, { ok: true }),
    });
    const { client, storage } = setup();

    await Promise.all(Array.from({ length: 10 }, () => client.request('GET', '/v1/things', thing)));

    expect(calls.count('POST /v1/auth/refresh')).toBe(1);
    expect(calls.count('GET /v1/things')).toBe(10);
    expect(storage.value).toBe('refresh-1');
  });

  it('refreshes once after a 401 and retries with the new token', async () => {
    let served = 0;
    const calls = fakeFetch({
      'POST /v1/auth/refresh': () => json(200, tokens(2)),
      'GET /v1/things': (init) =>
        (init.headers as Record<string, string>).Authorization === 'Bearer access-2' ? json(200, { ok: true }) : (served++, unauthorized()),
    });
    const { client, storage } = setup();
    await client.session.start(tokens(1) as Tokens);

    await expect(client.request('GET', '/v1/things', thing)).resolves.toEqual({ ok: true });
    expect(served).toBe(1);
    expect(calls.count('POST /v1/auth/refresh')).toBe(1);
    expect(storage.value).toBe('refresh-2');
  });

  it('signs out and clears storage when the server detects reuse', async () => {
    fakeFetch({
      'POST /v1/auth/refresh': () => json(401, { error: { code: 'refresh_token_reused', message: 'Ended' } }),
    });
    const { client, storage } = setup();
    const onSignedOut = jest.fn();
    client.session.onSignedOut(onSignedOut);

    await expect(client.request('GET', '/v1/things', thing)).rejects.toMatchObject({ code: 'refresh_token_reused' });
    expect(onSignedOut).toHaveBeenCalledWith('security');
    expect(storage.value).toBeNull();
    expect(client.session.getAccessToken()).toBeNull();
  });

  it.each([
    ['offline', () => Promise.reject(new TypeError('Network request failed'))],
    ['a server error', () => json(503, { error: { code: 'unavailable', message: 'Down' } })],
    ['rate limiting', () => json(429, { error: { code: 'rate_limited', message: 'Slow down' } })],
  ])('keeps the session through %s', async (_name, reply) => {
    fakeFetch({ 'POST /v1/auth/refresh': reply });
    const { client, storage } = setup();
    const onSignedOut = jest.fn();
    client.session.onSignedOut(onSignedOut);

    await expect(client.session.refresh()).rejects.toBeTruthy();
    expect(onSignedOut).not.toHaveBeenCalled();
    expect(storage.value).toBe('refresh-0');
  });

  it('does not bring a session back if the user signs out mid-refresh', async () => {
    let release: (r: Response) => void = () => {};
    fakeFetch({ 'POST /v1/auth/refresh': () => new Promise<Response>((resolve) => (release = resolve)) });
    const { client, storage } = setup();

    const pending = client.session.refresh();
    await new Promise((resolve) => setTimeout(resolve, 0));
    await client.session.end('user');
    release(json(200, tokens(9)));

    await expect(pending).rejects.toBeTruthy();
    expect(storage.value).toBeNull();
    expect(client.session.getAccessToken()).toBeNull();
  });
});
