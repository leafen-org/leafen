package app

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What Leafen's list takes back is looked for among all that was brought in
// here, reviewed or not, by its bytes' digest: found, its part says when and
// why, and the server's administrators and whoever brought it in are told once.
// Nothing is turned off or taken away by it: they are shown what it left on, and
// turn that off (POST /bring-ins/{id}/held/close). An app and a page plugin stop
// as they always did, by the app catalog's own list.

const (
	sharedRevokedActivityPrefix = "bring-in-revoked:"
	// revokedNoticePagePrefix goes before a bringing in's ID where a notice names its page.
	revokedNoticePagePrefix = "bring-in:"
	// revokedNoticeParam names it to an administrator who didn't bring it in: the
	// window of what was revoked is theirs. Whoever did has the import's own.
	revokedNoticeParam = "revoked"
)

// broughtPart is a part that is in, as revoking finds it.
type broughtPart struct {
	BringIn   string `db:"bring_in"`
	N         int    `db:"n"`
	Kind      string `db:"kind"`
	Version   int    `db:"version"`
	SHA256    string `db:"sha256"`
	Owner     string `db:"owner"`
	RevokedAt int64  `db:"revoked_at"`
	ToldAt    int64  `db:"revoked_told_at"`
}

// applySharedListRevocations marks what the list held takes back of what is
// here, and unmarks what it no longer does, then tells of those not told of.
func applySharedListRevocations(app core.App, now time.Time) error {
	held, err := readHeldSharedList(app, now)
	// Without a list nothing is known of what was marked by one.
	if err != nil || held.of.MadeAt == 0 {
		return err
	}
	parts := []broughtPart{}
	if err := app.DB().NewQuery(`SELECT part.[[bring_in]], part.[[n]], part.[[kind]], part.[[version]], part.[[sha256]], brought.[[owner]],
			part.[[revoked_at]], part.[[revoked_told_at]]
		FROM {{leafen_bring_in_parts}} part JOIN {{leafen_bring_ins}} brought ON brought.[[id]] = part.[[bring_in]]
		WHERE part.[[sha256]] != '' AND part.[[state]] = 'in' ORDER BY part.[[bring_in]], part.[[n]]`).All(&parts); err != nil {
		return err
	}
	for _, part := range parts {
		revoked, taken := held.revoked[part.SHA256]
		if taken == (part.RevokedAt > 0) && (!taken || part.ToldAt > 0) {
			continue
		}
		given := dbx.Params{"revoked_at": 0, "revoked_why": "", "revoked_told_at": 0}
		if taken {
			why, err := json.Marshal(revoked.why())
			if err != nil {
				return err
			}
			given = dbx.Params{"revoked_at": now.UnixMilli(), "revoked_why": string(why), "revoked_told_at": now.UnixMilli()}
			if part.RevokedAt > 0 {
				given["revoked_at"] = part.RevokedAt
			}
			// Told before it is kept as told: stopped between the two it is told again, under the same key, which is one notice.
			if err := tellSharedPartRevoked(app, part, revoked, held.nameOf(revoked)); err != nil {
				return err
			}
		}
		if _, err := app.DB().Update("leafen_bring_in_parts", given, dbx.HashExp{"bring_in": part.BringIn, "n": part.N}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// nameOf is what the list calls what was taken back: its entry's title, where it
// still has one, else its ID. Never the file's own words, nor the page's, which
// an administrator may not read.
func (held *heldSharedList) nameOf(revoked sharedListRevoked) map[string]string {
	if entry := held.entries[revoked.Entry]; entry != nil {
		return entry.Title
	}
	return map[string]string{"en": cmp.Or(revoked.Entry, "–")}
}

// tellSharedPartRevoked tells the server's administrators and whoever brought
// it in, each in their language, once for the part.
func tellSharedPartRevoked(app core.App, part broughtPart, revoked sharedListRevoked, name map[string]string) error {
	people, err := serverAdministrators(app)
	if err != nil {
		return err
	}
	if part.Owner != "" && !slices.Contains(people, part.Owner) {
		people = append(people, part.Owner)
	}
	now := time.Now().UnixMilli()
	key := sharedRevokedActivityPrefix + part.BringIn + ":" + revoked.digest()
	projections := []productNotificationProjection{}
	for _, person := range people {
		inbox, err := personNoticeInbox(app, person, "")
		if err != nil {
			return err
		}
		if inbox == "" {
			continue
		}
		language := personLanguageCode(app, person, nil)
		target := withAddressValue(appNoticeAdministratorTarget, revokedNoticeParam, part.BringIn)
		if person == part.Owner {
			target = withAddressValue("/settings?section=import", bringInNoticeParam, part.BringIn)
		}
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("bring-in-revoked", key, person), EventID: appNoticeID("bring-in-revoked-event", key),
			WorkspaceID: inbox, UserID: person, ActivityKey: key, Kind: "system", PageID: revokedNoticePagePrefix + part.BringIn,
			Title: appOneLine(inLanguage(name, language), 120), Preview: appOneLine(inLanguage(revoked.why(), language), 300),
			Target: target, OccurredAt: now, Personal: true,
		})
	}
	if len(projections) == 0 {
		return nil
	}
	_, err = upsertProductNotifications(context.Background(), app, projections, now)
	return err
}

// revokedNoticeVisible keeps such a notice shown while what it is about is
// still here and still taken back.
func revokedNoticeVisible(app core.App, userID, pageID string) (handled, visible bool, err error) {
	bringIn, about := strings.CutPrefix(pageID, revokedNoticePagePrefix)
	if !about {
		return false, false, nil
	}
	var count int
	err = app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_bring_in_parts}} part JOIN {{leafen_bring_ins}} brought ON brought.[[id]] = part.[[bring_in]]
		WHERE part.[[bring_in]] = {:id} AND part.[[state]] = 'in' AND part.[[revoked_at]] > 0
			AND (brought.[[owner]] = {:user} OR EXISTS (SELECT 1 FROM {{leafen_administrators}} WHERE [[user_id]] = {:user}))`).
		Bind(dbx.Params{"id": bringIn, "user": userID}).Row(&count)
	return true, count > 0, err
}

// revokedPart is one of what was taken back and is here, for the server's administrators.
type revokedPart struct {
	BringIn string
	Part    int
	Kind    string
	// Entry, Version and Maker, and Name and Why in every language they have, are the list's.
	Entry, Version, Maker string
	Name, Why             map[string]string
	At                    int64
	// By is who brought it in, "" once their account is gone, and In when it was.
	By string
	In int64
}

// revokedPartsHere are those marked, the latest first.
func revokedPartsHere(app core.App, now time.Time) ([]revokedPart, error) {
	held, err := readHeldSharedList(app, now)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		BringIn   string `db:"bring_in"`
		N         int    `db:"n"`
		Kind      string `db:"kind"`
		SHA256    string `db:"sha256"`
		RevokedAt int64  `db:"revoked_at"`
		Why       string `db:"revoked_why"`
		By        string `db:"by"`
		In        int64  `db:"brought_at"`
	}{}
	if err := app.DB().NewQuery(`SELECT part.[[bring_in]], part.[[n]], part.[[kind]], part.[[sha256]], part.[[revoked_at]], part.[[revoked_why]],
			COALESCE(` + accountNameSQL("person") + `, '') AS [[by]], brought.[[created]] AS [[brought_at]]
		FROM {{leafen_bring_in_parts}} part JOIN {{leafen_bring_ins}} brought ON brought.[[id]] = part.[[bring_in]]
			LEFT JOIN {{users}} person ON person.[[id]] = brought.[[owner]] AND brought.[[owner]] != ''
		WHERE part.[[revoked_at]] > 0 AND part.[[state]] = 'in' ORDER BY part.[[revoked_at]] DESC, part.[[bring_in]], part.[[n]]`).All(&rows); err != nil {
		return nil, err
	}
	found := make([]revokedPart, 0, len(rows))
	for _, row := range rows {
		revoked := held.revoked[row.SHA256]
		each := revokedPart{BringIn: row.BringIn, Part: row.N, Kind: row.Kind, Entry: revoked.Entry, Version: revoked.Version, At: row.RevokedAt,
			Name: held.nameOf(revoked), Why: revoked.why(), By: row.By, In: row.In}
		if entry := held.entries[revoked.Entry]; entry != nil {
			each.Maker = entry.Maker
		}
		// The reason it was marked with, as it was told.
		if row.Why != "" {
			if err := json.Unmarshal([]byte(row.Why), &each.Why); err != nil {
				return nil, err
			}
		}
		found = append(found, each)
	}
	return found, nil
}
