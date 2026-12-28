# Threat model

## Assets

1. Account credentials and session tokens
2. Household financial data: expenses, notes, balances, payments
3. Personal data: names and emails
4. Integrity of balances (who owes whom)
5. The server's signing secret and database

## Actors

| Actor | Can | Wants |
| --- | --- | --- |
| Outsider | Call the API, register an account | Read or change households they are not in |
| Malicious member | Everything a member may do | Shift debts onto others, hide changes |
| Ex-member | Remember IDs, keep an old app installed | Keep access |
| Stolen phone | Hold the device, maybe unlocked | Read data, use the session |
| Network attacker | Read or alter traffic on the same Wi-Fi | Steal tokens, change data |

## Trust boundaries

```mermaid
flowchart LR
    subgraph B1[User's device: not trusted by the server]
        App --- Keychain
    end
    subgraph B2[Server]
        API
    end
    subgraph B3[Data]
        DB[(PostgreSQL)]
    end
    Mail[Mail server]
    App -- "1: internet" --> API
    API -- "2: database connection" --> DB
    API -- "3: email leaves the system" --> Mail
    Link[Deep link from anyone] -- "4" --> App
```

## STRIDE

| # | Category | Threat | Actor | Control | Remaining risk |
| --- | --- | --- | --- | --- | --- |
| S1 | Spoofing | Password guessing or credential stuffing | Outsider | Rate limits, lockout, argon2id, password rules | No MFA; slow distributed guessing |
| S2 | Spoofing | Forged access token | Outsider | HS256 pinned, issuer, audience and expiry checked | A leaked signing secret forges anything |
| S3 | Spoofing | Stolen refresh token replayed | Network, phone | Rotation, reuse detection revokes the session, keychain storage | A thief who refreshes first works until the real app next refreshes |
| S4 | Spoofing | Guessing or reusing invite codes | Outsider | 80-bit codes, hashed, single use, 48 h, rate limit | Whoever receives a forwarded code can use it |
| T1 | Tampering | Editing someone else's expense | Member | Creator-or-owner check, audit | Owners can edit anything in their household |
| T2 | Tampering | Inventing debts | Member | Participants must be members; payments bounded by what is owed | A member can add a false expense; others must notice and dispute |
| T3 | Tampering | Traffic altered in transit | Network | HTTPS outside local development; response validation; optional pinning | Local development uses HTTP |
| T4 | Tampering | SQL injection or unexpected fields | Outsider | sqlc parameters, strict decoding | |
| R1 | Repudiation | "I never changed that amount" | Member | Audit of edits, deletions and payments | Log is not tamper-evident or visible in the app |
| I1 | Information disclosure | Reading another household (broken object authorization) | Outsider | Central membership check, scoped queries, 404, tests over every route | A new query that forgets the scope; review and tests guard it |
| I2 | Information disclosure | Access after removal | Ex-member | Membership read on every request; their pending invites revoked | Data they already saw or copied |
| I3 | Information disclosure | Data read from a lost phone | Stolen phone | App lock, keychain, app-switcher protection, log out all devices | An unlocked phone with app lock off is open |
| I4 | Information disclosure | Secrets or personal data in logs or errors | Outsider | Route-pattern logging, no bodies, generic errors | |
| I5 | Information disclosure | Finding out which emails have accounts | Outsider | Uniform login errors and timing | Registration still says "already registered" |
| D1 | Denial of service | Request floods, huge bodies, slow clients | Outsider | Body, header and time limits; bounded hashing; rate limits on sensitive routes | No protection against large distributed floods |
| D2 | Denial of service | Locking a victim out | Outsider | Lock is short and capped at 15 minutes | Accepted |
| E1 | Elevation of privilege | Member acts as owner | Member | `Owner` routes; role re-checked under a row lock; last owner protected | |
| E2 | Elevation of privilege | Crafted deep link acts for the user | Outsider | Link only pre-fills a code; joining needs a tap | A user can be talked into joining a stranger's household |

## Out of scope

Compromised server hosts, malicious operators, a rooted phone running malware, and supply-chain compromise beyond the scanning and pinning in CI.
