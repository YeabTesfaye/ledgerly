import { Redirect, useLocalSearchParams } from 'expo-router';

import { useAuth } from '@/auth/AuthProvider';
import { parseInviteCode, pendingInvite } from '@/lib/inviteCode';

/** Target of ledgerly://invite?code=... Validates, remembers, moves on. */
export default function InviteLink() {
  const { code } = useLocalSearchParams<{ code?: string }>();
  const { status } = useAuth();
  const parsed = parseInviteCode(code);
  if (parsed) pendingInvite.set(parsed);
  if (status !== 'signedIn') return <Redirect href="/welcome" />;
  return <Redirect href={parsed ? '/join' : '/'} />;
}
