package store

import (
	"time"
)

// stepNameRecordings keeps how a person says their name in their own voice,
// as Slack's profile "이름 기록": the recording's key in the messenger's file
// area, the kind of sound it is, how long it lasts and its loudness along
// it, for the player that shows it.
const stepNameRecordings = `
ALTER TABLE profiles ADD COLUMN name_recording_key TEXT NOT NULL DEFAULT '';
ALTER TABLE profiles ADD COLUMN name_recording_type TEXT NOT NULL DEFAULT '';
ALTER TABLE profiles ADD COLUMN name_recording_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE profiles ADD COLUMN name_recording_shape TEXT NOT NULL DEFAULT '';
CREATE INDEX profiles_name_recording ON profiles(name_recording_key) WHERE name_recording_key != '';
`

// NameRecording is a recording of a person saying their name: its key in
// the messenger's file area ("" for none), its kind (audio/mp4 …), how long
// it lasts in milliseconds and its loudness along it as JSON numbers.
type NameRecording struct {
	Key, Type string
	Duration  int64
	Shape     string
}

// SetNameRecording puts a recording on a person's profile in an
// organization (one with no key takes it off) and says the key it had, for
// the area to let go.
func (w *Writer) SetNameRecording(user int64, org string, recording NameRecording, at time.Time) (string, error) {
	if _, err := w.exec(`INSERT INTO profiles (user, org, updated_at) VALUES (?, ?, ?) ON CONFLICT (user, org) DO NOTHING`,
		user, org, seconds(at)); err != nil {
		return "", err
	}
	var old string
	if err := w.row(`SELECT name_recording_key FROM profiles WHERE user = ? AND org = ?`, user, org).Scan(&old); err != nil {
		return "", err
	}
	if recording.Key == "" {
		recording = NameRecording{}
	}
	_, err := w.exec(`UPDATE profiles SET name_recording_key = ?, name_recording_type = ?, name_recording_ms = ?, name_recording_shape = ?,
		updated_at = ? WHERE user = ? AND org = ?`, recording.Key, recording.Type, recording.Duration, recording.Shape, seconds(at), user, org)
	return old, err
}

// NameRecordingKind says the kind of sound a recording's key holds, and
// whether it is on someone's profile: its address serves only those.
func (store *Store) NameRecordingKind(key string) (string, bool) {
	var kind string
	err := store.db.QueryRow(`SELECT name_recording_type FROM profiles WHERE name_recording_key = ? LIMIT 1`, key).Scan(&kind)
	if key == "" || err != nil {
		return "", false
	}
	return kind, true
}
