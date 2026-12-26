import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation } from '@tanstack/react-query';
import { Controller, useForm } from 'react-hook-form';

import { auth } from '@/api/endpoints';
import { useAuth } from '@/auth/AuthProvider';
import { Button } from '@/components/Button';
import { Screen } from '@/components/Screen';
import { FormError } from '@/components/States';
import { Txt } from '@/components/Text';
import { TextField } from '@/components/TextField';
import { registerForm } from '@/features/forms';

export default function Register() {
  const { signedIn } = useAuth();
  const { control, handleSubmit } = useForm({
    resolver: zodResolver(registerForm),
    defaultValues: { displayName: '', email: '', password: '' },
  });
  const register = useMutation({ mutationFn: auth.register, onSuccess: signedIn });

  return (
    <Screen>
      <Controller
        control={control}
        name="displayName"
        render={({ field, fieldState }) => (
          <TextField label="Your name" value={field.value} onChangeText={field.onChange} onBlur={field.onBlur}
            error={fieldState.error?.message} autoComplete="name" />
        )}
      />
      <Controller
        control={control}
        name="email"
        render={({ field, fieldState }) => (
          <TextField label="Email" value={field.value} onChangeText={field.onChange} onBlur={field.onBlur} error={fieldState.error?.message}
            autoCapitalize="none" autoCorrect={false} autoComplete="email" keyboardType="email-address" />
        )}
      />
      <Controller
        control={control}
        name="password"
        render={({ field, fieldState }) => (
          <TextField label="Password" value={field.value} onChangeText={field.onChange} onBlur={field.onBlur} error={fieldState.error?.message}
            secureTextEntry autoCapitalize="none" autoComplete="new-password" />
        )}
      />
      <Txt variant="caption" color="textMuted">
        At least 10 characters. A few unrelated words work well.
      </Txt>
      <FormError error={register.error} />
      <Button title="Create account" loading={register.isPending} onPress={handleSubmit((values) => register.mutate(values))} />
    </Screen>
  );
}
