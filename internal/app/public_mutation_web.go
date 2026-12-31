package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's web link, as its share window's web sharing keeps it: its key is
// kept sealed (administrator_settings_crypto.go) and found by its digest.

type storedPublicMutationShareLink struct {
	ID             string `db:"id"`
	WorkspaceID    string `db:"workspace_id"`
	RootPageID     string `db:"root_page_id"`
	TokenCipher    string `db:"token_cipher"`
	Enabled        bool   `db:"enabled"`
	WebEnabled     bool   `db:"web_enabled"`
	ExpiresAt      string `db:"expires_at"`
	SourceRevision int    `db:"source_revision"`
	Role           string `db:"role"`
}

func loadPublicMutationShareLink(
	app core.App, id, workspaceID, pageID string,
) (storedPublicMutationShareLink, error) {
	row := storedPublicMutationShareLink{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[root_page_id]],[[token_cipher]],[[enabled]],[[web_enabled]],[[expires_at]],
			[[source_revision]],[[role]]
		FROM {{leafen_public_share_links}}
		WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[root_page_id]]={:pageId}
	`).Bind(dbx.Params{"id": id, "workspaceId": workspaceID, "pageId": pageID}).One(&row)
	return row, err
}

// refuseEndGoneBy refuses a change that would have the link end at a time gone
// by: it would answer that the link is on while the link opens the page to no
// one. The end a link has already may come back with another change of it, gone
// by or not; one turned on again takes an end still to come. Turning the link
// off is never refused for its end: whoever closes a page has it closed.
func (share storedPublicMutationShareLink) refuseEndGoneBy(enabled bool, expiresAt string, now time.Time) error {
	if !enabled || !publicVisibilityExpired(expiresAt, now) {
		return nil
	}
	if share.WebEnabled && sameMoment(share.ExpiresAt, expiresAt) {
		return nil
	}
	return publicMutationFieldRefused(publicMutationFieldExpiresAt, "expiresAt is a time still to come, or left out for a link with no end")
}

// sameMoment is whether two times are one, however each is written.
func sameMoment(one, other string) bool {
	if one == other {
		return true
	}
	first, err := time.Parse(time.RFC3339Nano, one)
	if err != nil {
		return false
	}
	second, err := time.Parse(time.RFC3339Nano, other)
	return err == nil && first.Equal(second)
}
