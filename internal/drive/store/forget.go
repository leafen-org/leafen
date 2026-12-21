package store

import (
	"context"
	"database/sql"
	"strings"

	"leafen.org/leafen/internal/datafiles"
)

// Letting go of the secrets the server's key no longer opens, when the key is
// lost for good and the server starts anew without it (datafiles.Unopened).
// A published file keeps its address, found by the token's hash: its window
// can't show it, and offers a new one, as for one sealed with another
// server's key — what it holds instead is forgotten, and its file's own, as
// no two may hold the same. A notification channel goes: its client makes
// another.

// Unopened names drive.db's secrets that opens doesn't open, and with forget
// lets go of them in one write.
func Unopened(ctx context.Context, db *sql.DB, opens func(string) bool, forget bool) ([]datafiles.Lost, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	lost := []datafiles.Lost{}
	published, err := pairs(ctx, tx, `SELECT p.file_id || char(31) || ifnull(f.name, ''), p.token FROM published_files AS p LEFT JOIN files AS f ON f.id = p.file_id`)
	if err != nil {
		return nil, err
	}
	for _, one := range published {
		if !unopenedHere(one[1], opens) {
			continue
		}
		file, name, _ := strings.Cut(one[0], "\x1f")
		lost = append(lost, datafiles.Lost{What: "a published file's address, which its Publish window shows",
			Of: name, Again: "the address people have still opens it; Publish offers a new one to show"})
		if forget {
			if _, err := tx.ExecContext(ctx, `UPDATE published_files SET token = ? WHERE file_id = ?`, sealedMark+datafiles.Forgotten+":"+file, file); err != nil {
				return nil, err
			}
		}
	}
	channels, err := pairs(ctx, tx, `SELECT json_array(user_id, id), token FROM channels WHERE token <> ''`)
	if err != nil {
		return nil, err
	}
	for _, one := range channels {
		if !unopenedHere(one[1], opens) {
			continue
		}
		// Its client makes another: nobody need be told.
		lost = append(lost, datafiles.Lost{})
		if forget {
			if _, err := tx.ExecContext(ctx, `DELETE FROM channels WHERE user_id = json_extract(?1, '$[0]') AND id = json_extract(?1, '$[1]')`, one[0]); err != nil {
				return nil, err
			}
		}
	}
	if !forget {
		return lost, nil
	}
	return lost, tx.Commit()
}

// unopenedHere says of a secret as the file keeps it that it is sealed and
// opens doesn't open it: one kept as it was given, before secrets were
// sealed, needs no key, and one let go of is none.
func unopenedHere(kept string, opens func(string) bool) bool {
	sealed, is := strings.CutPrefix(kept, sealedMark)
	return is && !strings.HasPrefix(sealed, datafiles.Forgotten) && !opens(sealed)
}
