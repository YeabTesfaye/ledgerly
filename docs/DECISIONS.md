# Decisions

| Decision | Reason | Cost |
| --- | --- | --- |
| The repository root is the monorepo root (no extra `ledgerly/` folder) | The working folder was empty and dedicated to this project | Folder name differs from the product name |
| Standard library router, no web framework | Go's `ServeMux` handles methods and path parameters; fewer dependencies | Middleware chains are written by hand |
| Route table with an access level per route | Authorization is visible in one place and testable in a loop | A little indirection |
| `encoding/json/v2` | Rejects duplicate keys and matches names case-sensitively | Needs Go 1.27; `Deterministic` set for stable output |
| sqlc + pgx + goose | Real SQL, type-checked code, migrations embedded in the binary | A generation step after changing queries |
| Session checked on every request | Sign-out and reuse detection apply at once | One indexed query per request |
| 404 for outsiders, 403 for members without the role | Does not reveal which households exist | Slightly less helpful errors |
| One currency per household | Exchange rates are a product of their own | No mixed-currency trips |
| Leftover cents go to the first users in ID order | Splits always sum exactly and do not depend on request order | The same people absorb the extra cent |
| Former members stay in balances | Debts do not disappear when someone leaves | Their name remains visible |
| Integration tests use `TEST_DATABASE_URL`, not Testcontainers | Smaller dependency tree; CI already provides Postgres | A database must be running |
| Ports 8088 (API) and 5433 (Postgres) | Common defaults are often taken | Remember the unusual numbers |
| UUIDv7 IDs | Unguessable and index-friendly | They reveal creation time |
| Access token in memory, refresh token in keychain | The least that must survive a restart | One refresh on cold start |
| Expo SDK 58, Expo Go first | Runs on a phone with no paid account or native build | Pinning and custom URL schemes need a development build |
| Jest 30 and an npm `parse5` override | Match the SDK and clear high-severity audit findings | Revisit when upstream updates |
| Android screenshots blocked in release builds only | Lets portfolio screenshots be taken in Expo Go | Development builds are not protected |
| `unstable_settings.anchor` for the welcome screen | Signed-out users otherwise landed on the sign-in screen | The API is marked unstable by Expo Router |

Accepted risks are listed in [SECURITY.md](SECURITY.md#accepted-risks).
