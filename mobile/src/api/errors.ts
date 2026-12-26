/** Every failed request becomes one of these, with a message safe to show. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly fields: Record<string, string> = {},
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export const networkError = () =>
  new ApiError(0, 'network', 'Cannot reach the server. Check your connection and try again.');

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    const details = Object.entries(error.fields).map(([field, text]) => `${field} ${text}`);
    return details.length ? details.join('\n') : error.message;
  }
  return 'Something went wrong.';
}
