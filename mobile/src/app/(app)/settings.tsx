import { useMutation, useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, Switch, View } from 'react-native';

import { auth } from '@/api/endpoints';
import { useAppLock } from '@/auth/AppLock';
import { Button } from '@/components/Button';
import { Card } from '@/components/Card';
import { Screen } from '@/components/Screen';
import { FormError, QueryState } from '@/components/States';
import { Txt } from '@/components/Text';
import { confirm } from '@/lib/confirm';
import { spacing } from '@/theme';

export default function Settings() {
  const me = useQuery({ queryKey: ['me'], queryFn: auth.me });
  const lock = useAppLock();
  const [lockMessage, setLockMessage] = useState<string | null>(null);
  const logout = useMutation({ mutationFn: auth.logout });
  const logoutAll = useMutation({ mutationFn: auth.logoutAll });

  return (
    <Screen>
      <QueryState query={me}>
        {(user) => (
          <Card>
            <Txt variant="heading">{user.displayName}</Txt>
            <Txt color="textMuted">{user.email}</Txt>
          </Card>
        )}
      </QueryState>
      <Card>
        <View style={styles.row}>
          <View style={styles.text}>
            <Txt variant="heading">App lock</Txt>
            <Txt variant="caption" color="textMuted">
              Ask for Face ID, fingerprint or passcode when you open Ledgerly.
            </Txt>
          </View>
          <Switch accessibilityLabel="App lock" value={lock.enabled}
            onValueChange={(on) => void lock.setEnabled(on).then(setLockMessage)} />
        </View>
        {lockMessage ? <Txt variant="caption" color="danger">{lockMessage}</Txt> : null}
      </Card>
      <Button title="Privacy" variant="secondary" onPress={() => router.push('/privacy')} />
      <FormError error={logoutAll.error} />
      <Button title="Log out" variant="secondary" loading={logout.isPending} onPress={() => logout.mutate()} />
      <Button title="Log out all devices" variant="danger" loading={logoutAll.isPending}
        onPress={() => confirm('Log out everywhere?', 'Every phone signed in to this account is signed out.', 'Log out', () => logoutAll.mutate())} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md },
  text: { flex: 1, gap: spacing.xs },
});
