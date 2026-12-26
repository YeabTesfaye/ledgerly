import { useQuery } from '@tanstack/react-query';
import { useLocalSearchParams } from 'expo-router';

import { auth, balances, households, members } from '@/api/endpoints';

/** Query keys all start with the household ID, so one invalidate covers it. */
export const householdKey = (id: string) => ['household', id] as const;

export function useHouseholdId(): string {
  return useLocalSearchParams<{ householdId: string }>().householdId;
}

export function useHouseholdData(id: string) {
  const me = useQuery({ queryKey: ['me'], queryFn: auth.me });
  const household = useQuery({ queryKey: [...householdKey(id), 'info'], queryFn: () => households.get(id) });
  const memberList = useQuery({ queryKey: [...householdKey(id), 'members'], queryFn: () => members.list(id) });
  return { me, household, members: memberList };
}

export function useBalances(id: string) {
  return useQuery({ queryKey: [...householdKey(id), 'balances'], queryFn: () => balances.get(id) });
}

/** Waits for several queries and reports the first failure. */
export function combine<A, B, C>(
  a: { data: A | undefined; error: unknown; refetch: () => unknown },
  b: { data: B | undefined; error: unknown; refetch: () => unknown },
  c: { data: C | undefined; error: unknown; refetch: () => unknown },
) {
  return {
    data:
      a.data !== undefined && b.data !== undefined && c.data !== undefined
        ? ([a.data, b.data, c.data] as const)
        : undefined,
    error: a.error ?? b.error ?? c.error,
    refetch: () => {
      a.refetch();
      b.refetch();
      c.refetch();
    },
  };
}
