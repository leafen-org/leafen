package v3

import (
	"context"
	"encoding/json"
)

// Locks, in Google's contentRestrictions: a read-only item's name, description
// and content stay as they are until an editor lifts the lock — or only its
// owner, when the owner set it so — and an approval may lock it too.

type restriction struct {
	ReadOnly        bool   `json:"readOnly"`
	Reason          string `json:"reason,omitempty"`
	User            string `json:"user,omitempty"`
	Time            string `json:"time,omitempty"`
	OwnerRestricted bool   `json:"ownerRestricted,omitempty"`
	System          bool   `json:"system,omitempty"`
}

type restrictionInput struct {
	ReadOnly        *bool  `json:"readOnly"`
	Reason          string `json:"reason"`
	OwnerRestricted bool   `json:"ownerRestricted"`
}

func (item *file) restrictions() []restriction {
	if !item.Restrictions.Valid || item.Restrictions.String == "" {
		return nil
	}
	var list []restriction
	_ = json.Unmarshal([]byte(item.Restrictions.String), &list)
	return list
}

// locked says whether the item is read-only, and whether only its owner may
// lift that.
func (item *file) locked() (bool, bool) {
	for _, r := range item.restrictions() {
		if r.ReadOnly {
			return true, r.OwnerRestricted || r.System
		}
	}
	return false, false
}

func (r restriction) resource(person member) contentRestrictionWire {
	resource := contentRestrictionWire{ReadOnly: r.ReadOnly, Type: "globalContentRestriction",
		OwnerRestricted: r.OwnerRestricted, SystemRestricted: r.System, Reason: r.Reason, RestrictionTime: r.Time}
	if r.User != "" {
		resource.RestrictingUser = &restrictingUserWire{Kind: "drive#user", PermissionID: r.User, Me: r.User == person.UserID}
	}
	return resource
}

// ownsLocks says whether a person holding role may set or lift a lock only
// an item's owner may: its owner, or in a shared drive, which owns its items,
// the drive's managers, as Google's ownerRestricted says.
func ownsLocks(item *file, role string) bool {
	return role == "owner" || item.Drive.Valid && role == "organizer"
}

// restrict sets or lifts an item's lock: an editor locks it, and lifts a
// lock unless only the owner may (ownsLocks); an approval's lock is lifted
// only with the approval.
func restrict(ctx context.Context, q querier, person member, item *file, role string, wanted []restrictionInput) error {
	if awaits, err := awaitsSignatures(ctx, q, item.ID); err != nil {
		return err
	} else if awaits {
		return forbidden("signaturesAwaited", "The file is locked while its signatures are awaited; cancel the request to change it.")
	}
	locked, ownerOnly := item.locked()
	lock := false
	var next restriction
	for _, w := range wanted {
		if w.ReadOnly != nil && *w.ReadOnly {
			lock = true
			next = restriction{ReadOnly: true, Reason: w.Reason, User: person.UserID, Time: Now(), OwnerRestricted: w.OwnerRestricted}
		}
	}
	switch {
	case !atLeast(role, "writer"):
		return forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	case lock && next.OwnerRestricted && !ownsLocks(item, role):
		return forbidden("insufficientFilePermissions", "Only the owner, or a shared drive's managers, can lock an item so that only they can unlock it.")
	case locked && ownerOnly && !ownsLocks(item, role):
		return forbidden("insufficientFilePermissions", "Only the owner, or a shared drive's managers, can change this item's lock.")
	}
	return setRestrictions(ctx, q, item.ID, lock, next)
}

func setRestrictions(ctx context.Context, q querier, id string, lock bool, r restriction) error {
	var value any
	if lock {
		text, err := json.Marshal([]restriction{r})
		if err != nil {
			return err
		}
		value = string(text)
	}
	_, err := q.ExecContext(ctx, `UPDATE files SET content_restrictions = ? WHERE id = ?`, value, id)
	return err
}
