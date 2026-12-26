const { defineConfig } = require('eslint/config');
const expo = require('eslint-config-expo/flat');

module.exports = defineConfig([
  expo,
  {
    ignores: ['dist/*', 'coverage/*'],
  },
  {
    files: ['src/**/*.{ts,tsx}'],
    rules: {
      // SEC: storage-no-logs: nothing may be written to device logs.
      'no-console': 'error',
      // SEC: storage-secure-only: AsyncStorage is unencrypted.
      'no-restricted-imports': [
        'error',
        { paths: [{ name: '@react-native-async-storage/async-storage', message: 'Use expo-secure-store.' }] },
      ],
    },
  },
]);
