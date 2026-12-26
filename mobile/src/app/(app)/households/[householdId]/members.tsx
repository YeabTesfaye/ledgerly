import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Share } from 'react-native';

import { households, invites, members } from '@/api/endpoints';
import type { Member } from '@/api/schemas';
import { Button } from '@/components/Button';
import { Card } from '@/components/Card';
import { ListItem } from '@/components/ListItem';
import { Screen } from '@/components/Screen';
import { FormError, QueryState } from '@/components/States';
import { Txt } from '@/components/Text';
import { TextField } from '@/components/TextField';
import { combine, householdKey, useHouseholdData, useHouseholdId } from '@/features/useHousehold';
import { confirm } from '@/lib/confirm';

export default function Members() {
  const id = useHouseholdId();
  const queryClient = useQueryClient();
  const data = useHouseholdData(id);
  const isOwner = data.household.data?.role === 'owner';

  const refresh = () => queryClient.invalidateQueries({ queryKey: householdKey(id) });
  const goHome = async () => {
    router.dismissAll();
    queryClient.removeQueries({ queryKey: householdKey(id) });
    await queryClient.invalidateQueries({ queryKey: ['households'] });
  };

  const change = useMutation({
    mutationFn: ({ member, action }: { member: Member; action: 'owner' | 'member' | 'remove' }) =>
      action === 'remove' ? members.remove(id, member.userId) : members.setRole(id, member.userId, action),
    onSuccess: refresh,
  });
  const leave = useMutation({ mutationFn: () => households.leave(id), onSuccess: goHome });
  const destroy = useMutation({ mutationFn: () => households.remove(id), onSuccess: goHome });

  const manage = (member: Member) =>
    Alert.alert(member.displayName, member.email, [
      {
        text: member.role === 'owner' ? 'Make member' : 'Make owner',
        onPress: () => change.mutate({ member, action: member.role === 'owner' ? 'member' : 'owner' }),
      },
      {
        text: 'Remove from household',
        style: 'destructive',
        onPress: () => confirm(`Remove ${member.displayName}?`, 'They lose access at once.', 'Remove',
          () => change.mutate({ member, action: 'remove' })),
      },
      { text: 'Cancel', style: 'cancel' },
    ]);

  return (
    <Screen onRefresh={() => void refresh()}>
      <QueryState query={combine(data.members, data.household, data.me)}>
        {([{ members: list }, , me]) => (
          <>
            {list.map((member) => (
              <ListItem
                key={member.userId}
                title={member.userId === me.id ? `${member.displayName} (you)` : member.displayName}
                subtitle={member.email}
                value={member.role}
                valueColor="textMuted"
                onPress={isOwner && member.userId !== me.id ? () => manage(member) : undefined}
              />
            ))}
            <FormError error={change.error ?? leave.error ?? destroy.error} />
            {isOwner ? <Invites householdId={id} /> : null}
            <Button title="Leave household" variant="secondary" loading={leave.isPending}
              onPress={() => confirm('Leave household?', 'You will need a new invite to return.', 'Leave', () => leave.mutate())} />
            {isOwner ? (
              <Button title="Delete household" variant="danger" loading={destroy.isPending}
                onPress={() => confirm('Delete household?', 'All its expenses are deleted for everyone.', 'Delete', () => destroy.mutate())} />
            ) : null}
          </>
        )}
      </QueryState>
    </Screen>
  );
}

function Invites({ householdId }: { householdId: string }) {
  const queryClient = useQueryClient();
  const [email, setEmail] = useState('');
  const key = [...householdKey(householdId), 'invites'];
  const pending = useQuery({ queryKey: key, queryFn: () => invites.list(householdId) });
  const create = useMutation({
    mutationFn: () => invites.create(householdId, email.trim()),
    onSuccess: () => {
      setEmail('');
      return queryClient.invalidateQueries({ queryKey: key });
    },
    // The code is shown once and must not linger in the mutation cache.
    gcTime: 0,
  });
  const revoke = useMutation({
    mutationFn: (inviteId: string) => invites.revoke(householdId, inviteId),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: key }),
  });

  return (
    <Card>
      <Txt variant="heading">Invite someone</Txt>
      <TextField label="Email (optional)" value={email} onChangeText={setEmail} autoCapitalize="none"
        autoCorrect={false} keyboardType="email-address" />
      <FormError error={create.error ?? revoke.error} />
      <Button title="Create invite code" loading={create.isPending} onPress={() => create.mutate()} />
      {create.data ? (
        <>
          <Txt variant="title" selectable testID="invite-code">{create.data.code}</Txt>
          <Txt variant="caption" color="textMuted">
            {create.data.emailSent ? 'Emailed. ' : ''}Works once, for 48 hours. It is not shown again.
          </Txt>
          <Button title="Share code" variant="secondary"
            onPress={() => void Share.share({ message: `Join my Ledgerly household with code ${create.data.code}` })} />
        </>
      ) : null}
      <QueryState query={pending}>
        {({ invites: list }) =>
          list.length === 0 ? (
            <Txt variant="caption" color="textMuted">No unused invites.</Txt>
          ) : (
            list.map((invite) => (
              <ListItem key={invite.id} title={invite.email ?? 'Invite code'}
                subtitle={`Expires ${new Date(invite.expiresAt).toLocaleString()} · tap to revoke`}
                onPress={() => confirm('Revoke invite?', 'The code will stop working.', 'Revoke', () => revoke.mutate(invite.id))} />
            ))
          )
        }
      </QueryState>
    </Card>
  );
}
