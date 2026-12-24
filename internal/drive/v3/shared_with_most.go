package v3

import (
	"context"
	"fmt"
	"net/http"

	"leafen.org/leafen/internal/account"
)

// sharedWithMost is how many people and groups a file or folder is shared
// with itself, a group one of them however many are in it. A list longer than
// that is no one's to look over, and a mistake in it reaches everyone at once;
// a group, kept in one place, reaches as many as it holds. Those who have the
// item by a folder above it or as a shared drive's members don't count, nor
// does its owner, nor one whose access ended. An item shared with more from
// before keeps them all, to change or take off: only a new one is refused.
const sharedWithMost = 600

// roomToShare is how many more people and groups an item may be shared with.
func roomToShare(ctx context.Context, q querier, itemID string) (int, error) {
	var held int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM permissions WHERE file_id = ? AND type IN ('user', 'group')
		AND (expiration_time IS NULL OR expiration_time > ?)`, itemID, Now()).Scan(&held)
	return max(sharedWithMost-held, 0), err
}

// sharedWithTooMany refuses sharing an item with more than it has room for,
// saying how many it has and what reaches more.
func sharedWithTooMany(room int) *apiError {
	left := "this one has no room for more"
	if room > 0 {
		left = fmt.Sprintf("this one has room for %d more, and no one was added", room)
	}
	return &apiError{status: http.StatusForbidden, reason: "sharingLimitExceeded", message: fmt.Sprintf(
		"A file or folder is shared with at most %d people and groups directly; %s. Share it with a group to reach more people.", sharedWithMost, left)}
}

// oneMoreShared refuses sharing an item with one more person or group where
// it has no room. It reads in the write that shares, so two who share at once
// don't pass it together.
func oneMoreShared(ctx context.Context, q querier, itemID string) error {
	room, err := roomToShare(ctx, q, itemID)
	if err == nil && room == 0 {
		return sharedWithTooMany(0)
	}
	return err
}

// linkHasRoom refuses a link's giving (LinkShare) whole where it would share
// the item with more than it has room for, before anyone is given it: some of
// a conversation with it and some without is no answer to who may open it.
func (api *API) linkHasRoom(ctx context.Context, q querier, itemID string, people []account.Account) error {
	room, err := roomToShare(ctx, q, itemID)
	if err != nil || len(people) <= room {
		return err
	}
	ids := make([]string, len(people))
	for at, one := range people {
		ids[at] = one.UserID
	}
	var held int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM permissions WHERE file_id = ? AND type = 'user' AND user_id IN (SELECT value FROM json_each(?))
		AND (expiration_time IS NULL OR expiration_time > ?)`, itemID, listed(ids), Now()).Scan(&held); err != nil {
		return err
	}
	if len(people)-held > room {
		return linkRefusal(sharedWithTooMany(room))
	}
	return nil
}
