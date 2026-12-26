import { Pressable, StyleSheet, View } from 'react-native';

import { radius, spacing, useColors } from '@/theme';

import { Txt } from './Text';

type Props<T extends string> = {
  label?: string;
  options: readonly { value: T; label: string }[];
  selected: readonly T[];
  onToggle: (value: T) => void;
  error?: string;
};

/** Single or multiple choice: the parent decides what toggling means. */
export function Chips<T extends string>({ label, options, selected, onToggle, error }: Props<T>) {
  const colors = useColors();
  return (
    <View style={styles.field}>
      {label ? <Txt variant="label">{label}</Txt> : null}
      <View style={styles.row}>
        {options.map((option) => {
          const active = selected.includes(option.value);
          return (
            <Pressable
              key={option.value}
              accessibilityRole="button"
              accessibilityState={{ selected: active }}
              onPress={() => onToggle(option.value)}
              style={[
                styles.chip,
                { backgroundColor: active ? colors.primary : colors.surface, borderColor: active ? colors.primary : colors.border },
              ]}>
              <Txt variant="label" color={active ? 'onPrimary' : 'text'}>
                {option.label}
              </Txt>
            </Pressable>
          );
        })}
      </View>
      {error ? (
        <Txt variant="caption" color="danger" accessibilityRole="alert">
          {error}
        </Txt>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  field: { gap: spacing.sm },
  row: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },
  chip: { minHeight: 40, justifyContent: 'center', paddingHorizontal: spacing.md, borderRadius: radius.pill, borderWidth: 1 },
});
