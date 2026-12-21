package store

import (
	"time"
)

// stepProfiles keeps what a profile shows beyond its names: the account's
// email and name as last read (an edited real name stays until the account's
// name changes again), how the name is said, the day the person started and
// the key of the photo they put on it.
const stepProfiles = `
ALTER TABLE profiles ADD COLUMN email TEXT NOT NULL DEFAULT '';
ALTER TABLE profiles ADD COLUMN account_name TEXT NOT NULL DEFAULT '';
ALTER TABLE profiles ADD COLUMN name_pronunciation TEXT NOT NULL DEFAULT '';
ALTER TABLE profiles ADD COLUMN start_date TEXT NOT NULL DEFAULT '';
ALTER TABLE profiles ADD COLUMN photo_key TEXT NOT NULL DEFAULT '';
CREATE INDEX profiles_photo ON profiles(photo_key) WHERE photo_key != '';
`

// ProfileEdit is what a person changes on their profile in an organization;
// a nil field stays as it is.
type ProfileEdit struct {
	RealName, DisplayName, Title, Phone, Pronouns, NamePronunciation, StartDate *string
	StatusText, StatusEmoji, StatusCanonical                                    *string
	StatusExpires                                                               *int64
}

// EditProfile changes a person's profile in an organization, making it when
// it is missing.
func (w *Writer) EditProfile(user int64, org string, edit ProfileEdit, at time.Time) error {
	if _, err := w.exec(`INSERT INTO profiles (user, org, updated_at) VALUES (?, ?, ?) ON CONFLICT (user, org) DO NOTHING`,
		user, org, seconds(at)); err != nil {
		return err
	}
	for column, value := range map[string]*string{
		"real_name": edit.RealName, "display_name": edit.DisplayName, "title": edit.Title, "phone": edit.Phone,
		"pronouns": edit.Pronouns, "name_pronunciation": edit.NamePronunciation, "start_date": edit.StartDate,
		"status_text": edit.StatusText, "status_emoji": edit.StatusEmoji, "status_canonical": edit.StatusCanonical,
	} {
		if value == nil {
			continue
		}
		if _, err := w.exec(`UPDATE profiles SET `+column+` = ?, updated_at = ? WHERE user = ? AND org = ?`,
			*value, seconds(at), user, org); err != nil {
			return err
		}
	}
	if edit.StatusExpires != nil {
		var expires any
		if *edit.StatusExpires > 0 {
			expires = *edit.StatusExpires
		}
		if _, err := w.exec(`UPDATE profiles SET status_expires_at = ?, updated_at = ? WHERE user = ? AND org = ?`,
			expires, seconds(at), user, org); err != nil {
			return err
		}
	}
	return nil
}

// SetPhoto puts a photo, by its key in the messenger's file area, on a
// person's profile ("" takes it off) and says the key it had, for the area
// to let go.
func (w *Writer) SetPhoto(user int64, org, key string, at time.Time) (string, error) {
	if _, err := w.exec(`INSERT INTO profiles (user, org, updated_at) VALUES (?, ?, ?) ON CONFLICT (user, org) DO NOTHING`,
		user, org, seconds(at)); err != nil {
		return "", err
	}
	var old string
	if err := w.row(`SELECT photo_key FROM profiles WHERE user = ? AND org = ?`, user, org).Scan(&old); err != nil {
		return "", err
	}
	_, err := w.exec(`UPDATE profiles SET photo_key = ?, photo_changed = ?, updated_at = ? WHERE user = ? AND org = ?`,
		key, seconds(at), seconds(at), user, org)
	return old, err
}

// PhotoTaken says whether a photo key is on someone's profile, a
// workspace's icon or an app's: the photo route serves only those.
func (store *Store) PhotoTaken(key string) bool {
	var found int
	return key != "" && store.db.QueryRow(`SELECT 1 FROM profiles WHERE photo_key = ?1 UNION ALL SELECT 1 FROM profiles WHERE outside_photo_key = ?1
		UNION ALL SELECT 1 FROM workspaces WHERE icon_key = ?1
		UNION ALL SELECT 1 FROM apps WHERE icon = ?1 LIMIT 1`, key).Scan(&found) == nil
}
