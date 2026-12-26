import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';

import { balances as balancesApi } from '@/api/endpoints';
import { Button } from '@/components/Button';
import { Card } from '@/components/Card';
import { Screen } from '@/components/Screen';
import { EmptyState, FormError, QueryState } from '@/components/States';
import { Txt } from '@/components/Text';
import { TextField } from '@/components/TextField';
import { combine, householdKey, useBalances, useHouseholdData, useHouseholdId } from '@/features/useHousehold';
import { centsToInput, formatMoney, parseAmount } from '@/lib/money';

export default function SettleUp() {
  const id = useHouseholdId();
  const data = useHouseholdData(id);
  const balances = useBalances(id);

  return (
    <Screen>
      <QueryState query={combine(balances, data.household, data.me)}>
        {([sheet, home, me]) => {
          const nameOf = (userId: string) =>
            userId === me.id ? 'You' : (sheet.balances.find((b) => b.userId === userId)?.displayName ?? 'Someone');
          const mine = sheet.transfers.filter(
            (t) => home.role === 'owner' || t.fromUserId === me.id || t.toUserId === me.id,
          );
          if (mine.length === 0) {
            return <EmptyState title="Nothing to settle" message="There are no payments for you to record." />;
          }
          return mine.map((transfer) => (
            <Payment
              // The amount is in the key so the field resets when it changes.
              key={`${transfer.fromUserId}-${transfer.toUserId}-${transfer.amountCents}`}
              householdId={id}
              title={`${nameOf(transfer.fromUserId)} → ${nameOf(transfer.toUserId)}`}
              currency={home.currency}
              {...transfer}
            />
          ));
        }}
      </QueryState>
    </Screen>
  );
}

type PaymentProps = {
  householdId: string;
  title: string;
  currency: string;
  fromUserId: string;
  toUserId: string;
  amountCents: number;
};

function Payment({ householdId, title, currency, fromUserId, toUserId, amountCents }: PaymentProps) {
  const queryClient = useQueryClient();
  const [amount, setAmount] = useState(centsToInput(amountCents));
  const cents = parseAmount(amount);
  const valid = cents !== null && cents > 0 && cents <= amountCents;
  const settle = useMutation({
    mutationFn: (value: number) => balancesApi.settle(householdId, { fromUserId, toUserId, amountCents: value }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: householdKey(householdId) }),
  });

  return (
    <Card>
      <Txt variant="heading">{title}</Txt>
      <Txt color="textMuted">{`Owed: ${formatMoney(amountCents, currency)}`}</Txt>
      <TextField label="Amount paid" value={amount} onChangeText={setAmount} keyboardType="decimal-pad"
        error={valid ? undefined : 'Enter an amount up to what is owed'} />
      <FormError error={settle.error} />
      <Button title="Record payment" loading={settle.isPending} disabled={!valid} onPress={() => valid && settle.mutate(cents)} />
    </Card>
  );
}
