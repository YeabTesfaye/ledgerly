module.exports = {
  preset: 'jest-expo',
  // The first render compiles React Native, which can take several seconds on a cold cache.
  testTimeout: 20000,
  moduleNameMapper: { '^@/(.*)$': '<rootDir>/src/$1' },
  testMatch: ['**/__tests__/**/*.test.ts?(x)'],
};
