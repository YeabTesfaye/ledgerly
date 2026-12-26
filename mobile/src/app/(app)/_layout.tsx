import { Stack } from 'expo-router';

import { useColors } from '@/theme';

export default function AppLayout() {
  const colors = useColors();
  return (
    <Stack
      screenOptions={{
        headerStyle: { backgroundColor: colors.background },
        headerTintColor: colors.primary,
        headerTitleStyle: { color: colors.text },
        headerShadowVisible: false,
        contentStyle: { backgroundColor: colors.background },
      }}>
      <Stack.Screen name="index" options={{ title: 'Households' }} />
      <Stack.Screen name="households/new" options={{ title: 'New household' }} />
      <Stack.Screen name="households/[householdId]/index" options={{ title: 'Household' }} />
      <Stack.Screen name="households/[householdId]/members" options={{ title: 'Members' }} />
      <Stack.Screen name="households/[householdId]/settle" options={{ title: 'Settle up' }} />
      <Stack.Screen name="households/[householdId]/expenses/new" options={{ title: 'Add expense' }} />
      <Stack.Screen name="households/[householdId]/expenses/[expenseId]" options={{ title: 'Expense' }} />
      <Stack.Screen name="join" options={{ title: 'Join a household' }} />
      <Stack.Screen name="settings" options={{ title: 'Profile and security' }} />
    </Stack>
  );
}
