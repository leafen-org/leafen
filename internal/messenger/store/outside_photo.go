package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepOutsidePhoto gives a profile a second photo, the one people of other
// organizations are shown in place of the first; let go of, its bytes are
// written down as every other's are (released.go).
var stepOutsidePhoto = `
ALTER TABLE profiles ADD COLUMN outside_photo_key TEXT NOT NULL DEFAULT '';
CREATE INDEX profiles_outside_photo ON profiles(outside_photo_key) WHERE outside_photo_key != '';` +
	releaseTriggersSQL(outsidePhotoPlace) + "\n"

var outsidePhotoPlace = [][2]string{{"profiles", "outside_photo_key"}}

// SetOutsidePhoto puts the photo people of other organizations are shown, by
// its key in the messenger's file area, on a person's profile ("" takes it
// off) and says the key it had, for the area to let go.
func (w *Writer) SetOutsidePhoto(user int64, org, key string, at time.Time) (string, error) {
	if _, err := w.exec(`INSERT INTO profiles (user, org, updated_at) VALUES (?, ?, ?) ON CONFLICT (user, org) DO NOTHING`,
		user, org, seconds(at)); err != nil {
		return "", err
	}
	var old string
	if err := w.row(`SELECT outside_photo_key FROM profiles WHERE user = ? AND org = ?`, user, org).Scan(&old); err != nil {
		return "", err
	}
	_, err := w.exec(`UPDATE profiles SET outside_photo_key = ?, updated_at = ? WHERE user = ? AND org = ?`, key, seconds(at), user, org)
	return old, err
}

// photoFrom is where a person's preferences keep which photo of their own
// server's is the one here, for an organization.
const photoFrom = "_photo_from:"

// PhotoFrom is the photo of another server's person kept here, by its name
// on that server, "" for none.
func (store *Store) PhotoFrom(ctx context.Context, user int64, org string) (string, error) {
	var name string
	err := store.db.QueryRowContext(ctx, `SELECT value FROM user_prefs WHERE user = ? AND key = ?`, user, photoFrom+org).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// SetPhotoFrom keeps that name.
func (w *Writer) SetPhotoFrom(user int64, org, name string) error {
	return w.SetPref(user, photoFrom+org, name)
}
