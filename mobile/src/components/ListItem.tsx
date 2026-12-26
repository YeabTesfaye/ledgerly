import { Pressable, StyleSheet, View } from 'react-native';

import { spacing } from '@/theme';

import { Card } from './Card';
import { Txt } from './Text';

type Props = {
  title: string;
  subtitle?: string;
  value?: string;
  valueColor?: 'text' | 'positive' | 'negative' | 'textMuted';
  onPress?: () => void;
};

export function ListItem({ title, subtitle, value, valueColor = 'text', onPress }: Props) {
  return (
    <Pressable
      accessibilityRole={onPress ? 'button' : undefined}
      disabled={!onPress}
      onPress={onPress}
      style={({ pressed }) => ({ opacity: pressed ? 0.7 : 1 })}>
      <Card style={styles.row}>
        <View style={styles.text}>
          <Txt variant="heading" numberOfLines={1}>
            {title}
          </Txt>
          {subtitle ? (
            <Txt variant="caption" color="textMuted">
              {subtitle}
            </Txt>
          ) : null}
        </View>
        {value ? (
          <Txt variant="amount" color={valueColor}>
            {value}
          </Txt>
        ) : null}
      </Card>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  text: { flex: 1, gap: spacing.xs },
});
