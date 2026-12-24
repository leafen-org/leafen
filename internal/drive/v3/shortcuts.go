package v3

import (
	"context"
	"database/sql"
	"errors"
)

// A shortcut points to an item by its ID, whatever becomes of the item: in
// the trash, deleted for good or out of the person's reach, the shortcut stays,
// and says why it doesn't open. The Drive API answers no such thing, so
// shortcutDetails has a field of Leafen's, targetState, where the item isn't
// simply there.
const (
	targetTrashed = "TRASHED"
	targetDeleted = "DELETED"
	targetClosed  = "NO_ACCESS"
)

// resourceOf is the item's resource for a person in their role, a shortcut's
// with its target's small picture, and what became of the target where it
// isn't simply there. The folder it is in is named to whoever sees that
// folder, as Google's API names it: not to one the item alone was shared
// with. held is the person's roles where a list has read them, else nil.
func (api *API) resourceOf(ctx context.Context, person member, item *file, role string, held *roles) (*fileWire, error) {
	resource := item.resource(person, role)
	if held == nil {
		held = api.rolesOf(api.store.DB(), person)
	}
	// Who edits a file asks for approvals on it as far as the organization lets them.
	if resource.Capabilities.CanStartApproval {
		allowed, err := held.mayAskApproval(ctx, item)
		if err != nil {
			return nil, err
		}
		resource.Capabilities.CanStartApproval = allowed
	}
	if item.Parent.Valid {
		above := heldOn{role: "owner"}
		if item.ParentOwner.String != person.UserID {
			var err error
			if above, err = held.on(ctx, item.Parent.String); err != nil {
				return nil, err
			}
		}
		if above.role == "" {
			resource.Parents = nil
		}
		// Who edits the folder moves what is in it, and takes it out (move).
		if role == "writer" && !item.Drive.Valid && !item.Trashed && atLeast(above.role, "writer") {
			resource.Capabilities.CanMoveItemWithinDrive, resource.Capabilities.CanRemoveMyDriveParent = true, true
		}
	}
	manages, err := held.manages(ctx, item, role)
	if err != nil {
		return nil, err
	}
	resource.Capabilities.CanTrash = manages
	resource.Capabilities.CanMoveItemWithinDrive = manages || resource.Capabilities.CanMoveItemWithinDrive
	if resource.Capabilities.CanUntrash, err = held.mayRestore(ctx, item, role); err != nil {
		return nil, err
	}
	if err := api.asAppFile(ctx, person, item, resource); err != nil {
		return nil, err
	}
	if !item.isShortcut() {
		return resource, nil
	}
	target, targetRole, state, err := api.pointedTo(ctx, person, item)
	if err != nil {
		return nil, err
	}
	if state != targetClosed && target != nil {
		shown := target.thumbnailShown(person, targetRole)
		resource.HasThumbnail, resource.ThumbnailLink, resource.ThumbnailVersion = shown.has, shown.link, shown.version
	}
	if state != "" {
		if resource.ShortcutDetails == nil {
			resource.ShortcutDetails = &shortcutDetailsWire{}
		}
		resource.ShortcutDetails.TargetState = state
	}
	return resource, nil
}

// pointedTo is the item a shortcut points to, nil once there is none, the
// person's role on it and what became of it: "" while they open it as ever.
func (api *API) pointedTo(ctx context.Context, person member, shortcut *file) (*file, string, string, error) {
	if !shortcut.ShortcutTarget.Valid {
		return nil, "", targetDeleted, nil
	}
	db := api.store.DB()
	target, err := loadFile(ctx, db, person, shortcut.ShortcutTarget.String)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", targetDeleted, nil
	}
	if err != nil {
		return nil, "", "", err
	}
	role, err := api.role(ctx, db, person, target)
	switch {
	case err != nil:
		return nil, "", "", err
	case role == "":
		return target, "", targetClosed, nil
	case target.Trashed:
		return target, role, targetTrashed, nil
	}
	return target, role, "", nil
}
