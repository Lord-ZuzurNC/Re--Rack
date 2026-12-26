package models

import (
	"encoding/json"
	"reflect"
	"time"

	"gorm.io/gorm"
)

// AuditEvent is one business change, written in the transaction of the
// change itself: both commit or neither does. ActorID and TargetID carry no
// foreign key so the event outlives a deleted account or item.
type AuditEvent struct {
	ID         uint              `gorm:"primaryKey" json:"id"`
	At         time.Time         `gorm:"not null;index" json:"at"`
	ActorID    uint              `gorm:"not null;index" json:"actor_id"`
	Action     string            `gorm:"not null" json:"action"`
	TargetKind Kind              `gorm:"not null;index:idx_audit_target,priority:1" json:"target_kind"`
	TargetID   uint              `gorm:"not null;index:idx_audit_target,priority:2" json:"target_id"`
	ProjectID  *uint             `gorm:"index" json:"project_id"`
	Changes    map[string]Change `gorm:"type:jsonb;serializer:json" json:"changes"`
}

// Change is a field before and after; nil on the side where the target did not exist.
type Change struct {
	Before any `json:"before"`
	After  any `json:"after"`
}

// auditFields is the whitelist of fields an event may carry: placement,
// ownership, roles and decisions. Names, emails, notes, reasons and payloads
// never enter the log.
var auditFields = []string{
	"building_id", "floor_id", "room_id", "parent_type", "parent_id", "u_position", "rail",
	"project_id", "account_id", "role", "global_role", "deactivated", "status", "item_kind", "item_id", "closed",
}

// AuditChanges lists the whitelisted fields that differ between before and
// after (either may be nil: a creation or a deletion).
func AuditChanges(before, after any) map[string]Change {
	b, a := auditView(before), auditView(after)
	out := map[string]Change{}
	for _, f := range auditFields {
		bv, bok := b[f]
		av, aok := a[f]
		if (bok || aok) && !reflect.DeepEqual(bv, av) {
			out[f] = Change{Before: bv, After: av}
		}
	}
	return out
}

func auditView(v any) map[string]any {
	out := map[string]any{}
	if v == nil || reflect.ValueOf(v).IsNil() {
		return out
	}
	raw, _ := json.Marshal(v) // models always marshal: the API returns them
	json.Unmarshal(raw, &out)
	return out
}

// Audit records action by actor on target, with the whitelisted changes
// between before and after, in tx. project is 0 when none applies.
func Audit(tx *gorm.DB, actor uint, action string, k Kind, target, project uint, changes map[string]Change) error {
	e := AuditEvent{At: time.Now().UTC(), ActorID: actor, Action: action, TargetKind: k, TargetID: target, Changes: changes}
	if project != 0 {
		e.ProjectID = &project
	}
	return tx.Create(&e).Error
}
