import { parseInviteCode } from '@/lib/inviteCode';
import { centsToInput, parseAmount } from '@/lib/money';

it('parses money without floating point', () => {
  expect(parseAmount('0.07')).toBe(7);
  expect(parseAmount('1.1')).toBe(110);
  expect(parseAmount(' 12 ')).toBe(1200);
  expect(parseAmount('10000000.00')).toBe(1_000_000_000);
  expect(parseAmount('10000000.01')).toBeNull();
  expect(centsToInput(5)).toBe('0.05');
});

it('accepts only well-formed invite codes from links', () => {
  expect(parseInviteCode('7kq2m9xf4tbd0hra')).toBe('7KQ2-M9XF-4TBD-0HRA');
  expect(parseInviteCode('7KQ2-M9XF-4TBD-0HRA')).toBe('7KQ2-M9XF-4TBD-0HRA');
  for (const bad of [undefined, ['a', 'b'], '', 'javascript:alert(1)', '../../settings', 'A'.repeat(500)]) {
    expect(parseInviteCode(bad)).toBeNull();
  }
});
