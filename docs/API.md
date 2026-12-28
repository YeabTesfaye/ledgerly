# API guide

The full contract is [`openapi.yaml`](openapi.yaml). The integration tests validate every response against it, and fail if a route is missing from it. To browse it, paste it into any OpenAPI viewer.

## Conventions

- Base path `/v1`. JSON in and out. Send `Content-Type: application/json`.
- Authenticate with `Authorization: Bearer <access token>`.
- Amounts are integer cents. Dates are `YYYY-MM-DD`.
- Unknown fields and unknown query parameters are rejected.
- Errors always look like this:

```json
{"error": {"code": "not_found", "message": "Not found.", "requestId": "37af2949-..."}}
```

| Status | Typical `code` |
| --- | --- |
| 401 | `unauthorized`, `invalid_credentials`, `invalid_refresh_token`, `refresh_token_reused` |
| 403 | `forbidden` |
| 404 | `not_found`, `invalid_invite` |
| 409 | `email_taken`, `already_member`, `last_owner`, `exceeds_balance` |
| 422 | `validation_failed` (with `fields`) |
| 429 | `rate_limited`, `account_locked` (with `Retry-After`) |

## Examples

Run `make up` and `make seed` first. These use [`jq`](https://jqlang.org).

```bash
B=http://localhost:8088/v1

# Sign in
LOGIN=$(curl -s $B/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"alex@example.com","password":"ledgerly-demo-only"}')
TOKEN=$(echo "$LOGIN" | jq -r .tokens.accessToken)
ME=$(echo "$LOGIN" | jq -r .user.id)
AUTH="Authorization: Bearer $TOKEN"

# Rotate the refresh token (each one works once)
curl -s $B/auth/refresh -H 'Content-Type: application/json' \
  -d "{\"refreshToken\":\"$(echo "$LOGIN" | jq -r .tokens.refreshToken)\"}"

# Households
curl -s $B/households -H "$AUTH"
HID=$(curl -s $B/households -H "$AUTH" | jq -r '.households[0].id')

# Add an expense split equally
curl -s $B/households/$HID/expenses -H "$AUTH" -H 'Content-Type: application/json' -d "{
  \"description\": \"Light bulbs\", \"category\": \"household\",
  \"amountCents\": 1250, \"currency\": \"EUR\", \"paidBy\": \"$ME\",
  \"spentOn\": \"$(date +%F)\",
  \"split\": {\"type\": \"equal\", \"userIds\": [\"$ME\"]}
}"

# Search and page through expenses (pass nextCursor back as cursor)
curl -s "$B/households/$HID/expenses?limit=5&q=groceries" -H "$AUTH"

# Who owes whom
curl -s $B/households/$HID/balances -H "$AUTH"

# Invite someone; the code is shown once and emailed to Mailpit
curl -s $B/households/$HID/invites -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"email":"dana@example.com"}'
```

For an exact split use `"split": {"type": "exact", "shares": [{"userId": "...", "amountCents": 1250}]}`. To record a payment, `POST /households/{id}/settlements` with `fromUserId`, `toUserId` and `amountCents`.
