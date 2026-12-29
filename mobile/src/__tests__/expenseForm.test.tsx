import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';

import { ExpenseForm } from '@/features/ExpenseForm';
import { expenseDefaults, expenseForm, toExpenseInput } from '@/features/expenseSchema';

const people = [
  { userId: 'a', displayName: 'Alex' },
  { userId: 'b', displayName: 'Bea' },
];
const base = { ...expenseDefaults('a', ['a', 'b']), description: 'Groceries', amount: '10.00', spentOn: '2026-03-01' };
const problems = (value: object) => {
  const result = expenseForm.safeParse({ ...base, ...value });
  return result.success ? [] : result.error.issues.map((i) => `${i.path.join('.')}: ${i.message}`);
};

describe('expense rules', () => {
  it('accepts a normal expense and converts to cents', () => {
    expect(problems({})).toEqual([]);
    expect(toExpenseInput({ ...base, amount: '19,9' }, 'EUR')).toMatchObject({
      amountCents: 1990,
      split: { type: 'equal', userIds: ['a', 'b'] },
    });
  });

  it.each([
    ['amount', ''],
    ['amount', '0'],
    ['amount', '-4'],
    ['amount', '1.234'],
    ['amount', '1e3'],
    ['amount', '99999999999'],
    ['description', '   '],
    ['spentOn', '2026-02-30'],
    ['spentOn', '1 March'],
  ])('rejects %s = %j', (field, value) => {
    expect(problems({ [field]: value }).some((p) => p.startsWith(field))).toBe(true);
  });

  it('requires exact shares to add up', () => {
    const exact = { splitType: 'exact' as const, exact: { a: '7.00', b: '2.99' } };
    expect(problems(exact)).toEqual(['participants: Shares add up to 9.99, not 10.00']);
    expect(problems({ ...exact, exact: { a: '7.00', b: '3' } })).toEqual([]);
    expect(problems({ participants: [] })).toEqual(['participants: Choose at least one person']);
  });
});

describe('ExpenseForm', () => {
  async function renderForm() {
    const onSubmit = jest.fn();
    await render(
      <ExpenseForm currency="EUR" people={people} defaults={expenseDefaults('a', ['a', 'b'])}
        submitLabel="Add expense" saving={false} error={null} onSubmit={onSubmit} />,
    );
    return onSubmit;
  }

  it('shows errors and does not submit an empty form', async () => {
    const onSubmit = await renderForm();
    await fireEvent.press(screen.getByRole('button', { name: 'Add expense' }));
    expect(await screen.findByText('What was it for?')).toBeOnTheScreen();
    expect(screen.getByText('Enter an amount such as 12.50')).toBeOnTheScreen();
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('shows category names capitalised and submits the API value', async () => {
    const onSubmit = await renderForm();
    await fireEvent.changeText(screen.getByLabelText('Description'), 'Internet');
    await fireEvent.changeText(screen.getByLabelText('Amount (EUR)'), '39.99');
    await fireEvent.press(screen.getByRole('button', { name: 'Utilities' }));
    await fireEvent.press(screen.getByRole('button', { name: 'Add expense' }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalled());
    expect(onSubmit.mock.calls[0][0]).toMatchObject({ category: 'utilities' });
  });

  it('submits an exact split', async () => {
    const onSubmit = await renderForm();
    await fireEvent.changeText(screen.getByLabelText('Description'), 'Internet');
    await fireEvent.changeText(screen.getByLabelText('Amount (EUR)'), '39.99');
    await fireEvent.press(screen.getByRole('button', { name: 'Exact amounts' }));
    await fireEvent.changeText(screen.getByLabelText("Alex's share"), '20');
    await fireEvent.changeText(screen.getByLabelText("Bea's share"), '19.99');
    await fireEvent.press(screen.getByRole('button', { name: 'Add expense' }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalled());
    expect(onSubmit.mock.calls[0][0]).toMatchObject({
      amountCents: 3999,
      paidBy: 'a',
      split: { type: 'exact', shares: [{ userId: 'a', amountCents: 2000 }, { userId: 'b', amountCents: 1999 }] },
    });
  });
});
