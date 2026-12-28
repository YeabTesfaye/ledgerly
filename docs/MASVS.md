# OWASP MASVS v2 mapping

A self-assessment, not a certification or an independent test. Status: **Met**, **Partial**, **Not met** or **N/A**. Paths are under `mobile/` unless they start with `api/`.

## STORAGE

| Control | Status | How Ledgerly meets it | Where | Verify |
| --- | --- | --- | --- | --- |
| STORAGE-1: store sensitive data securely | Met | Only the refresh token and the lock setting are persisted, in Keychain/Keystore, this device only. Access token and fetched data stay in memory. No AsyncStorage (lint rule). | `src/auth/storage.ts`, `eslint.config.js` | `npm run lint`; inspect app storage on a rooted emulator |
| STORAGE-2: prevent leakage | Partial | No console logging (lint rule), Android backup off, cache cleared on sign-out. Screen capture is only blocked in Android release builds; the keyboard cache is not managed. | `app.json`, `src/auth/AuthProvider.tsx` | Watch `adb logcat` while signing in |

## CRYPTO

| Control | Status | How Ledgerly meets it | Where | Verify |
| --- | --- | --- | --- | --- |
| CRYPTO-1: strong cryptography | Met | No custom crypto. Platform TLS and keystore on the phone; argon2id, HMAC-SHA256 and `crypto/rand` on the server. | `api/internal/auth/` | `go test ./internal/auth/` |
| CRYPTO-2: key management | Met | The app holds no keys of its own; the OS manages storage keys. The signing secret stays on the server and must be 32+ bytes. | `api/internal/config/config.go` | `node scripts/check-secrets.mjs` |

## AUTH

| Control | Status | How Ledgerly meets it | Where | Verify |
| --- | --- | --- | --- | --- |
| AUTH-1: secure authentication and authorization | Met | Short access tokens, rotating refresh tokens with reuse detection, one refresh in flight, forced sign-out on reuse. The server authorizes every request. | `src/auth/session.ts`, `api/internal/auth/service.go` | `session.test.ts`, `service_test.go` |
| AUTH-2: secure local authentication | Partial | Optional app lock using the device's biometrics or passcode. It hides the UI but is **not** cryptographically bound to the token, and does **not** replace server authentication. | `src/auth/AppLock.tsx` | Turn it on, background the app, reopen |
| AUTH-3: extra authentication for sensitive operations | Partial | Turning app lock off needs the device check. Payments and member removal do not ask again. | `src/auth/AppLock.tsx` | Try to turn the lock off and cancel |

## NETWORK

| Control | Status | How Ledgerly meets it | Where | Verify |
| --- | --- | --- | --- | --- |
| NETWORK-1: secure traffic | Met | HTTPS required, except a development build talking to a private-network address. Responses are validated with Zod. | `src/config.ts`, `src/api/http.ts` | `lib.test.ts`, `client.test.ts` |
| NETWORK-2: identity pinning | Partial | Optional, off by default, needs a development build. Not verified on a device. See [SECURITY.md](SECURITY.md#certificate-pinning-optional-off-by-default). | `plugins/withCertificatePinning.js` | `pinning.test.ts`; then a proxy against a release build |

## PLATFORM

| Control | Status | How Ledgerly meets it | Where | Verify |
| --- | --- | --- | --- | --- |
| PLATFORM-1: secure IPC | Met | The only external entry is `ledgerly://invite`. The code's shape is checked, it only pre-fills a field, and joining needs a tap by a signed-in user. | `src/lib/inviteCode.ts`, `src/app/invite.tsx` | In a development build, open a malformed link |
| PLATFORM-2: secure WebViews | N/A | No WebViews. | | Search for `WebView` |
| PLATFORM-3: secure UI | Partial | App switcher preview protected on iOS; `FLAG_SECURE` in Android release builds (off in Expo Go so screenshots work). Passwords masked. | `src/lib/privacy.ts` | Open the app switcher on a release build |

## CODE

| Control | Status | How Ledgerly meets it | Where | Verify |
| --- | --- | --- | --- | --- |
| CODE-1: up-to-date platform | Partial | Current Expo SDK; minimum OS versions are the SDK defaults, not chosen for security. | `package.json` | `npx expo config --type introspect` |
| CODE-2: enforce updates | Not met | No minimum-version check or forced update. | | |
| CODE-3: no known-vulnerable components | Met (high and above) | Lockfiles, `npm audit`, govulncheck and Trivy in CI. Moderate tooling findings are [accepted](SECURITY.md#accepted-risks). No secrets in the bundle, checked in CI. | `.github/workflows/ci.yml`, `scripts/check-secrets.mjs` | `make security` |
| CODE-4: validate untrusted input | Met | Zod on forms and every response, deep-link validation, strict server decoding. The server is the authority. | `src/features/`, `src/api/schemas.ts`, `api/internal/httpapi/validate.go` | `expenseForm.test.tsx`, `validate_test.go` |

## RESILIENCE

Anything running on the user's device can be inspected and changed by its owner. Ledgerly therefore keeps **no secrets and no trust decisions in the app** and does not rely on obscurity: a modified app can only do what its user's token already allows.

| Control | Status | Notes |
| --- | --- | --- |
| RESILIENCE-1: platform integrity | Not met | No root or jailbreak detection. It is bypassable and annoys legitimate users; consider Play Integrity or App Attest for a higher-risk product. |
| RESILIENCE-2: anti-tampering | Not met | Store signing only. |
| RESILIENCE-3: anti-static analysis | Not met | No obfuscation beyond the standard release bytecode. |
| RESILIENCE-4: anti-dynamic analysis | Not met | No anti-debugging. |

## PRIVACY

| Control | Status | How Ledgerly meets it | Where | Verify |
| --- | --- | --- | --- | --- |
| PRIVACY-1: minimise access | Met | Name, email and expense data only. No location, contacts, camera, ads or analytics. | `app.json` | Check requested permissions on a release build |
| PRIVACY-2: prevent identification | Partial | No advertising or tracking IDs. Household members see each other's email. | `api/internal/httpapi/dto.go` | List members |
| PRIVACY-3: transparency | Partial | Short in-app privacy note. No full policy or retention period. | `src/app/privacy.tsx` | Open **What we store about you** |
| PRIVACY-4: user control | Not met | Users can leave households and edit their own expenses, but cannot delete or export their account. | | |
