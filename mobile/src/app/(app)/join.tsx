import { useMutation, useQueryClient } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useEffect, useState } from 'react';

import { households } from '@/api/endpoints';
import { Button } from '@/components/Button';
import { Screen } from '@/components/Screen';
import { FormError } from '@/components/States';
import { Txt } from '@/components/Text';
import { TextField } from '@/components/TextField';
import { parseInviteCode, pendingInvite } from '@/lib/inviteCode';

export default function Join() {
  const queryClient = useQueryClient();
  const [code, setCode] = useState(() => pendingInvite.peek() ?? '');
  useEffect(() => pendingInvite.clear(), []);
  const parsed = parseInviteCode(code);
  const accept = useMutation({
    mutationFn: households.accept,
    onSuccess: async (household) => {
      await queryClient.invalidateQueries({ queryKey: ['households'] });
      router.replace({ pathname: '/households/[householdId]', params: { householdId: household.id } });
    },
  });

  return (
    <Screen>
      <Txt color="textMuted">Enter the code you were sent. Only join households run by people you know.</Txt>
      <TextField label="Invite code" value={code} onChangeText={setCode} autoCapitalize="characters" autoCorrect={false}
        placeholder="XXXX-XXXX-XXXX-XXXX" maxLength={40} />
      <Txt variant="caption" color="textMuted">A code has 16 letters and numbers. Dashes are optional.</Txt>
      <FormError error={accept.error} />
      <Button title="Join household" loading={accept.isPending} disabled={!parsed} onPress={() => parsed && accept.mutate(parsed)} />
    </Screen>
  );
}
