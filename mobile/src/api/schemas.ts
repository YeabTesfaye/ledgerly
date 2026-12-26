/**
 * The shape of every API response. The server is not trusted blindly: a reply
 * that does not match is rejected before the UI sees it. Types are inferred
 * from the schemas, so there is one source of truth.
 */
import { z } from 'zod';

export const CURRENCIES = ['EUR', 'USD', 'GBP', 'CHF', 'CAD', 'AUD', 'NZD', 'SEK', 'NOK', 'DKK', 'CNY', 'INR', 'ETB', 'KES', 'NGN', 'ZAR'] as const;
export const CATEGORIES = ['groceries', 'rent', 'utilities', 'transport', 'dining', 'household', 'entertainment', 'other'] as const;

const id = z.guid();
const cents = z.number().int();
const role = z.enum(['owner', 'member']);

export const userSchema = z.object({ id, email: z.string(), displayName: z.string(), createdAt: z.string() });
export const tokensSchema = z.object({
  accessToken: z.string().min(1),
  expiresIn: z.number().int().positive(),
  refreshToken: z.string().min(1),
});
export const authSchema = z.object({ user: userSchema, tokens: tokensSchema });

export const householdSchema = z.object({ id, name: z.string(), currency: z.enum(CURRENCIES), role, createdAt: z.string() });
export const householdsSchema = z.object({ households: z.array(householdSchema) });

export const memberSchema = z.object({ userId: id, displayName: z.string(), email: z.string(), role, joinedAt: z.string() });
export const membersSchema = z.object({ members: z.array(memberSchema) });

export const inviteSchema = z.object({ id, email: z.string().nullable(), createdAt: z.string(), expiresAt: z.string() });
export const invitesSchema = z.object({ invites: z.array(inviteSchema) });
export const createdInviteSchema = z.object({ invite: inviteSchema, code: z.string(), emailSent: z.boolean() });

export const expenseSchema = z.object({
  id,
  description: z.string(),
  note: z.string(),
  category: z.enum(CATEGORIES),
  amountCents: cents.positive(),
  currency: z.enum(CURRENCIES),
  paidBy: id,
  splitType: z.enum(['equal', 'exact']),
  spentOn: z.string(),
  createdBy: id,
  createdAt: z.string(),
  updatedAt: z.string(),
  shares: z.array(z.object({ userId: id, amountCents: cents.nonnegative() })),
});
export const expensePageSchema = z.object({ expenses: z.array(expenseSchema), nextCursor: z.string().nullable() });

export const balancesSchema = z.object({
  currency: z.enum(CURRENCIES),
  balances: z.array(z.object({ userId: id, displayName: z.string(), netCents: cents, isMember: z.boolean() })),
  transfers: z.array(z.object({ fromUserId: id, toUserId: id, amountCents: cents.positive() })),
});

export const settlementSchema = z.object({
  id,
  fromUserId: id,
  toUserId: id,
  amountCents: cents.positive(),
  currency: z.enum(CURRENCIES),
  createdBy: id,
  createdAt: z.string(),
});
export const settlementsSchema = z.object({ settlements: z.array(settlementSchema) });

export const errorSchema = z.object({
  error: z.object({ code: z.string(), message: z.string(), fields: z.record(z.string(), z.string()).optional() }),
});

export type User = z.infer<typeof userSchema>;
export type Tokens = z.infer<typeof tokensSchema>;
export type Household = z.infer<typeof householdSchema>;
export type Member = z.infer<typeof memberSchema>;
export type Expense = z.infer<typeof expenseSchema>;
export type Category = (typeof CATEGORIES)[number];
export type Currency = (typeof CURRENCIES)[number];
export type Balances = z.infer<typeof balancesSchema>;

export type ExpenseInput = {
  description: string;
  note: string;
  category: Category;
  amountCents: number;
  currency: Currency;
  paidBy: string;
  spentOn: string;
  split:
    | { type: 'equal'; userIds: string[] }
    | { type: 'exact'; shares: { userId: string; amountCents: number }[] };
};
