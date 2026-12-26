import { useQueryClient } from '@tanstack/react-query';
import { createContext, use, useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';

import { client } from '@/api/client';

import type { SignOutReason } from './session';

type Status = 'loading' | 'signedIn' | 'signedOut';

type AuthState = {
  status: Status;
  /** Explains a sign out the user did not ask for. */
  notice: string | null;
  signedIn: () => void;
};

const AuthContext = createContext<AuthState | null>(null);

const NOTICES: Record<SignOutReason, string | null> = {
  user: null,
  expired: 'Your session ended. Please sign in again.',
  security: 'Your session was used somewhere else, so we ended it. If that was not you, change your password.',
};

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<Status>('loading');
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    const unsubscribe = client.session.onSignedOut((reason) => {
      // SEC: storage-clear-on-logout: cached data goes with the tokens.
      queryClient.clear();
      setNotice(NOTICES[reason]);
      setStatus('signedOut');
    });
    client.session
      .hasSession()
      .then((has) => setStatus(has ? 'signedIn' : 'signedOut'))
      .catch(() => setStatus('signedOut'));
    return unsubscribe;
  }, [queryClient]);

  const signedIn = useCallback(() => {
    setNotice(null);
    setStatus('signedIn');
  }, []);

  const value = useMemo(() => ({ status, notice, signedIn }), [status, notice, signedIn]);
  return <AuthContext value={value}>{children}</AuthContext>;
}

export function useAuth(): AuthState {
  const value = use(AuthContext);
  if (!value) throw new Error('useAuth needs an AuthProvider');
  return value;
}
