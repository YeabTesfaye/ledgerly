-- SEC: authz-household
-- Expense lookups always include household_id.

-- name: CreateExpense :one
INSERT INTO expenses (id, household_id, description, note, category, amount_cents,
                      currency, paid_by, split_type, spent_on, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: GetExpense :one
SELECT * FROM expenses WHERE id = $1 AND household_id = $2;

-- name: GetExpenseForUpdate :one
SELECT * FROM expenses WHERE id = $1 AND household_id = $2 FOR UPDATE;

-- Keyset pagination on (spent_on, id). Each filter is skipped when NULL.
-- name: ListExpenses :many
SELECT * FROM expenses
WHERE household_id = sqlc.arg(household_id)
  AND (sqlc.narg(paid_by)::uuid IS NULL OR paid_by = sqlc.narg(paid_by))
  AND (sqlc.narg(category)::text IS NULL OR category = sqlc.narg(category))
  AND (sqlc.narg(from_date)::date IS NULL OR spent_on >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR spent_on <= sqlc.narg(to_date))
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(description), lower(sqlc.narg(search))) > 0)
  AND (sqlc.narg(cursor_date)::date IS NULL
       OR (spent_on, id) < (sqlc.narg(cursor_date)::date, sqlc.narg(cursor_id)::uuid))
ORDER BY spent_on DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: UpdateExpense :one
UPDATE expenses SET
    description = $3, note = $4, category = $5, amount_cents = $6,
    paid_by = $7, split_type = $8, spent_on = $9, updated_at = now()
WHERE id = $1 AND household_id = $2
RETURNING *;

-- name: DeleteExpense :exec
DELETE FROM expenses WHERE id = $1 AND household_id = $2;

-- name: AddExpenseShare :exec
INSERT INTO expense_shares (expense_id, user_id, share_cents) VALUES ($1, $2, $3);

-- name: DeleteExpenseShares :exec
DELETE FROM expense_shares WHERE expense_id = $1;

-- name: ListSharesForExpenses :many
SELECT * FROM expense_shares
WHERE expense_id = ANY(sqlc.arg(expense_ids)::uuid[])
ORDER BY expense_id, user_id;

-- name: CreateSettlement :one
INSERT INTO settlements (id, household_id, from_user, to_user, amount_cents, currency, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListSettlements :many
SELECT * FROM settlements WHERE household_id = $1
ORDER BY created_at DESC, id DESC
LIMIT 100;

-- Net position per user: positive means the household owes them money.
-- name: HouseholdNetBalances :many
SELECT t.user_id, u.display_name, sum(t.cents)::bigint AS net_cents
FROM (
    SELECT e.paid_by AS user_id, e.amount_cents AS cents
    FROM expenses e WHERE e.household_id = $1
    UNION ALL
    SELECT s.user_id, -s.share_cents
    FROM expense_shares s JOIN expenses e ON e.id = s.expense_id
    WHERE e.household_id = $1
    UNION ALL
    SELECT from_user, amount_cents FROM settlements WHERE settlements.household_id = $1
    UNION ALL
    SELECT to_user, -amount_cents FROM settlements WHERE settlements.household_id = $1
) t
JOIN users u ON u.id = t.user_id
GROUP BY t.user_id, u.display_name
ORDER BY t.user_id;
