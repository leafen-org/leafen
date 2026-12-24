package v3

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"leafen.org/leafen/internal/account"
)

// Whoever takes a permission off is told what it leaves (leafenStillHas=true).

// leftOfDrive is what someone taken out of a shared drive has of it yet: the
// permission of a group they are in that is a member too, or, with none, that
// items of it open to them — one shared with a group of theirs, or by a link
// their organization or anyone has. Taking a member out ends their own shares
// alone (member_taken.go), so whoever takes them out is told of these.
type leftOfDrive struct {
	group *permission
	items bool
}

func (left leftOfDrive) none() bool { return left.group == nil && !left.items }

// leftAfter reads it once the member's permission was taken off, for a
// person; a group taken out is its people's, each with their own.
func (api *API) leftAfter(ctx context.Context, q querier, drive *file, taken permission) (leftOfDrive, error) {
	if taken.kind != "user" || taken.userID == "" {
		return leftOfDrive{}, nil
	}
	person, err := api.memberOf(ctx, taken.userID)
	switch {
	case errors.Is(err, sql.ErrNoRows) && person.organizationID == "":
		// They haven't opened the drive yet; their groups let them in as they do.
		person = member{Identity: account.Identity{UserID: taken.userID}}
	case errors.Is(err, sql.ErrNoRows):
		return leftOfDrive{}, nil
	case err != nil:
		return leftOfDrive{}, err
	}
	role, shut, err := api.inDrive(ctx, q, person, drive.ID)
	if err != nil || shut {
		return leftOfDrive{}, err
	}
	if role != "" {
		return api.leftByGroup(ctx, q, person, drive, role)
	}
	return api.leftItems(ctx, q, person, drive)
}

func (api *API) leftByGroup(ctx context.Context, q querier, person member, drive *file, role string) (leftOfDrive, error) {
	if api.checks.InCompanyGroups == nil {
		return leftOfDrive{}, nil
	}
	groups, err := api.checks.InCompanyGroups(ctx, person.UserID)
	if err != nil {
		return leftOfDrive{}, err
	}
	perms, err := api.permissionsOf(ctx, q, drive)
	if err != nil {
		return leftOfDrive{}, err
	}
	at := slices.IndexFunc(perms, func(perm permission) bool {
		return perm.groupID != "" && perm.role == role && slices.Contains(groups, perm.groupID)
	})
	if at < 0 {
		return leftOfDrive{}, nil
	}
	return leftOfDrive{group: &perms[at]}, nil
}

// leftItems is whether any item of the drive opens to them: each shared with
// a group of theirs, their organization or anyone is asked as they would open
// it, up to the first that does.
func (api *API) leftItems(ctx context.Context, q querier, person member, drive *file) (leftOfDrive, error) {
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return leftOfDrive{}, err
	}
	domains, err := api.domainsOf(ctx, person)
	if err != nil {
		return leftOfDrive{}, err
	}
	ids, err := idsOf(ctx, q, `SELECT DISTINCT p.file_id FROM permissions p JOIN files f ON f.id = p.file_id
		WHERE f.drive_id = ? AND f.trashed = 0 AND (p.type = 'anyone' OR `+theirs+` OR `+toDomains+`) ORDER BY p.file_id`,
		drive.ID, person.UserID, groups, domains)
	if err != nil {
		return leftOfDrive{}, err
	}
	for _, id := range ids {
		if _, _, err := api.find(ctx, q, person, id, "reader"); err == nil {
			return leftOfDrive{items: true}, nil
		} else if refused := new(apiError); !errors.Is(err, errNotFound) && !errors.Is(err, errInsufficient) && !errors.As(err, &refused) {
			return leftOfDrive{}, err
		}
	}
	return leftOfDrive{}, nil
}

// leftWire is what is left to whoever a permission was for, as its answer says it.
func (api *API) leftWire(ctx context.Context, q querier, person member, id, permissionID string, taken takenOff) (permissionLeftWire, error) {
	has, err := api.stillHas(ctx, q, person, id, permissionID)
	var left leftOfDrive
	if err == nil && taken.item != nil && taken.item.isDriveTop() {
		if left, err = api.leftAfter(ctx, q, taken.item, taken.perm); left.group != nil {
			has = []permission{*left.group}
		}
	}
	if err != nil {
		return permissionLeftWire{}, err
	}
	shown, err := api.rolesOf(q, person).shown(ctx, has)
	if err != nil || len(shown) == 0 {
		return permissionLeftWire{StillOpens: left.items}, err
	}
	return permissionLeftWire{StillHas: &shown[0], StillOpens: left.items}, nil
}

// stillHas is what whoever a permission was for has of the item yet, once the
// item's own was taken off (revokeOn): what a folder above it or its shared
// drive gives, or nothing. Taking off the item's own leaves that, so whoever
// asked for it is told, not left to think their access ended.
func (api *API) stillHas(ctx context.Context, q querier, person member, id, permissionID string) ([]permission, error) {
	item, err := loadFile(ctx, q, person, id)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	perms, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(perms, func(perm permission) bool { return perm.id == permissionID })
	if at < 0 {
		return nil, nil
	}
	return perms[at : at+1], nil
}
