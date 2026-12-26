import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation } from '@tanstack/react-query';
import { Controller, useForm } from 'react-hook-form';

import { auth } from '@/api/endpoints';
import { useAuth } from '@/auth/AuthProvider';
import { Button } from '@/components/Button';
import { Screen } from '@/components/Screen';
import { FormError } from '@/components/States';
import { TextField } from '@/components/TextField';
import { loginForm } from '@/features/forms';

export default function Login() {
  const { signedIn } = useAuth();
  const { control, handleSubmit } = useForm({ resolver: zodResolver(loginForm), defaultValues: { email: '', password: '' } });
  const login = useMutation({ mutationFn: auth.login, onSuccess: signedIn });

  return (
    <Screen>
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
            secureTextEntry autoCapitalize="none" autoComplete="current-password" />
        )}
      />
      <FormError error={login.error} />
      <Button title="Sign in" loading={login.isPending} onPress={handleSubmit((values) => login.mutate(values))} />
    </Screen>
  );
}
