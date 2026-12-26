import * as ScreenCapture from 'expo-screen-capture';
import { useEffect } from 'react';
import { Platform } from 'react-native';

/**
 * SEC: platform-app-switcher
 * iOS: blur the app in the app switcher. Android: FLAG_SECURE, which blanks the
 * recents preview and also blocks screenshots, so it is left off in development.
 * Failures are ignored: an unsupported device must not stop the app.
 */
export function useScreenPrivacy() {
  useEffect(() => {
    if (Platform.OS === 'ios') {
      ScreenCapture.enableAppSwitcherProtectionAsync().catch(() => {});
    } else if (Platform.OS === 'android' && !__DEV__) {
      ScreenCapture.preventScreenCaptureAsync().catch(() => {});
    }
  }, []);
}
