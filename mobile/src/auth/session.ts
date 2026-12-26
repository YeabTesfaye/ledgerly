import { ApiError } from '@/api/errors';
import type { Tokens } from '@/api/schemas';

import type { TokenStorage } from './storage';

/** Why the user ended up signed out, so the UI can explain it. */
export type SignOutReason = 'user' | 'expired' | 'security';

type Listener = (reason: SignOutReason) => void;

/** Holds the tokens and makes sure only one refresh runs at a time. */
export class SessionManager {
  private accessToken: string | null = null;
  private refreshing: Promise<string> | null = null;
  // Bumped on every sign in or out, so a slow refresh cannot undo a sign out.
  private generation = 0;
  private listeners = new Set<Listener>();

  constructor(
    private readonly storage: TokenStorage,
    private readonly rotate: (refreshToken: string) => Promise<Tokens>,
  ) {}

  onSignedOut(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  getAccessToken(): string | null {
    return this.accessToken;
  }

  getRefreshToken(): Promise<string | null> {
    return this.storage.read();
  }

  async hasSession(): Promise<boolean> {
    return (await this.storage.read()) !== null;
  }

  async start(tokens: Tokens): Promise<void> {
    this.generation++;
    this.refreshing = null;
    await this.storage.write(tokens.refreshToken);
    this.accessToken = tokens.accessToken;
  }

  /**
   * SEC: auth-single-flight
   * Refresh tokens work once. If two requests refreshed in parallel, the second
   * would look like theft to the server and end the session. So every caller
   * shares the same in-flight promise.
   */
  refresh(): Promise<string> {
    if (!this.refreshing) {
      const run: Promise<string> = this.doRefresh().finally(() => {
        if (this.refreshing === run) this.refreshing = null;
      });
      this.refreshing = run;
    }
    return this.refreshing;
  }

  private async doRefresh(): Promise<string> {
    const generation = this.generation;
    const current = await this.storage.read();
    if (!current) {
      // Nothing stored and nothing in memory means we are already signed out.
      if (this.accessToken) await this.end('expired');
      throw new ApiError(401, 'unauthorized', 'Please sign in again.');
    }
    try {
      const tokens = await this.rotate(current);
      if (generation !== this.generation) throw new ApiError(401, 'unauthorized', 'Signed out.');
      // Save the new refresh token before anyone uses the new access token.
      await this.storage.write(tokens.refreshToken);
      if (generation !== this.generation) {
        // Signed out while saving: do not leave a token behind.
        await this.storage.clear();
        throw new ApiError(401, 'unauthorized', 'Signed out.');
      }
      this.accessToken = tokens.accessToken;
      return tokens.accessToken;
    } catch (error) {
      // SEC: auth-forced-logout
      // Only a definite "no" signs the user out. Being offline must not.
      if (generation === this.generation && error instanceof ApiError && error.status === 401) {
        await this.end(error.code === 'refresh_token_reused' ? 'security' : 'expired');
      }
      throw error;
    }
  }

  /** SEC: storage-clear-on-logout */
  async end(reason: SignOutReason): Promise<void> {
    this.generation++;
    this.refreshing = null;
    this.accessToken = null;
    await this.storage.clear();
    this.listeners.forEach((listener) => listener(reason));
  }
}
