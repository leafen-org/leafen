package v3

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// Who a change takes an item, or a shared drive, from hears of it as removed,
// as the original's open screens empty within seconds of it: the change log
// keeps with a permission taken off an item whom it reached, and a shared
// drive deleted keeps its members till it goes for good. Only that something
// changed is told (screens_tell.go); the item's name never is.

// takenFrom is whom a permission reached, as the change log keeps it: a
// person, a group or a domain and its key; "" for one that reached no one in
// particular (anyone with the link, an address not yet anyone's).
func takenFrom(perm permission) string {
	switch {
	case perm.kind == "user" && perm.userID != "":
		return "user:" + perm.userID
	case perm.kind == "group" && perm.groupID != "":
		return "group:" + perm.groupID
	case perm.kind == "domain" && perm.domain != "":
		return "domain:" + perm.domain
	}
	return ""
}

// wasGiven says whether a permission taken off an item, as takenFrom keeps
// it, reached the person: theirs, or a group's or a domain's of theirs.
func (api *API) wasGiven(ctx context.Context, person member, taken string) bool {
	kind, key, ok := strings.Cut(taken, ":")
	if !ok || key == "" {
		return false
	}
	var listed string
	var err error
	switch kind {
	case "user":
		return key == person.UserID
	case "group":
		listed, err = api.groupsOf(ctx, api.store.DB(), person)
	case "domain":
		listed, err = api.domainsOf(ctx, person)
	default:
		return false
	}
	var keys []string
	if err != nil || json.Unmarshal([]byte(listed), &keys) != nil {
		return false
	}
	return slices.Contains(keys, key)
}

// wasMember says whether the person was a member of a shared drive since
// deleted, whose members it keeps till it goes for good.
func (api *API) wasMember(ctx context.Context, q querier, person member, driveID string) (bool, error) {
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return false, err
	}
	domains, err := api.domainsOf(ctx, person)
	if err != nil {
		return false, err
	}
	var was bool
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM drives d JOIN permissions p ON p.drive_id = d.id
		WHERE d.id = ? AND d.deleted_time IS NOT NULL AND (`+theirs+` OR `+toDomains+`))`, driveID, person.UserID, groups, domains).Scan(&was)
	return was, err
}
