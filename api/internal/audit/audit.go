// Package audit records security-relevant actions.
package audit

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"ledgerly/api/internal/store"
)

// Action names one kind of event.
type Action string

// SEC: audit-log
const (
	Register         Action = "auth.register"
	Login            Action = "auth.login"
	LoginFailed      Action = "auth.login_failed"
	LoginLocked      Action = "auth.login_locked"
	Logout           Action = "auth.logout"
	LogoutAll        Action = "auth.logout_all"
	RefreshReused    Action = "auth.refresh_reuse_detected"
	HouseholdCreated Action = "household.created"
	HouseholdRenamed Action = "household.renamed"
	HouseholdDeleted Action = "household.deleted"
	InviteCreated    Action = "invite.created"
	InviteAccepted   Action = "invite.accepted"
	InviteRevoked    Action = "invite.revoked"
	RoleChanged      Action = "member.role_changed"
	MemberRemoved    Action = "member.removed"
	MemberLeft       Action = "member.left"
	ExpenseUpdated   Action = "expense.updated"
	ExpenseDeleted   Action = "expense.deleted"
	Settled          Action = "settlement.created"
)

// Event is one audit row. Zero UUIDs are stored as NULL. Detail must never hold
// passwords, tokens, invite codes or free text typed by users.
type Event struct {
	Action      Action
	ActorID     uuid.UUID
	HouseholdID uuid.UUID
	TargetID    uuid.UUID
	IP          string
	Detail      string
}

// Write stores e. Pass a transaction's Queries to commit it with the change.
func Write(ctx context.Context, q *store.Queries, e Event) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("new id: %w", err)
	}
	err = q.InsertAuditEvent(ctx, store.InsertAuditEventParams{
		ID:          id,
		ActorID:     optional(e.ActorID),
		HouseholdID: optional(e.HouseholdID),
		Action:      string(e.Action),
		TargetID:    optional(e.TargetID),
		Ip:          e.IP,
		Detail:      e.Detail,
	})
	if err != nil {
		return fmt.Errorf("write audit event %s: %w", e.Action, err)
	}
	return nil
}

func optional(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}
