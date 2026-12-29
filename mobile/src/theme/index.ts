import { useColorScheme } from 'react-native';

export const light = {
  background: '#F6F7F9',
  surface: '#FFFFFF',
  border: '#E3E6EB',
  text: '#14181F',
  textMuted: '#5B6472',
  primary: '#1F5F4B',
  onPrimary: '#FFFFFF',
  primarySoft: '#E5F0EC',
  positive: '#157347',
  negative: '#B42318',
  danger: '#B42318',
  dangerSoft: '#FCEBEA',
};

export type Colors = typeof light;

export const dark: Colors = {
  background: '#0F1216',
  surface: '#181C22',
  border: '#2A303A',
  text: '#ECEFF3',
  textMuted: '#9AA4B2',
  primary: '#6FCBAA',
  onPrimary: '#07251B',
  primarySoft: '#17322A',
  positive: '#6FD19B',
  negative: '#FF8A80',
  danger: '#FF8A80',
  dangerSoft: '#3A1D1B',
};

export const spacing = { xs: 4, sm: 8, md: 16, lg: 24, xl: 32 } as const;
export const radius = { sm: 8, md: 12, lg: 16, pill: 999 } as const;

export const type = {
  title: { fontSize: 28, lineHeight: 34, fontWeight: '700' },
  heading: { fontSize: 18, lineHeight: 24, fontWeight: '600' },
  body: { fontSize: 16, lineHeight: 22, fontWeight: '400' },
  label: { fontSize: 14, lineHeight: 18, fontWeight: '600' },
  caption: { fontSize: 13, lineHeight: 18, fontWeight: '400' },
  amount: { fontSize: 17, lineHeight: 22, fontWeight: '600', fontVariant: ['tabular-nums'] },
} as const;

export function useColors(): Colors {
  return useColorScheme() === 'dark' ? dark : light;
}
