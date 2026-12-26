import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import * as SecureStore from 'expo-secure-store';

import { auth } from '@/api/endpoints';
import Login from '@/app/login';
import { AuthProvider, useAuth } from '@/auth/AuthProvider';
import { Txt } from '@/components/Text';

import { fakeFetch, json, tokens } from '../test/fakes';

// jest.mock factories run before imports, so they have to use require.
/* eslint-disable @typescript-eslint/no-require-imports */
jest.mock('expo-secure-store', () => require('../test/fakes').secureStoreMock());
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
/* eslint-enable @typescript-eslint/no-require-imports */

const user = { id: '0190a1b2-0000-7000-8000-000000000001', email: 'sam@example.com', displayName: 'Sam', createdAt: '2026-01-01T00:00:00Z' };

function Status() {
  return <Txt testID="status">{useAuth().status}</Txt>;
}

async function renderLogin() {
  const client = new QueryClient({ defaultOptions: { mutations: { gcTime: 0 } } });
  await render(
    <QueryClientProvider client={client}>
      <AuthProvider>
        <Status />
        <Login />
      </AuthProvider>
    </QueryClientProvider>,
  );
  await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('signedOut'));
}

async function signIn(email: string, password: string) {
  await fireEvent.changeText(screen.getByLabelText('Email'), email);
  await fireEvent.changeText(screen.getByLabelText('Password'), password);
  await fireEvent.press(screen.getByRole('button', { name: 'Sign in' }));
}

beforeEach(async () => {
  await SecureStore.deleteItemAsync('ledgerly.refreshToken');
  jest.mocked(SecureStore.setItemAsync).mockClear();
});

it('validates the form before calling the server', async () => {
  const calls = fakeFetch({});
  await renderLogin();
  await signIn('not-an-email', '');
  expect(await screen.findByText('Enter a valid email address')).toBeOnTheScreen();
  expect(screen.getByText('Enter your password')).toBeOnTheScreen();
  expect(calls.total()).toBe(0);
});

it('shows the server message when sign in fails', async () => {
  fakeFetch({
    'POST /v1/auth/login': () => json(401, { error: { code: 'invalid_credentials', message: 'Email or password is incorrect.' } }),
  });
  await renderLogin();
  await signIn('sam@example.com', 'wrong');
  expect(await screen.findByText('Email or password is incorrect.')).toBeOnTheScreen();
  expect(screen.getByTestId('status')).toHaveTextContent('signedOut');
  expect(SecureStore.setItemAsync).not.toHaveBeenCalled();
});

it('signs in, stores only the refresh token, and clears it on logout', async () => {
  const calls = fakeFetch({
    'POST /v1/auth/login': () => json(200, { user, tokens: tokens(1) }),
    'POST /v1/auth/logout': () => new Response(null, { status: 204 }),
  });
  await renderLogin();
  await signIn(' Sam@Example.com ', 'correct-horse-battery');
  await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('signedIn'));

  expect(calls.body('POST /v1/auth/login')).toEqual({ email: 'sam@example.com', password: 'correct-horse-battery' });
  // SEC: storage-secure-only
  expect(SecureStore.setItemAsync).toHaveBeenCalledTimes(1);
  expect(SecureStore.setItemAsync).toHaveBeenCalledWith('ledgerly.refreshToken', 'refresh-1', expect.anything());

  await act(() => auth.logout());
  await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('signedOut'));
  expect(await SecureStore.getItemAsync('ledgerly.refreshToken')).toBeNull();
  expect(calls.body('POST /v1/auth/logout')).toEqual({ refreshToken: 'refresh-1' });
});

it('signs out locally even when the server cannot be reached', async () => {
  fakeFetch({
    'POST /v1/auth/login': () => json(200, { user, tokens: tokens(1) }),
    'POST /v1/auth/logout': () => Promise.reject(new TypeError('offline')),
  });
  await renderLogin();
  await signIn('sam@example.com', 'correct-horse-battery');
  await waitFor(() => expect(screen.getByTestId('status')).toHaveTextContent('signedIn'));

  await act(() => expect(auth.logout()).rejects.toMatchObject({ code: 'network' }));
  expect(await SecureStore.getItemAsync('ledgerly.refreshToken')).toBeNull();
});
