import { z } from 'zod';

import { CATEGORIES, type Currency, type Expense, type ExpenseInput } from '@/api/schemas';
import { centsToInput, parseAmount, todayISO } from '@/lib/money';

function isRealDate(value: string): boolean {
  const date = new Date(`${value}T00:00:00Z`);
  return !Number.isNaN(date.getTime()) && date.toISOString().startsWith(value);
}

/** Mirrors the server rules for quick feedback. The server still checks everything. */
export const expenseForm = z
  .object({
    description: z.string().trim().min(1, 'What was it for?').max(120, 'At most 120 characters'),
    note: z.string().max(500, 'At most 500 characters'),
    amount: z.string().refine((v) => (parseAmount(v) ?? 0) > 0, 'Enter an amount such as 12.50'),
    category: z.enum(CATEGORIES),
    spentOn: z
      .string()
      .regex(/^\d{4}-\d{2}-\d{2}$/, 'Use the format YYYY-MM-DD')
      .refine(isRealDate, 'That date does not exist'),
    paidBy: z.string().min(1, 'Choose who paid'),
    splitType: z.enum(['equal', 'exact']),
    participants: z.array(z.string()),
    exact: z.record(z.string(), z.string()),
  })
  .superRefine((form, ctx) => {
    const total = parseAmount(form.amount);
    const fail = (message: string) => ctx.addIssue({ code: 'custom', path: ['participants'], message });
    if (form.participants.length === 0) return fail('Choose at least one person');
    if (form.splitType !== 'exact' || total === null) return;
    let sum = 0;
    for (const userId of form.participants) {
      const cents = parseAmount(form.exact[userId] ?? '');
      if (cents === null) return fail('Enter an amount for each person');
      sum += cents;
    }
    if (sum !== total) {
      fail(`Shares add up to ${centsToInput(sum)}, not ${centsToInput(total)}`);
    }
  });

export type ExpenseFormValues = z.infer<typeof expenseForm>;

export function toExpenseInput(form: ExpenseFormValues, currency: Currency): ExpenseInput {
  return {
    description: form.description.trim(),
    note: form.note.trim(),
    category: form.category,
    amountCents: parseAmount(form.amount)!,
    currency,
    paidBy: form.paidBy,
    spentOn: form.spentOn,
    split:
      form.splitType === 'equal'
        ? { type: 'equal', userIds: form.participants }
        : {
            type: 'exact',
            shares: form.participants.map((userId) => ({ userId, amountCents: parseAmount(form.exact[userId]!)! })),
          },
  };
}

export function expenseDefaults(userId: string, memberIds: string[], expense?: Expense): ExpenseFormValues {
  if (!expense) {
    return {
      description: '',
      note: '',
      amount: '',
      category: 'groceries',
      spentOn: todayISO(),
      paidBy: userId,
      splitType: 'equal',
      participants: memberIds,
      exact: {},
    };
  }
  return {
    description: expense.description,
    note: expense.note,
    amount: centsToInput(expense.amountCents),
    category: expense.category,
    spentOn: expense.spentOn,
    paidBy: expense.paidBy,
    splitType: expense.splitType,
    participants: expense.shares.map((s) => s.userId),
    exact: Object.fromEntries(expense.shares.map((s) => [s.userId, centsToInput(s.amountCents)])),
  };
}
