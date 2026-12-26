import { z } from 'zod';

import { ApiError, errorMessage } from '@/api/errors';
import { send } from '@/api/http';
import { expensePageSchema, householdsSchema } from '@/api/schemas';
import { assertSafeApiUrl, resolveApiUrl } from '@/config';

import { fakeFetch, json } from '../test/fakes';

const BASE = 'http://localhost:8088';
const household = {
  id: '0190a1b2-0000-7000-8000-000000000001',
  name: 'Flat',
  currency: 'EUR',
  role: 'owner',
  createdAt: '2026-01-01T00:00:00Z',
};

describe('response validation', () => {
  it('returns data that matches the schema', async () => {
    fakeFetch({ 'GET /v1/households': () => json(200, { households: [household] }) });
    await expect(send(BASE, 'GET', '/v1/households', householdsSchema)).resolves.toEqual({ households: [household] });
  });

  it.each([
    ['a missing field', { households: [{ ...household, role: undefined }] }],
    ['an unknown role', { households: [{ ...household, role: 'admin' }] }],
    ['an ID that is not a UUID', { households: [{ ...household, id: '1' }] }],
    ['the wrong shape', { items: [] }],
  ])('rejects %s without echoing the data', async (_name, body) => {
    fakeFetch({ 'GET /v1/households': () => json(200, body) });
    const error = await send(BASE, 'GET', '/v1/households', householdsSchema).catch((e: unknown) => e);
    expect(error).toMatchObject({ code: 'invalid_response' });
    expect((error as Error).message).not.toContain('Flat');
  });

  it('rejects money that is not a whole number of cents', () => {
    const expense = {
      id: household.id, description: 'x', note: '', category: 'other', amountCents: 10.5, currency: 'EUR',
      paidBy: household.id, splitType: 'equal', spentOn: '2026-01-01', createdBy: household.id,
      createdAt: '', updatedAt: '', shares: [],
    };
    expect(expensePageSchema.safeParse({ expenses: [expense], nextCursor: null }).success).toBe(false);
  });

  it('rejects a reply that is not JSON', async () => {
    fakeFetch({ 'GET /v1/x': () => new Response('<html>', { status: 200 }) });
    await expect(send(BASE, 'GET', '/v1/x', z.unknown())).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('turns API errors into ApiError with field messages', async () => {
    fakeFetch({
      'POST /v1/x': () =>
        json(422, { error: { code: 'validation_failed', message: 'Bad', fields: { name: 'is required' } } }),
    });
    const error = await send(BASE, 'POST', '/v1/x', z.unknown(), { body: {} }).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(errorMessage(error)).toBe('name is required');
  });
});

describe('API address', () => {
  it('requires HTTPS outside local development', () => {
    expect(assertSafeApiUrl('https://api.example.com', false)).toBe('https://api.example.com');
    expect(assertSafeApiUrl('http://192.168.1.20:8088', true)).toBe('http://192.168.1.20:8088');
    expect(() => assertSafeApiUrl('http://192.168.1.20:8088', false)).toThrow('HTTPS');
    expect(() => assertSafeApiUrl('http://api.example.com', true)).toThrow('HTTPS');
    expect(() => assertSafeApiUrl('http://172.32.0.1', true)).toThrow('HTTPS');
    expect(() => assertSafeApiUrl('http://localhost@evil.example.com', true)).toThrow();
    expect(() => assertSafeApiUrl('ftp://localhost', true)).toThrow();
  });

  it('uses the Expo host in development and nothing by default in release', () => {
    expect(resolveApiUrl(undefined, '10.0.0.5:8081', true)).toBe('http://10.0.0.5:8088');
    expect(() => resolveApiUrl(undefined, '10.0.0.5:8081', false)).toThrow('EXPO_PUBLIC_API_URL');
  });
});
