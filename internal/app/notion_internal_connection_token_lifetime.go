package app

import (
	"crypto/rand"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How long an API token connection's tokens live, as Notion's "새 토큰
// 만료일" (Notion's token rotation guide, read 2026-12-09): 7, 30, 90 or 180
// days, a year, or no expiration, the first choice. It is chosen as the
// connection is made ("토큰 만료") and changed on its page after, a change of
// the connection (updateInternalConnection); each new
// token gets it — one made again on the page, or by a token exchange —, held
// within the days its organization holds keys to (notionTokenHeldExpiry).
// The token in use keeps its end unless the change asks to apply it to the
// current token too: then that token, and one an exchange left working
// beside it, end that long from the change. One a refresh left working
// keeps its end.

// internalConnectionLifetimeChange is the "새 토큰 만료일" part of a
// connection's change: the lifetime its new tokens get, whether the token in
// use takes it too, and "자동 교체" (notion_internal_connection_auto_rotation.go).
type internalConnectionLifetimeChange struct {
	TokenLifetime  *string `json:"tokenLifetime"`
	ApplyToCurrent bool    `json:"applyToCurrent"`
	AutoRotate     *bool   `json:"autoRotate"`
}

// applyInternalConnectionLifetime keeps a lifetime a change names, checked
// first: the one each new token gets and, asked to, the current token's end
// from now — and the end of one an exchange left working beside it.
func applyInternalConnectionLifetime(txApp core.App, stored storedInternalConnection, change internalConnectionLifetimeChange, now int64) error {
	if change.TokenLifetime == nil && change.AutoRotate == nil && !change.ApplyToCurrent {
		return nil
	}
	autoRotate, err := internalConnectionAutoRotateChange(txApp, stored, &change, now)
	if err != nil {
		return err
	}
	if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_notion_internal_connections}} SET [[auto_rotate]] = {:on} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"on": autoRotate, "id": stored.ID}).Execute(); err != nil {
		return err
	}
	if change.TokenLifetime == nil {
		if change.ApplyToCurrent {
			return refuse(errInternalConnectionInvalid, "applyToCurrent goes with tokenLifetime: 7d, 30d, 90d, 180d, 1y or \"\" for none")
		}
		return nil
	}
	// Checks the lifetime, and what a token made now would get.
	expiresAt, err := internalConnectionExpiry(txApp, stored.WorkspaceID, now, *change.TokenLifetime)
	if err != nil {
		return err
	}
	query := `UPDATE {{leafen_notion_internal_connections}} SET [[token_lifetime]] = {:lifetime}, [[updated_at]] = {:now}`
	if change.ApplyToCurrent {
		query += `, [[expires_at]] = {:expires},
			[[previous_token_expires_at]] = CASE WHEN [[previous_token_exchanged]] = 1 THEN {:expires} ELSE [[previous_token_expires_at]] END,
			[[previous_token_until]] = CASE WHEN [[previous_token_exchanged]] = 1 THEN {:until} ELSE [[previous_token_until]] END`
	}
	_, err = txApp.DB().NewQuery(query + ` WHERE [[id]] = {:id}`).Bind(dbx.Params{
		"lifetime": *change.TokenLifetime, "now": now, "expires": expiresAt, "until": exchangedTokenUntil(expiresAt), "id": stored.ID,
	}).Execute()
	return err
}

// exchangedTokenUntil is the previous_token_until of a token an exchange
// left working, which ends with its own end or, with none, works until the
// new token is first used.
func exchangedTokenUntil(expiresAt int64) int64 {
	if expiresAt > 0 {
		return expiresAt
	}
	return internalConnectionNoEnd
}

// internalConnectionNoEnd stands for no end where a column keeps a time.
const internalConnectionNoEnd = int64(1) << 62

// newInternalConnectionClientID is a new connection's client ID, a UUID as
// Notion's.
func newInternalConnectionClientID() string {
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	random[6] = random[6]&0x0f | 0x40
	random[8] = random[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", random[0:4], random[4:6], random[6:8], random[8:10], random[10:16])
}

// internalConnectionRefreshLeftUntil holds the day a refresh leaves the old
// token working to its own end, as Notion's refresh does: one that ends
// sooner stops then.
func internalConnectionRefreshLeftUntil(until, ownEnd int64) int64 {
	if ownEnd > 0 && until > ownEnd {
		return max(ownEnd, 0)
	}
	return until
}

// internalConnectionRevokeLaterByOwnEnd is what the page's refresh question
// says "7일 후에 철회" leaves the token: no later than its own end.
func internalConnectionRevokeLaterByOwnEnd(by *int64, ownEnd int64) *int64 {
	now := time.Now().UnixMilli()
	until := now + internalConnectionRevokeLaterMillis
	if by != nil {
		until = *by
	}
	if held := internalConnectionRefreshLeftUntil(until, ownEnd); held != until {
		held = max(held, 0)
		if held <= now {
			held = 0
		}
		return &held
	}
	return by
}
