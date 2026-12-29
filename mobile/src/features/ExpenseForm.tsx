import { zodResolver } from '@hookform/resolvers/zod';
import { Controller, useForm, useWatch } from 'react-hook-form';

import { CATEGORIES, type Currency, type ExpenseInput } from '@/api/schemas';
import { Button } from '@/components/Button';
import { Chips } from '@/components/Chips';
import { FormError } from '@/components/States';
import { TextField } from '@/components/TextField';

import { expenseForm, toExpenseInput, type ExpenseFormValues } from './expenseSchema';

type Props = {
  currency: Currency;
  people: { userId: string; displayName: string }[];
  defaults: ExpenseFormValues;
  submitLabel: string;
  saving: boolean;
  error: unknown;
  onSubmit: (input: ExpenseInput) => void;
};

export function ExpenseForm({ currency, people, defaults, submitLabel, saving, error, onSubmit }: Props) {
  const { control, handleSubmit } = useForm({ resolver: zodResolver(expenseForm), defaultValues: defaults });
  const [splitType, participants] = useWatch({ control, name: ['splitType', 'participants'] });
  const options = people.map((p) => ({ value: p.userId, label: p.displayName }));

  const text = (name: 'description' | 'amount' | 'spentOn' | 'note', label: string, extra: object = {}) => (
    <Controller
      control={control}
      name={name}
      render={({ field, fieldState }) => (
        <TextField label={label} value={field.value} onChangeText={field.onChange} onBlur={field.onBlur}
          error={fieldState.error?.message} {...extra} />
      )}
    />
  );

  return (
    <>
      {text('description', 'Description', { maxLength: 120 })}
      {text('amount', `Amount (${currency})`, { keyboardType: 'decimal-pad', placeholder: '0.00' })}
      {text('spentOn', 'Date', { placeholder: 'YYYY-MM-DD', maxLength: 10 })}
      <Controller
        control={control}
        name="category"
        render={({ field }) => (
          <Chips label="Category" options={CATEGORIES.map((c) => ({ value: c, label: c.charAt(0).toUpperCase() + c.slice(1) }))}
            selected={[field.value]} onToggle={field.onChange} />
        )}
      />
      <Controller
        control={control}
        name="paidBy"
        render={({ field, fieldState }) => (
          <Chips label="Paid by" options={options} selected={[field.value]} onToggle={field.onChange}
            error={fieldState.error?.message} />
        )}
      />
      <Controller
        control={control}
        name="splitType"
        render={({ field }) => (
          <Chips label="Split" options={[{ value: 'equal', label: 'Equally' }, { value: 'exact', label: 'Exact amounts' }]}
            selected={[field.value]} onToggle={field.onChange} />
        )}
      />
      <Controller
        control={control}
        name="participants"
        render={({ field, fieldState }) => (
          <Chips label="Split between" options={options} selected={field.value} error={fieldState.error?.message}
            onToggle={(userId) =>
              field.onChange(field.value.includes(userId) ? field.value.filter((id) => id !== userId) : [...field.value, userId])
            } />
        )}
      />
      {splitType === 'exact'
        ? people
            .filter((p) => participants.includes(p.userId))
            .map((p) => (
              <Controller
                key={p.userId}
                control={control}
                name={`exact.${p.userId}`}
                render={({ field }) => (
                  <TextField label={`${p.displayName}'s share`} value={field.value ?? ''} onChangeText={field.onChange}
                    keyboardType="decimal-pad" placeholder="0.00" />
                )}
              />
            ))
        : null}
      {text('note', 'Note (optional)', { multiline: true, maxLength: 500 })}
      <FormError error={error} />
      <Button title={submitLabel} loading={saving} onPress={handleSubmit((values) => onSubmit(toExpenseInput(values, currency)))} />
    </>
  );
}
