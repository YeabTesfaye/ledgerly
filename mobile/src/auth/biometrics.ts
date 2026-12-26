import * as LocalAuthentication from 'expo-local-authentication';

export async function canUseDeviceLock(): Promise<boolean> {
  const level = await LocalAuthentication.getEnrolledLevelAsync();
  return level !== LocalAuthentication.SecurityLevel.NONE;
}

/** Face ID, fingerprint, or the device passcode as fallback. */
export async function confirmIdentity(reason: string): Promise<boolean> {
  const result = await LocalAuthentication.authenticateAsync({ promptMessage: reason });
  return result.success;
}
