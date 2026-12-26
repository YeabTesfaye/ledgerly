import { z } from 'zod';

import { ApiError, networkError } from './errors';
import { errorSchema } from './schemas';

const TIMEOUT_MS = 15_000;

export type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
export type SendOptions = { body?: unknown; token?: string };

/** One HTTP request: no retries, no token refresh. */
export async function send<T>(
  baseUrl: string,
  method: Method,
  path: string,
  schema: z.ZodType<T>,
  { body, token }: SendOptions = {},
): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (token) headers.Authorization = `Bearer ${token}`;

  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), TIMEOUT_MS);
  let response: Response;
  let text: string;
  try {
    response = await fetch(baseUrl + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: controller.signal,
    });
    text = await response.text();
  } catch {
    throw networkError();
  } finally {
    clearTimeout(timer);
  }

  let json: unknown;
  if (text) {
    try {
      json = JSON.parse(text);
    } catch {
      throw new ApiError(response.status, 'invalid_response', 'The server sent an unexpected reply.');
    }
  }

  if (!response.ok) {
    const parsed = errorSchema.safeParse(json);
    if (!parsed.success) throw new ApiError(response.status, 'unknown', 'Something went wrong.');
    const { code, message, fields } = parsed.data.error;
    throw new ApiError(response.status, code, message, fields);
  }

  // SEC: network-response-validation
  const parsed = schema.safeParse(json);
  // The data itself is left out of the error so it cannot end up in a log.
  if (!parsed.success) {
    throw new ApiError(response.status, 'invalid_response', 'The server sent an unexpected reply.');
  }
  return parsed.data;
}
