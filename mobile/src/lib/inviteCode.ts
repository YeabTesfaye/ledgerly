/**
 * SEC: platform-deeplink-validation
 * A link is input from anyone. Accept only something shaped like a code, and
 * only ever use it to pre-fill a field: joining always needs a tap.
 */
export function parseInviteCode(value: unknown): string | null {
  if (typeof value !== 'string' || value.length > 40) return null;
  const compact = value.toUpperCase().replace(/[\s-]/g, '');
  if (!/^[0-9A-TV-Z]{16}$/.test(compact)) return null;
  return compact.match(/.{4}/g)!.join('-');
}

// Kept in memory only, while the user signs in.
let pending: string | null = null;
export const pendingInvite = {
  set: (code: string) => {
    pending = code;
  },
  peek: () => pending,
  clear: () => {
    pending = null;
  },
};
