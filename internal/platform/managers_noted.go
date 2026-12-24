package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// Who manages the apps where platform.db is damaged, or was lost and made anew,
// as a backup of it comes in (managers_stay.go). The backup knows nothing of an app passed on
// since it was made, and with the backup alone to go by the server's
// administrators saw that app's files again, nothing written down. The server's
// audit log is in another file, and has a line of every change of who manages
// an app: to how many people, never to whom.
//
// So an app the log says was passed on since the backup, or whose people were
// changed so that one of them went, is left with no one: no one sees its files,
// the administrators are told so, and take it back or pass it on. One taken back
// since is theirs. An app the log has no line of since the backup is as the
// backup has it, and so is every app where there is no log to read: data.db
// damaged as well, or its lines gone.

// countedPeople reads how many people a line of the audit log says manage an
// app, and how many came and went with it (notedManagers).
var countedPeople = regexp.MustCompile(`^people:(\d+) groups:\d+(?: \+(\d+) -(\d+))?$`)

// ownLine is how much later than the change itself its line may be.
const ownLine = 2 * time.Second

// managedAt is who manages an app as the backup has it, or as the lines since say.
type managedAt struct {
	handed bool
	people []string
	// at is when that was last set, zero for an app never passed on.
	at time.Time
}

// since are the lines after the one of what the backup has, all of them for an
// app it says nothing of.
func (kept managedAt) since(lines []datafiles.Noted) []datafiles.Noted {
	if kept.at.IsZero() {
		return lines
	}
	own := -1
	for at, line := range lines {
		counted := countedPeople.FindStringSubmatch(line.To)
		same := !kept.handed && line.To == "off" || kept.handed && counted != nil && counted[1] == strconv.Itoa(len(kept.people))
		if same && !line.At.Before(kept.at) && line.At.Before(kept.at.Add(ownLine)) {
			own = at
		}
	}
	if own < 0 {
		own = slices.IndexFunc(lines, func(line datafiles.Noted) bool { return line.At.After(kept.at) }) - 1
		if own < -1 {
			return nil
		}
	}
	return lines[own+1:]
}

// after is who manages it once the lines are done over what the backup has:
// someone passed on to since isn't known by name, nor which of them went.
func (kept managedAt) after(lines []datafiles.Noted) managedAt {
	for _, line := range lines {
		counted := countedPeople.FindStringSubmatch(line.To)
		switch {
		case line.To == "off":
			kept.handed, kept.people = false, nil
		case !kept.handed || line.From == "" || counted == nil || counted[1] == "0" || counted[3] != "" && counted[3] != "0":
			kept.handed, kept.people = true, nil
		}
		kept.at = line.At
	}
	return kept
}

// notedManagers has the copy of platform.db in db, just a backup's, say who
// manages each app as far as the audit log knows better, and where it comes
// back alone leaves nothing to be done to the apps' files: whether what the
// backup was to delete is deleted long since, no one knows.
func notedManagers(ctx context.Context, db *sql.DB, noted []datafiles.Noted, staying datafiles.Staying) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if staying.Alone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM platform_settings WHERE key = ?`, settingFilesLeft); err != nil {
			return err
		}
	}
	lines, names := map[string]string{}, map[string]map[string]string{}
	if err := noteManagers(ctx, tx, noted, lines, names, `? = ''`); err != nil {
		return err
	}
	if err := sayRestored(ctx, tx, lines, names); err != nil {
		return err
	}
	return tx.Commit()
}

// noteManagers does that for each app the log has lines of but those known, a
// condition on its id, putting what the restore's line says of it in lines and
// its names in names.
func noteManagers(ctx context.Context, tx *sql.Tx, noted []datafiles.Noted, lines map[string]string, names map[string]map[string]string, known string) error {
	apps := map[string][]datafiles.Noted{}
	for _, line := range noted {
		apps[line.App] = append(apps[line.App], line)
	}
	for id, all := range apps {
		skip := false
		if err := tx.QueryRowContext(ctx, `SELECT `+known, id).Scan(&skip); err != nil || skip {
			if err != nil {
				return err
			}
			continue
		}
		kept, err := managedOf(ctx, tx, id)
		if err != nil {
			return err
		}
		since := kept.since(all)
		if len(since) == 0 {
			continue
		}
		is := kept.after(since)
		if is.handed && len(is.people) > 0 {
			continue // all the backup knows of manage it yet
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM app_managers WHERE app_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_management (app_id, handed, set_by, set_at) VALUES (?, ?, '', ?)
			ON CONFLICT (app_id) DO UPDATE SET handed = excluded.handed, set_by = '', set_at = excluded.set_at`, id, is.handed, stamp(is.at)); err != nil {
			return err
		}
		if lines[id] = managersStayed; is.handed {
			lines[id] = managersUnknown
		}
		if names[id] == nil {
			names[id] = all[len(all)-1].Names
		}
	}
	return nil
}

// managedOf is who manages an app as a copy of platform.db has it.
func managedOf(ctx context.Context, tx *sql.Tx, id string) (managedAt, error) {
	kept, at, people := managedAt{}, "", ""
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(handed), 0), coalesce(max(set_at), ''), (SELECT json_group_array(user_id) FROM app_managers WHERE app_id = ?1)
		FROM app_management WHERE app_id = ?1`, id).Scan(&kept.handed, &at, &people); err != nil {
		return kept, err
	}
	if at != "" {
		// dropped read: a moment that doesn't read is before every line
		kept.at, _ = time.Parse(time.RFC3339, at)
	}
	return kept, json.Unmarshal([]byte(people), &kept.people)
}
