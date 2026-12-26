/**
 * SEC: auth-biometric-lock
 * A local gate that stops someone holding your unlocked phone from reading the
 * app. It is a convenience, not authentication: the server still checks every
 * request's token, and this gate never talks to the server.
 */
import { createContext, use, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { AppState, Modal, StyleSheet, View } from 'react-native';

import { auth } from '@/api/endpoints';
import { Button } from '@/components/Button';
import { Loading } from '@/components/States';
import { Txt } from '@/components/Text';
import { spacing, useColors } from '@/theme';

import { useAuth } from './AuthProvider';
import { canUseDeviceLock, confirmIdentity } from './biometrics';
import { biometricSetting } from './storage';

type LockState = {
  enabled: boolean;
  /** Returns an explanation when the change was not made. */
  setEnabled: (on: boolean) => Promise<string | null>;
};

const LockContext = createContext<LockState | null>(null);

export function AppLockProvider({ children }: { children: ReactNode }) {
  const { status } = useAuth();
  const colors = useColors();
  // null until read, so that nothing private is drawn before we know.
  const [enabled, setEnabledState] = useState<boolean | null>(null);
  const [locked, setLocked] = useState(false);
  // The system prompt can push the app into the background on some phones.
  const prompting = useRef(false);

  const unlock = useCallback(async () => {
    if (prompting.current) return;
    prompting.current = true;
    try {
      if (await confirmIdentity('Unlock Ledgerly')) setLocked(false);
    } finally {
      prompting.current = false;
    }
  }, []);

  useEffect(() => {
    // Lock on a cold start if the setting is on.
    biometricSetting
      .read()
      .then((on) => {
        setEnabledState(on);
        setLocked(on);
      })
      .catch(() => {
        setEnabledState(true);
        setLocked(true);
      });
  }, []);

  useEffect(() => {
    const subscription = AppState.addEventListener('change', (next) => {
      if (next === 'background' && enabled && !prompting.current) setLocked(true);
    });
    return () => subscription.remove();
  }, [enabled]);

  const setEnabled = useCallback(async (on: boolean) => {
    if (on && !(await canUseDeviceLock())) return 'Set up a screen lock on this phone first.';
    prompting.current = true;
    try {
      // Turning it off needs proof too, or anyone holding the phone could.
      if (!(await confirmIdentity(on ? 'Turn on app lock' : 'Turn off app lock'))) return 'Not confirmed.';
    } finally {
      prompting.current = false;
    }
    await biometricSetting.write(on);
    setEnabledState(on);
    return null;
  }, []);

  const value = useMemo(() => ({ enabled: enabled === true, setEnabled }), [enabled, setEnabled]);
  const show = locked && status === 'signedIn';

  if (enabled === null) return <Loading />;

  return (
    <LockContext value={value}>
      {children}
      {/* A Modal sits above every screen, including ones the user was on. */}
      <Modal visible={show} animationType="none" onShow={() => void unlock()} onRequestClose={() => {}}>
        <View style={[styles.lock, { backgroundColor: colors.background }]}>
          <Txt variant="title">Ledgerly is locked</Txt>
          <Button title="Unlock" onPress={() => void unlock()} />
          <Button
            title="Sign out instead"
            variant="secondary"
            onPress={() => {
              void auth.logout().catch(() => {});
              setLocked(false);
            }}
          />
        </View>
      </Modal>
    </LockContext>
  );
}

export function useAppLock(): LockState {
  const value = use(LockContext);
  if (!value) throw new Error('useAppLock needs an AppLockProvider');
  return value;
}

const styles = StyleSheet.create({
  lock: { flex: 1, justifyContent: 'center', gap: spacing.md, padding: spacing.xl },
});
