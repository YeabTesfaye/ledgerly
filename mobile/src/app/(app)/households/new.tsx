import { useMutation, useQueryClient } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';

import { households } from '@/api/endpoints';
import { CURRENCIES, type Currency } from '@/api/schemas';
import { Button } from '@/components/Button';
import { Chips } from '@/components/Chips';
import { Screen } from '@/components/Screen';
import { FormError } from '@/components/States';
import { TextField } from '@/components/TextField';

export default function NewHousehold() {
  const queryClient = useQueryClient();
  const [name, setName] = useState('');
  const [currency, setCurrency] = useState<Currency>('EUR');
  const create = useMutation({
    mutationFn: households.create,
    onSuccess: async (household) => {
      await queryClient.invalidateQueries({ queryKey: ['households'] });
      router.replace({ pathname: '/households/[householdId]', params: { householdId: household.id } });
    },
  });

  return (
    <Screen>
      <TextField label="Name" value={name} onChangeText={setName} placeholder="Maple Street Flat" maxLength={60} />
      <Chips
        label="Currency"
        options={CURRENCIES.map((c) => ({ value: c, label: c }))}
        selected={[currency]}
        onToggle={setCurrency}
      />
      <FormError error={create.error} />
      <Button title="Create household" loading={create.isPending} disabled={!name.trim()}
        onPress={() => create.mutate({ name: name.trim(), currency })} />
    </Screen>
  );
}
