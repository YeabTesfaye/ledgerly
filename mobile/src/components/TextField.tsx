import { StyleSheet, TextInput, View, type TextInputProps } from 'react-native';

import { radius, spacing, type, useColors } from '@/theme';

import { Txt } from './Text';

type Props = TextInputProps & { label: string; error?: string };

export function TextField({ label, error, style, ...rest }: Props) {
  const colors = useColors();
  return (
    <View style={styles.field}>
      <Txt variant="label">{label}</Txt>
      <TextInput
        accessibilityLabel={label}
        placeholderTextColor={colors.textMuted}
        style={[
          styles.input,
          type.body,
          { color: colors.text, backgroundColor: colors.surface, borderColor: error ? colors.danger : colors.border },
          style,
        ]}
        {...rest}
      />
      {error ? (
        <Txt variant="caption" color="danger" accessibilityRole="alert">
          {error}
        </Txt>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  field: { gap: spacing.xs },
  input: { minHeight: 50, borderWidth: 1, borderRadius: radius.md, paddingHorizontal: spacing.md, lineHeight: undefined },
});
