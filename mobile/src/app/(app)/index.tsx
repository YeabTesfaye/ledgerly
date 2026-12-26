import { useQuery } from '@tanstack/react-query';
import { Redirect, router, Stack } from 'expo-router';

import { households } from '@/api/endpoints';
import { Button } from '@/components/Button';
import { ListItem } from '@/components/ListItem';
import { Screen } from '@/components/Screen';
import { EmptyState, QueryState } from '@/components/States';
import { Txt } from '@/components/Text';
import { pendingInvite } from '@/lib/inviteCode';

export default function Households() {
  const query = useQuery({ queryKey: ['households'], queryFn: households.list });

  // An invite link opened before signing in.
  if (pendingInvite.peek()) return <Redirect href="/join" />;

  return (
    <Screen onRefresh={() => query.refetch()} refreshing={query.isRefetching}>
      <Stack.Screen
        options={{
          headerRight: () => (
            <Txt variant="label" color="primary" accessibilityRole="button" onPress={() => router.push('/settings')}>
              Settings
            </Txt>
          ),
        }}
      />
      <QueryState query={query}>
        {({ households: list }) =>
          list.length === 0 ? (
            <EmptyState title="No households yet" message="Create one, or join with a code someone sent you." />
          ) : (
            list.map((household) => (
              <ListItem
                key={household.id}
                title={household.name}
                subtitle={`${household.currency} · ${household.role}`}
                onPress={() => router.push({ pathname: '/households/[householdId]', params: { householdId: household.id } })}
              />
            ))
          )
        }
      </QueryState>
      <Button title="New household" onPress={() => router.push('/households/new')} />
      <Button title="Join with a code" variant="secondary" onPress={() => router.push('/join')} />
    </Screen>
  );
}
