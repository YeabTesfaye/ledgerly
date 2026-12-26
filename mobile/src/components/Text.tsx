import { Text, type TextProps } from 'react-native';

import { type as typeScale, useColors, type Colors } from '@/theme';

type Props = TextProps & { variant?: keyof typeof typeScale; color?: keyof Colors };

export function Txt({ variant = 'body', color = 'text', style, ...rest }: Props) {
  const colors = useColors();
  return <Text style={[typeScale[variant], { color: colors[color] }, style]} {...rest} />;
}
