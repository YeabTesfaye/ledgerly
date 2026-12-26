import { router } from 'expo-router';
import { StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useAuth } from '@/auth/AuthProvider';
import { Button } from '@/components/Button';
import { Card } from '@/components/Card';
import { Screen } from '@/components/Screen';
import { Txt } from '@/components/Text';
import { pendingInvite } from '@/lib/inviteCode';
import { spacing } from '@/theme';

export default function Welcome() {
  const { notice } = useAuth();
  const insets = useSafeAreaInsets();
  return (
    <Screen>
      <View style={[styles.hero, { paddingTop: insets.top }]}>
        <Txt variant="title">Ledgerly</Txt>
        <Txt color="textMuted">Share household costs and always know who owes whom.</Txt>
      </View>
      {notice ? (
        <Card>
          <Txt accessibilityRole="alert">{notice}</Txt>
        </Card>
      ) : null}
      {pendingInvite.peek() ? (
        <Card>
          <Txt>You have an invite. Sign in or create an account to use it.</Txt>
        </Card>
      ) : null}
      <Button title="Create account" onPress={() => router.push('/register')} />
      <Button title="Sign in" variant="secondary" onPress={() => router.push('/login')} />
      <Txt variant="caption" color="textMuted" style={styles.link} accessibilityRole="link" onPress={() => router.push('/privacy')}>
        What we store about you
      </Txt>
    </Screen>
  );
}

const styles = StyleSheet.create({
  hero: { flex: 1, justifyContent: 'center', gap: spacing.sm },
  link: { textAlign: 'center', padding: spacing.sm },
});
