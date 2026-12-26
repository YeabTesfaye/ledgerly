import { useMutation, useQueryClient } from '@tanstack/react-query';
import { router } from 'expo-router';

import { expenses } from '@/api/endpoints';
import type { ExpenseInput } from '@/api/schemas';
import { Screen } from '@/components/Screen';
import { QueryState } from '@/components/States';
import { ExpenseForm } from '@/features/ExpenseForm';
import { expenseDefaults } from '@/features/expenseSchema';
import { combine, householdKey, useHouseholdData, useHouseholdId } from '@/features/useHousehold';

export default function NewExpense() {
  const id = useHouseholdId();
  const queryClient = useQueryClient();
  const data = useHouseholdData(id);
  const create = useMutation({
    mutationFn: (input: ExpenseInput) => expenses.create(id, input),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: householdKey(id) });
      router.back();
    },
  });

  return (
    <Screen>
      <QueryState query={combine(data.me, data.household, data.members)}>
        {([me, household, { members }]) => (
          <ExpenseForm
            currency={household.currency}
            people={members}
            defaults={expenseDefaults(me.id, members.map((m) => m.userId))}
            submitLabel="Add expense"
            saving={create.isPending}
            error={create.error}
            onSubmit={(input) => create.mutate(input)}
          />
        )}
      </QueryState>
    </Screen>
  );
}
