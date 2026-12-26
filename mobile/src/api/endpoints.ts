import { client, empty } from './client';
import * as s from './schemas';

const { anonymous, request, session } = client;
const house = (id: string) => `/v1/households/${encodeURIComponent(id)}`;

export const auth = {
  async register(body: { email: string; displayName: string; password: string }) {
    const result = await anonymous('POST', '/v1/auth/register', s.authSchema, body);
    await session.start(result.tokens);
    return result.user;
  },
  async login(body: { email: string; password: string }) {
    const result = await anonymous('POST', '/v1/auth/login', s.authSchema, body);
    await session.start(result.tokens);
    return result.user;
  },
  me: () => request('GET', '/v1/auth/me', s.userSchema),
  /** Signs out here even when the server cannot be reached. */
  async logout() {
    const refreshToken = await session.getRefreshToken();
    try {
      if (refreshToken) await anonymous('POST', '/v1/auth/logout', empty, { refreshToken });
    } finally {
      await session.end('user');
    }
  },
  /** Fails loudly if the server did not confirm: other devices must really be out. */
  async logoutAll() {
    await request('POST', '/v1/auth/logout-all', empty);
    await session.end('user');
  },
};

export const households = {
  list: () => request('GET', '/v1/households', s.householdsSchema),
  get: (id: string) => request('GET', house(id), s.householdSchema),
  create: (body: { name: string; currency: s.Currency }) => request('POST', '/v1/households', s.householdSchema, body),
  rename: (id: string, name: string) => request('PATCH', house(id), s.householdSchema, { name }),
  remove: (id: string) => request('DELETE', house(id), empty),
  leave: (id: string) => request('POST', `${house(id)}/leave`, empty),
  accept: (code: string) => request('POST', '/v1/invites/accept', s.householdSchema, { code }),
};

export const members = {
  list: (id: string) => request('GET', `${house(id)}/members`, s.membersSchema),
  setRole: (id: string, userId: string, role: 'owner' | 'member') =>
    request('PATCH', `${house(id)}/members/${userId}`, empty, { role }),
  remove: (id: string, userId: string) => request('DELETE', `${house(id)}/members/${userId}`, empty),
};

export const invites = {
  list: (id: string) => request('GET', `${house(id)}/invites`, s.invitesSchema),
  create: (id: string, email: string) =>
    request('POST', `${house(id)}/invites`, s.createdInviteSchema, email ? { email } : {}),
  revoke: (id: string, inviteId: string) => request('DELETE', `${house(id)}/invites/${inviteId}`, empty),
};

export const expenses = {
  list: (id: string, filters: { cursor?: string; q?: string }) => {
    const query = Object.entries(filters)
      .filter((entry): entry is [string, string] => Boolean(entry[1]))
      .map(([key, value]) => `${key}=${encodeURIComponent(value)}`)
      .join('&');
    return request('GET', `${house(id)}/expenses?${query}`, s.expensePageSchema);
  },
  get: (id: string, expenseId: string) => request('GET', `${house(id)}/expenses/${expenseId}`, s.expenseSchema),
  create: (id: string, body: s.ExpenseInput) => request('POST', `${house(id)}/expenses`, s.expenseSchema, body),
  update: (id: string, expenseId: string, body: s.ExpenseInput) =>
    request('PUT', `${house(id)}/expenses/${expenseId}`, s.expenseSchema, body),
  remove: (id: string, expenseId: string) => request('DELETE', `${house(id)}/expenses/${expenseId}`, empty),
};

export const balances = {
  get: (id: string) => request('GET', `${house(id)}/balances`, s.balancesSchema),
  settle: (id: string, body: { fromUserId: string; toUserId: string; amountCents: number }) =>
    request('POST', `${house(id)}/settlements`, s.settlementSchema, body),
};
