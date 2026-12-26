import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';

import { expenses } from '@/api/endpoints';
import type { ExpenseInput } from '@/api/schemas';
import { Button } from '@/components/Button';
import { Card } from '@/components/Card';
import { Screen } from '@/components/Screen';
import { FormError, QueryState } from '@/components/States';
import { Txt } from '@/components/Text';
import { ExpenseForm } from '@/features/ExpenseForm';
import { expenseDefaults } from '@/features/expenseSchema';
import { combine, householdKey, useBalances, useHouseholdData, useHouseholdId } from '@/features/useHousehold';
import { confirm } from '@/lib/confirm';
import { formatMoney } from '@/lib/money';

export default function ExpenseDetail() {
  const id = useHouseholdId();
  const { expenseId } = useLocalSearchParams<{ expenseId: string }>();
  const queryClient = useQueryClient();
  const data = useHouseholdData(id);
  const balances = useBalances(id);
  const expense = useQuery({
    queryKey: [...householdKey(id), 'expense', expenseId],
    queryFn: () => expenses.get(id, expenseId),
  });

  const done = async () => {
    router.back();
    await queryClient.invalidateQueries({ queryKey: householdKey(id) });
  };
  const update = useMutation({ mutationFn: (input: ExpenseInput) => expenses.update(id, expenseId, input), onSuccess: done });
  const remove = useMutation({ mutationFn: () => expenses.remove(id, expenseId), onSuccess: done });

  return (
    <Screen>
      <QueryState query={combine(expense, data.members, data.me)}>
        {([item, { members }, me]) => {
          const home = data.household.data;
          if (!home) return null;
          // People already on the expense stay selectable even if they left.
          const people = [...members];
          for (const b of balances.data?.balances ?? []) {
            const involved = b.userId === item.paidBy || item.shares.some((s) => s.userId === b.userId);
            if (involved && !people.some((p) => p.userId === b.userId)) {
              people.push({ userId: b.userId, displayName: b.displayName, email: '', role: 'member', joinedAt: '' });
            }
          }
          // Only a hint for the UI. The server enforces the same rule.
          const canEdit = item.createdBy === me.id || home.role === 'owner';
          if (!canEdit) {
            const nameOf = (userId: string) => people.find((p) => p.userId === userId)?.displayName ?? 'Someone';
            return (
              <Card>
                <Txt variant="title">{formatMoney(item.amountCents, item.currency)}</Txt>
                <Txt variant="heading">{item.description}</Txt>
                <Txt color="textMuted">{`${nameOf(item.paidBy)} paid on ${item.spentOn}`}</Txt>
                {item.shares.map((s) => (
                  <Txt key={s.userId}>{`${nameOf(s.userId)}: ${formatMoney(s.amountCents, item.currency)}`}</Txt>
                ))}
                {item.note ? <Txt color="textMuted">{item.note}</Txt> : null}
                <Txt variant="caption" color="textMuted">Only the person who added it, or an owner, can change it.</Txt>
              </Card>
            );
          }
          return (
            <>
              <ExpenseForm
                currency={item.currency}
                people={people}
                defaults={expenseDefaults(me.id, [], item)}
                submitLabel="Save changes"
                saving={update.isPending}
                error={update.error}
                onSubmit={(input) => update.mutate(input)}
              />
              <FormError error={remove.error} />
              <Button title="Delete expense" variant="danger" loading={remove.isPending}
                onPress={() => confirm('Delete expense?', 'Balances will change for everyone.', 'Delete', () => remove.mutate())} />
            </>
          );
        }}
      </QueryState>
    </Screen>
  );
}
