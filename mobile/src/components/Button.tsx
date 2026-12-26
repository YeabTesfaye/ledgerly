import { ActivityIndicator, Pressable, StyleSheet } from 'react-native';

import { radius, spacing, useColors } from '@/theme';

import { Txt } from './Text';

type Props = {
  title: string;
  onPress: () => void;
  variant?: 'primary' | 'secondary' | 'danger';
  loading?: boolean;
  disabled?: boolean;
};

export function Button({ title, onPress, variant = 'primary', loading = false, disabled = false }: Props) {
  const colors = useColors();
  const look = {
    primary: { background: colors.primary, text: 'onPrimary' },
    secondary: { background: colors.primarySoft, text: 'primary' },
    danger: { background: colors.dangerSoft, text: 'danger' },
  } as const;
  const inactive = disabled || loading;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: inactive, busy: loading }}
      disabled={inactive}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        { backgroundColor: look[variant].background, opacity: inactive ? 0.55 : pressed ? 0.85 : 1 },
      ]}>
      {loading ? (
        <ActivityIndicator color={colors[look[variant].text]} />
      ) : (
        <Txt variant="heading" color={look[variant].text}>
          {title}
        </Txt>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: { minHeight: 50, borderRadius: radius.md, alignItems: 'center', justifyContent: 'center', paddingHorizontal: spacing.md },
});
