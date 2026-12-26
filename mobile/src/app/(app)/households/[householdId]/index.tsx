import { useInfiniteQuery } from '@tanstack/react-query';
import { router, Stack } from 'expo-router';
import { useDeferredValue, useState } from 'react';

import { expenses } from '@/api/endpoints';
import { Button } from '@/components/Button';
import { Chips } from '@/components/Chips';
import { ListItem } from '@/components/ListItem';
import { Screen } from '@/components/Screen';
import { EmptyState, QueryState } from '@/components/States';
import { Txt } from '@/components/Text';
import { TextField } from '@/components/TextField';
import { householdKey, useBalances, useHouseholdData, useHouseholdId } from '@/features/useHousehold';
import { formatMoney } from '@/lib/money';

type Tab = 'expenses' | 'balances';

export default function HouseholdDetail() {
  const id = useHouseholdId();
  const { household, members } = useHouseholdData(id);
  const balances = useBalances(id);
  const [tab, setTab] = useState<Tab>('expenses');
  const [search, setSearch] = useState('');
  const q = useDeferredValue(search.trim());

  const list = useInfiniteQuery({
    queryKey: [...householdKey(id), 'expenses', q],
    queryFn: ({ pageParam }) => expenses.list(id, { cursor: pageParam, q }),
    initialPageParam: '',
    getNextPageParam: (page) => page.nextCursor ?? undefined,
  });

  // Former members appear in balances, so old expenses can still name them.
  const names = new Map<string, string>([
    ...(balances.data?.balances.map((b) => [b.userId, b.displayName] as const) ?? []),
    ...(members.data?.members.map((m) => [m.userId, m.displayName] as const) ?? []),
  ]);
  const nameOf = (userId: string) => names.get(userId) ?? 'Someone';
  const refresh = () => {
    void household.refetch();
    void list.refetch();
    void balances.refetch();
    void members.refetch();
  };
  const params = { householdId: id };

  return (
    <Screen onRefresh={refresh} refreshing={list.isRefetching && !list.isFetchingNextPage}>
      <Stack.Screen
        options={{
          title: household.data?.name ?? 'Household',
          headerRight: () => (
            <Txt variant="label" color="primary" accessibilityRole="button"
              onPress={() => router.push({ pathname: '/households/[householdId]/members', params })}>
              Members
            </Txt>
          ),
        }}
      />
      <QueryState query={household}>
        {(home) => (
          <>
            <Chips<Tab>
              options={[{ value: 'expenses', label: 'Expenses' }, { value: 'balances', label: 'Balances' }]}
              selected={[tab]}
              onToggle={setTab}
            />
            {tab === 'expenses' ? (
              <>
                <Button title="Add expense" onPress={() => router.push({ pathname: '/households/[householdId]/expenses/new', params })} />
                <TextField label="Search" value={search} onChangeText={setSearch} placeholder="Description" maxLength={100} />
                <QueryState query={list}>
                  {(data) => {
                    const items = data.pages.flatMap((page) => page.expenses);
                    if (items.length === 0) {
                      return (
                        <EmptyState title={q ? 'No matches' : 'No expenses yet'}
                          message={q ? 'Try a different word.' : 'Add the first shared cost.'} />
                      );
                    }
                    return (
                      <>
                        {items.map((expense) => (
                          <ListItem
                            key={expense.id}
                            title={expense.description}
                            subtitle={`${nameOf(expense.paidBy)} paid · ${expense.spentOn}`}
                            value={formatMoney(expense.amountCents, expense.currency)}
                            onPress={() =>
                              router.push({ pathname: '/households/[householdId]/expenses/[expenseId]', params: { ...params, expenseId: expense.id } })
                            }
                          />
                        ))}
                        {list.hasNextPage ? (
                          <Button title="Load more" variant="secondary" loading={list.isFetchingNextPage}
                            onPress={() => void list.fetchNextPage()} />
                        ) : null}
                      </>
                    );
                  }}
                </QueryState>
              </>
            ) : (
              <QueryState query={balances}>
                {(data) => (
                  <>
                    {data.balances.map((b) => (
                      <ListItem
                        key={b.userId}
                        title={b.displayName}
                        subtitle={`${b.netCents > 0 ? 'is owed' : b.netCents < 0 ? 'owes' : 'settled up'}${b.isMember ? '' : ' · left the household'}`}
                        value={formatMoney(Math.abs(b.netCents), home.currency)}
                        valueColor={b.netCents > 0 ? 'positive' : b.netCents < 0 ? 'negative' : 'textMuted'}
                      />
                    ))}
                    {data.transfers.length === 0 ? (
                      <Txt color="textMuted">Everyone is settled up.</Txt>
                    ) : (
                      <>
                        <Txt variant="heading">Suggested payments</Txt>
                        {data.transfers.map((t) => (
                          <ListItem key={`${t.fromUserId}-${t.toUserId}`} title={`${nameOf(t.fromUserId)} pays ${nameOf(t.toUserId)}`}
                            value={formatMoney(t.amountCents, home.currency)} />
                        ))}
                        <Button title="Settle up" onPress={() => router.push({ pathname: '/households/[householdId]/settle', params })} />
                      </>
                    )}
                  </>
                )}
              </QueryState>
            )}
          </>
        )}
      </QueryState>
    </Screen>
  );
}
