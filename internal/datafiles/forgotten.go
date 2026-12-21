package datafiles

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
)

// When the server's settings key is lost for good — the data folder and every
// backup without it — an administrator starts the server anew without it, on
// the server's own command line: what only the lost key opens is let go of,
// and the server makes a new key. Each service whose file keeps secrets
// sealed with the key says, by name and never by value, which of them the key
// at hand doesn't open, and lets go of them itself, as only it knows what is
// left of a thing whose secret is gone: one that must be made anew keeps its
// place, holding Forgotten, which no key opens, so whatever needs it says it
// can't be opened and offers to make it anew, as it does for a secret sealed
// with another server's key; what is only on its way — a delivery, a login
// under way — goes.

// Forgotten is a secret let go of with the key that sealed it. No key opens
// it, and nothing counts it as a secret the server keeps its key for.
const Forgotten = "leafen-forgotten"

// Unopened lists a file's secrets that opens doesn't open, and with forget
// lets go of them, all in one write, so a command stopped halfway leaves
// either all or none of them and finds the rest when run again. opens takes a
// secret as the server's key sealed it, without what the file marks it with.
type Unopened func(ctx context.Context, db *sql.DB, opens func(sealed string) bool, forget bool) ([]Lost, error)

// Lost is a secret Unopened names: what it is for and whose, in the words the
// screens use, never its value. One nobody need do anything for — what the
// service makes again by itself, a login under way — is the zero Lost.
type Lost struct {
	// What says what of it is lost: "an app's signing secret".
	What string
	// Of names what it belongs to: the app, the bridge, the service.
	Of string
	// Again says what someone does to have it again, "" where nobody need.
	Again string
}

// LetGoUnopened lists, and with forget lets go of, the secrets a service's
// file in the data folder keeps that opens doesn't open; none for a service
// that has made no file yet or keeps none. The server isn't running: the
// file is opened for this alone.
func LetGoUnopened(ctx context.Context, dataDir string, file File, opens func(string) bool, forget bool) ([]Lost, error) {
	path := filepath.Join(dataDir, file.Name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) || file.Unopened == nil {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	db, err := openFile(path)
	if err != nil {
		return nil, err
	}
	lost, err := file.Unopened(ctx, db, opens, forget)
	return lost, errors.Join(err, db.Close())
}
