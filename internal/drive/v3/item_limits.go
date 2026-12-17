package v3

import (
	"context"
	"strings"
)

// An item's limits as a write gives them: its lock (contentRestrictions), who
// may copy, print or download it (copyRequiresWriterPermission and
// downloadRestrictions), who may share it on (writersCanShare) and whether a
// folder takes its parent's access (inheritedPermissionsDisabled). A new item
// takes them as one changed does, by the person's role on it, as Google's
// files.create takes the File's writable fields files.update does: one made
// with them is never out for a moment without them.

// givesLimits says whether a write gives any of an item's limits.
func (wanted *metadata) givesLimits() bool {
	return wanted.ContentRestrictions != nil || wanted.WritersCanShare != nil || wanted.CopyRequiresWriterPermission != nil ||
		wanted.DownloadRestrictions != nil || wanted.InheritedPermissionsDisabled != nil
}

// lockAsked sets or lifts an item's lock as a write asks (restrict), told in
// its activity.
func (api *API) lockAsked(ctx context.Context, q querier, person member, item *file, role string, wanted metadata) error {
	if wanted.ContentRestrictions == nil {
		return nil
	}
	if err := restrict(ctx, q, person, item, role, *wanted.ContentRestrictions); err != nil {
		return err
	}
	// An approval goes on though its lock is lifted, as Google's does: what
	// changes its content then takes back the approvals given (contentChanged).
	stays := false
	for _, asked := range *wanted.ContentRestrictions {
		stays = stays || asked.ReadOnly != nil && *asked.ReadOnly
	}
	if locked, _ := item.locked(); locked != stays {
		return api.record(ctx, q, person, item, "leafenLock", map[string]any{"locked": stays})
	}
	return nil
}

// limitColumn is a column of who may copy, share or inherit, as a write sets it.
type limitColumn struct {
	name  string
	value bool
}

// limitColumns are the columns a write sets of who may copy, share or take a
// folder's access, refused where the person's role on the item doesn't let
// them; changed says whether any differs from what the item has, a change of
// it as a share is (sharingModified).
func limitColumns(item *file, role string, wanted metadata) (columns []limitColumn, changed bool, err error) {
	// downloadRestrictions says the same as copyRequiresWriterPermission for
	// readers, and restricting writers restricts readers too, as Google's does.
	readers, writers := wanted.CopyRequiresWriterPermission, (*bool)(nil)
	if given := wanted.DownloadRestrictions; given != nil && given.ItemDownloadRestriction != nil {
		if given.ItemDownloadRestriction.RestrictedForReaders != nil {
			readers = given.ItemDownloadRestriction.RestrictedForReaders
		}
		if writers = given.ItemDownloadRestriction.RestrictedForWriters; writers != nil && *writers {
			readers = writers
		}
	}
	for _, each := range []struct {
		name  string
		value *bool
		has   bool
	}{
		{"writers_can_share", wanted.WritersCanShare, item.WritersCanShare},
		{"copy_requires_writer_permission", readers, item.CopyNeedsWriter},
		{"download_restricted_for_writers", writers, item.WritersRestricted},
		{"inherited_permissions_disabled", wanted.InheritedPermissionsDisabled, item.InheritedOff},
	} {
		if each.value == nil {
			continue
		}
		// A shared drive's items have no owner: its managers set who may
		// copy them and whether a folder inherits access, as Google's do
		// (who may share them is the shared drive's setting).
		switch {
		case item.Drive.Valid && each.name == "writers_can_share":
			return nil, false, forbidden("insufficientFilePermissions", "Who may share a shared drive's items is the shared drive's setting.")
		case item.Drive.Valid && role != "organizer":
			return nil, false, forbidden("insufficientFilePermissions", "Only a manager of the shared drive can change who may copy or inherit access.")
		case !item.Drive.Valid && role != "owner":
			return nil, false, forbidden("insufficientFilePermissions", "Only the owner can change who may share, copy or inherit access.")
		}
		if each.name == "inherited_permissions_disabled" && (!item.isFolder() || !item.Parent.Valid) {
			return nil, false, invalid("Only a folder inside another can have its access limited.")
		}
		columns = append(columns, limitColumn{each.name, *each.value})
		changed = changed || *each.value != each.has
	}
	return columns, changed, nil
}

// limitNew gives an item just made the limits its write gave (insertFile).
func (api *API) limitNew(ctx context.Context, q querier, person member, id string, wanted metadata) error {
	if !wanted.givesLimits() {
		return nil
	}
	item, role, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return err
	}
	if err := api.lockAsked(ctx, q, person, item, role, wanted); err != nil {
		return err
	}
	columns, _, err := limitColumns(item, role, wanted)
	if err != nil || len(columns) == 0 {
		return err
	}
	sets := make([]string, 0, len(columns))
	args := make([]any, 0, len(columns)+1)
	for _, column := range columns {
		sets = append(sets, column.name+" = ?")
		args = append(args, boolInt(column.value))
	}
	_, err = q.ExecContext(ctx, `UPDATE files SET `+strings.Join(sets, ", ")+` WHERE id = ?`, append(args, id)...)
	return err
}
