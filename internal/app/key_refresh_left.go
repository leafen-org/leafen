package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A key made again on its page with "7일 후에 철회" leaves the one it replaces
// working seven more days, for its agents to be given the new one — an MCP
// token's or agent connection's (refreshMCPToken), an API token
// connection's (renewInternalConnectionToken) —, its hash, its own making and
// end and until when it works kept beside the new key's. An organization's
// key policy judges that key by its own life, as every key
// (organization_key_policy_reach.go), wherever it is used — Leafen's MCP,
// Leafen's API with the key, the Notion-compatible API (lifeOf): from its
// making to its own end, or to when the refresh left it working where that
// is later. So a key the policy refuses stays refused — the refresh leaves it
// no days at all, its page saying none (refreshLeftUntil) —, and the days one
// it takes is left are held within the policy's days from its making, as a
// key made anew is held. Without a policy the seven days stand as they did.
// Before, it was judged by the new key's life: a year's key that the policy
// refused worked again for seven days once it was made again.

// refreshLeftKey is what a row keeps of the key a refresh left working: its
// hash, its making and its own end (0: none), and until when it works.
type refreshLeftKey struct {
	Hash      string
	MadeAt    int64
	ExpiresAt int64
	Until     int64
}

// lifeOf is the life the key policy judges of the key presented by its hash
// (presentedHash) on a row whose own key (currentHash), made at madeAt, ends
// at endsAt: that one's, or the one a refresh left working's — from its
// making to the later of its own end and when it stops, none where it had
// none. One left before its making and end were kept counts from its row's
// making (created), the earliest it can have been made, and has none.
func (left refreshLeftKey) lifeOf(presentedHash, currentHash string, created, madeAt, endsAt int64) (int64, int64) {
	if presentedHash == "" || presentedHash == currentHash || presentedHash != left.Hash {
		return madeAt, endsAt
	}
	return left.life(created)
}

// life is its life as the policy judges it, as lifeOf says.
func (left refreshLeftKey) life(created int64) (int64, int64) {
	ends := left.ExpiresAt
	if ends > 0 {
		ends = max(ends, left.Until)
	}
	return max(created, left.MadeAt), ends
}

// refreshLeftUntil is until when the key a refresh at now leaves working —
// made at MadeAt, to end at ExpiresAt — works, in a row reaching these
// workspaces: grace on, within the fewest days their organizations hold keys
// to from its making; 0, the key stopping at once, where that has passed or
// where none of them takes it by the life it is then left, as its use would
// be refused.
func refreshLeftUntil(app core.App, workspaceIDs []string, left refreshLeftKey, now, grace int64) (int64, error) {
	until, err := mcpTokenHeldExpiry(app, workspaceIDs, left.MadeAt, now+grace)
	if err != nil || until <= now {
		return 0, err
	}
	left.Until = until
	madeAt, endsAt := left.life(left.MadeAt)
	taking, _, err := organizationKeyTaking(app, workspaceIDs, madeAt, endsAt)
	if err != nil || len(taking) == 0 {
		return 0, err
	}
	return until, nil
}

// revokeLaterBy is, for a key's page, where the key policy holds what a
// refresh's "7일 후에 철회" would leave its key now — until when it would
// work, 0 for not at all (refreshLeftUntil) —, so the question names the day
// the key it replaces stops; nil where it would work the seven days.
func revokeLaterBy(app core.App, workspaceIDs []string, left refreshLeftKey, grace int64) (*int64, error) {
	now := time.Now().UnixMilli()
	until, err := refreshLeftUntil(app, workspaceIDs, left, now, grace)
	if err != nil || until == now+grace {
		return nil, err
	}
	return &until, nil
}

// refreshLeftKeyMatch is, for a key looked up by its hash (column
// token_hash), the condition that finds one a refresh left working too, and
// the hash presented; nothing for one looked up otherwise.
func refreshLeftKeyMatch(column, value string) (string, string) {
	if column != "token_hash" {
		return "", ""
	}
	return ` OR ` + partialIndexKey(`[[previous_token_hash]]`, ` = {:value}`) + ` AND [[previous_token_until]] > {:now}`, value
}
