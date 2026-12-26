import * as SecureStore from 'expo-secure-store';

/**
 * SEC: storage-secure-only
 * The only things Ledgerly writes to disk: the refresh token and the biometric
 * setting, both in the iOS Keychain or Android Keystore-encrypted storage.
 * The access token is kept in memory and never written anywhere.
 */
const REFRESH_TOKEN = 'ledgerly.refreshToken';
const BIOMETRIC_LOCK = 'ledgerly.biometricLock';

// Not included in backups and unreadable while the phone is locked.
const OPTIONS: SecureStore.SecureStoreOptions = {
  keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY,
};

export type TokenStorage = {
  read(): Promise<string | null>;
  write(token: string): Promise<void>;
  clear(): Promise<void>;
};

export const secureTokenStorage: TokenStorage = {
  read: () => SecureStore.getItemAsync(REFRESH_TOKEN, OPTIONS),
  write: (token) => SecureStore.setItemAsync(REFRESH_TOKEN, token, OPTIONS),
  clear: () => SecureStore.deleteItemAsync(REFRESH_TOKEN, OPTIONS),
};

export const biometricSetting = {
  read: async () => (await SecureStore.getItemAsync(BIOMETRIC_LOCK, OPTIONS)) === 'on',
  write: (on: boolean) =>
    on
      ? SecureStore.setItemAsync(BIOMETRIC_LOCK, 'on', OPTIONS)
      : SecureStore.deleteItemAsync(BIOMETRIC_LOCK, OPTIONS),
};
