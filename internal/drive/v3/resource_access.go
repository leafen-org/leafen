package v3

import (
	"context"
)

// addAccess writes on the resources of files what a client asked of who has
// them — permissions and permissionIds, as the share dialog lists them —
// where the person may see it, as the Drive API gives them: of a shared drive's
// item, permissionIds alone. within is where the files are in what fields
// names: "files" in a list, "" where the answer is a file.
func (api *API) addAccess(ctx context.Context, person member, fields, within string, items []*file, resources []*fileWire) error {
	asked, err := ParseFields(fields)
	if err != nil {
		// writeFields says so.
		return nil
	}
	if within != "" {
		inner, named := asked[within]
		if _, all := asked["*"]; !named && !all {
			return nil
		}
		asked = inner
	}
	wants := func(name string) bool {
		_, named := asked[name]
		_, all := asked["*"]
		return asked == nil || named || all
	}
	if !wants("permissions") && !wants("permissionIds") {
		return nil
	}
	known := api.rolesOf(api.store.DB(), person)
	for at, item := range items {
		resource := resources[at]
		if !resource.Capabilities.CanShare {
			continue
		}
		held, err := api.permissionsOf(ctx, api.store.DB(), item)
		if err != nil {
			return err
		}
		list, err := known.shown(ctx, held)
		if err != nil {
			return err
		}
		ids := []string{}
		for _, perm := range held {
			ids = append(ids, perm.id)
		}
		resource.PermissionIDs = ids
		if !item.Drive.Valid {
			resource.Permissions = list
		}
	}
	return nil
}
