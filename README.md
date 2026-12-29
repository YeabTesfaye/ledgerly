# Ledgerly

[![CI](https://github.com/YeabTesfaye/ledgerly/actions/workflows/ci.yml/badge.svg)](https://github.com/YeabTesfaye/ledgerly/actions/workflows/ci.yml)

**A shared-expense app for households, built to show what a secure full-stack mobile app looks like.** Expo (React Native, TypeScript) on the phone, Go and PostgreSQL behind it.

All data in this repository is fake.

## Screenshots

![Balances, expense list and the add expense form](docs/screenshots/cover.png)

The app running in Expo Go on an **Android emulator** against the local API, with the demo data. It has not been tested on a physical phone or on iOS.

| Households | Expenses | Balances |
| :---: | :---: | :---: |
| <img src="docs/screenshots/1-households.png" width="250" alt="List of households"> | <img src="docs/screenshots/2-expenses.png" width="250" alt="Expense list with search"> | <img src="docs/screenshots/3-balances.png" width="250" alt="Balances and suggested payments"> |
| One account, several households, each with its own currency and role. | Who paid what and when, newest first, with search. | Who is owed, who owes, and the payments that settle it. |

| Add expense | Members | Security |
| :---: | :---: | :---: |
| <img src="docs/screenshots/4-add-expense.png" width="250" alt="Form for a new expense"> | <img src="docs/screenshots/5-members.png" width="250" alt="Members and an invite code"> | <img src="docs/screenshots/6-settings.png" width="250" alt="Profile and security settings"> |
| Categories, payer, and an equal or exact split. | Roles, and single-use invite codes that expire. | App lock, privacy notice, and logging out everywhere. |

## Features

- Accounts, households, and owner and member roles
- Invite by single-use code (email is delivered to a local mail catcher)
- Expenses with equal or exact splits, categories, notes, search and paging
- Balances, a short list of suggested payments, and settling up
- Optional app lock with Face ID, fingerprint or passcode
- Light and dark theme; loading, empty and error states

## Architecture

```mermaid
flowchart LR
    subgraph Phone
        UI[Expo Router screens] --> Q[TanStack Query]
        Q --> C[API client<br/>Zod validation, single-flight refresh]
        C --> K[(Keychain / Keystore<br/>refresh token)]
    end
    subgraph Server
        C -- HTTPS outside local dev --> M[Middleware<br/>request ID, logs, recover, headers]
        M --> A[Rate limit, authentication,<br/>household authorization]
        A --> H[Handlers]
        H --> S[sqlc queries over pgx]
        S --> DB[(PostgreSQL)]
        H --> SMTP[Mailpit]
    end
```

## Security highlights

- **Passwords and tokens:** argon2id; 15-minute access tokens; refresh tokens rotate, are stored only as hashes, and reuse ends the session. [Auth design](docs/SECURITY.md#authentication)
- **Authorization in one place:** every household route declares who may call it; outsiders get 404; tests loop over all routes. [Authorization](docs/SECURITY.md#authorization)
- **Abuse limits:** per-IP and per-user rate limits, login lockout with backoff, strict JSON, bounded bodies and amounts. [Rate limiting](docs/SECURITY.md#rate-limiting-and-lockout)
- **On the phone:** the refresh token lives only in the system keychain, responses are validated, and signing out clears everything. [MASVS mapping](docs/MASVS.md)
- **Local app lock and screen privacy**, with their limits stated plainly. [MASVS: AUTH and PLATFORM](docs/MASVS.md#auth)
- **Pipeline:** gosec, govulncheck, golangci-lint, semgrep, gitleaks, npm audit and Trivy run on every pull request. [Accepted risks](docs/SECURITY.md#accepted-risks)

More: [threat model](docs/THREAT_MODEL.md) · [API guide](docs/API.md) · [decisions](docs/DECISIONS.md) · [MASVS](docs/MASVS.md)

## Quick start

You need Docker, Node.js (CI uses 26) and the Expo Go app. Go is only needed to run the Go tests.

```bash
make up        # Postgres, API and Mailpit
make seed      # four households, three users
make install   # mobile dependencies
make mobile    # scan the QR code with Expo Go
```

Demo users: `alex@example.com`, `bea@example.com`, `cam@example.com`, all with password `ledgerly-demo-only`.

Without `make`:

```bash
docker compose up -d --build --wait
docker compose exec -T api /seed
cd mobile && npm ci && npx expo start
```

| Service | Address |
| --- | --- |
| API | http://localhost:8088/v1/health |
| Mailpit (invite emails) | http://localhost:8025 |
| PostgreSQL | localhost:5433 |

### Connecting a real phone

These steps have not been tried on a physical phone yet. The phone and computer must be on the same Wi-Fi. In development the app takes the computer's address from Expo and calls port 8088 on it, so usually there is nothing to set. If it cannot connect:

1. Find your computer's LAN IP (`ipconfig` on Windows, `ipconfig getifaddr en0` on macOS).
2. Copy `mobile/.env.example` to `mobile/.env` and set `EXPO_PUBLIC_API_URL=http://<that-ip>:8088`.
3. Restart Expo, and allow ports 8088 and 8081 through your firewall.
4. Check from the phone's browser: `http://<that-ip>:8088/v1/health`.

Plain HTTP is accepted only for local network addresses in a development build. Development mode is not safe to expose to the internet.

### Troubleshooting

| Problem | Fix |
| --- | --- |
| Port 8025 is taken | `make up MAILPIT_PORT=8026` |
| Port 8081 is taken | `cd mobile && npx expo start --port 8082` |
| `spawn EPERM` or "Access is denied" from npm on Windows (cmd.exe blocked) | In Git Bash, run `export npm_config_script_shell='C:\Program Files\Git\bin\bash.exe'` first |
| A floating button covers **Members** or **Settings** in Expo Go | Developer menu → turn off **Tools button** |
| `ledgerly://` invite links do nothing | Expo Go does not register the app's scheme. Type the code, or use a development build |

## Tests and CI

```bash
make test       # Go unit and integration tests, then Jest
make lint       # gofmt, go vet, golangci-lint, tsc, ESLint
make security   # the scanners CI runs
```

- **API:** unit tests for auth and money maths; integration tests against a real PostgreSQL that validate every response against [`docs/openapi.yaml`](docs/openapi.yaml); a dedicated authorization suite.
- **Mobile:** Jest and React Native Testing Library for the auth flow, token refresh, response validation and the expense form.
- **CI:** [`.github/workflows/ci.yml`](.github/workflows/ci.yml), with actions pinned to commit SHAs and a read-only token.
