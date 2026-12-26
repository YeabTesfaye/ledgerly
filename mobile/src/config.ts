import Constants from 'expo-constants';

const API_PORT = 8088;

/** Hosts that never leave your own network: loopback and RFC 1918 ranges. */
const LOCAL_HOST = /^(localhost|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/;

/**
 * SEC: network-https
 * Plain HTTP is accepted only in a development build talking to a machine on
 * the local network. Anything else must be HTTPS.
 */
export function assertSafeApiUrl(url: string, isDev: boolean): string {
  const match = /^(https?):\/\/([^/:?#@]+)(:\d+)?\/?$/.exec(url);
  if (!match) throw new Error('The API URL must look like https://host[:port]');
  const [, scheme, host = ''] = match;
  if (scheme !== 'https' && !(isDev && LOCAL_HOST.test(host))) {
    throw new Error('The API URL must use HTTPS');
  }
  return url.replace(/\/$/, '');
}

export function resolveApiUrl(
  configured: string | undefined,
  devServerHost: string | undefined,
  isDev: boolean,
): string {
  if (configured) return assertSafeApiUrl(configured, isDev);
  if (isDev) {
    // Expo tells the app which address it was loaded from, e.g. "192.168.1.20:8081".
    const host = devServerHost?.split(':')[0] || 'localhost';
    return assertSafeApiUrl(`http://${host}:${API_PORT}`, isDev);
  }
  throw new Error('EXPO_PUBLIC_API_URL must be set for release builds');
}

export function apiUrl(): string {
  return resolveApiUrl(process.env.EXPO_PUBLIC_API_URL, Constants.expoConfig?.hostUri, __DEV__);
}
