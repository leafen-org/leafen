package v3

import (
	"context"
	"sync"
)

// Who is outside the organization: the server's accounts are the
// organization's people, but for the guests — whom the server, or an
// administrator of the family's, says are from outside (directory.IsGuest) —, and someone at an address that has no account here is
// outside until they come as one. The organization's sharing settings
// (policy.go), the warning before a share and the mark on what is shared
// outside all go by it.

// isOutside says whether an account is a guest. Whoever asks with no sign-in
// is outside too (anonymous.go); no one at all, as a shared drive's item has
// for its owner, isn't.
func (api *API) isOutside(ctx context.Context, userID string) (bool, error) {
	switch userID {
	case "":
		return false, nil
	case AnonymousID:
		return true, nil
	}
	return api.directory.IsGuest(ctx, userID)
}

// shutFrom says whether a person reaches nothing of someone's, whatever was
// shared: one of them blocked the other, the trust rules keep one's files from
// the other while they are on, or one is outside the organization
// and its sharing settings stopped what goes out — as Google's, with which
// those outside lose what was shared with them before — or, of someone
// outside, what comes in. The settings are those that hold for whichever of
// them is in it, their groups' before their unit's.
func (api *API) shutFrom(ctx context.Context, q querier, person member, owner string) (bool, error) {
	if owner == "" || owner == person.UserID || person.domainAdmin {
		return false, nil
	}
	if person.anonymous() {
		published, err := person.publishedOnce(owner, func() (bool, error) { return api.publishedBy(ctx, owner) })
		return !published, err
	}
	if blocked, err := api.blockedBetween(ctx, q, person, owner); err != nil || blocked {
		return blocked, err
	}
	// The trust rules say, while they are on.
	if shut, on, err := api.distrusted(ctx, func() (trusted, error) { return api.side(ctx, owner, "") }, person.UserID); err != nil || on {
		return shut, err
	}
	out, err := api.isOutside(ctx, person.UserID)
	if err != nil {
		return false, err
	}
	theirs, err := api.isOutside(ctx, owner)
	if err != nil || out == theirs {
		return false, err
	}
	inside := owner
	if theirs {
		inside = person.UserID
	}
	values, err := api.directory.SettingFor(ctx, inside, externalSharing)
	if err != nil {
		return false, err
	}
	return letsNoneOut(values) && (out || !values.Flag("allowReceivingExternalFiles")), nil
}

// apart says whether two people aren't of one organization: what blocking
// someone and reporting what they share are for. Two guests are apart too.
func (api *API) apart(ctx context.Context, one, other string) (bool, error) {
	if one == other || one == "" || other == "" {
		return false, nil
	}
	out, err := api.isOutside(ctx, one)
	if err != nil || out {
		return out, err
	}
	return api.isOutside(ctx, other)
}

// sharedOutside says whether someone outside the organization can open an
// item, or owns it: what its mark says. Whoever has a link anyone may open is
// outside too, as the original marks it.
func (api *API) sharedOutside(ctx context.Context, q querier, item *file) (bool, error) {
	if out, err := api.isOutside(ctx, item.Owner.String); err != nil || out {
		return out, err
	}
	perms, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return false, err
	}
	for _, perm := range perms {
		if perm.kind == "anyone" {
			return true, nil
		}
		if perm.kind != "user" {
			continue
		}
		out := perm.userID == ""
		if !out {
			if out, err = api.isOutside(ctx, perm.userID); err != nil {
				return false, err
			}
		}
		if out {
			return true, nil
		}
	}
	return false, nil
}

// blocks are the people a person blocked or who blocked them, read once for
// a request.
type blocks struct {
	once   sync.Once
	people map[string]bool
	err    error
}

// blockedBetween says whether a person blocked someone, or they them:
// neither then reaches anything of the other's, nor shares with them.
func (api *API) blockedBetween(ctx context.Context, q querier, person member, other string) (bool, error) {
	if other == "" || person.domainAdmin {
		return false, nil
	}
	if person.blocks == nil {
		people, err := blockedWith(ctx, q, person.UserID)
		return people[other], err
	}
	person.blocks.once.Do(func() { person.blocks.people, person.blocks.err = blockedWith(ctx, q, person.UserID) })
	return person.blocks.people[other], person.blocks.err
}

func blockedWith(ctx context.Context, q querier, userID string) (map[string]bool, error) {
	ids, err := idsOf(ctx, q, `SELECT blocked_id FROM blocked_people WHERE user_id = ?1 UNION SELECT user_id FROM blocked_people WHERE blocked_id = ?1`, userID)
	people := map[string]bool{}
	for _, id := range ids {
		people[id] = true
	}
	return people, err
}
