package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// A version that brings steps of the app's data is two writes, one in the
// app's own file and one in platform.db, which the server can be cut off
// between: the data stood at the new version's steps then and the app at the
// version before, which can do nothing with them, so the app was dead until an
// administrator found its package again and installed it (2026-12-29).
//
// So what is about to be installed is written to platform.db before the steps
// — the package, with what the administrator answered in its review —, and goes
// in the very write that has the version installed (keepPackage). What a start
// finds there was cut off, and the app's data says where: at the new version's
// steps, the install goes to its end, as it was answered, no one asked again;
// at those before, nothing was done, and the version before goes on.

const stepUpdatesBegun = `
	-- Each version whose steps an app's data is about to take, from before the
	-- first of them until the version is installed (updates_begun.go): its
	-- package, as apps and app_files keep one, what was answered in its review,
	-- and how many steps the data had taken.
	CREATE TABLE updates_begun (
		slug TEXT PRIMARY KEY,
		manifest TEXT NOT NULL,
		digest TEXT NOT NULL,
		signed_by TEXT NOT NULL,
		source TEXT NOT NULL,
		installed_by TEXT NOT NULL,
		answers TEXT NOT NULL,
		taken INTEGER NOT NULL
	);
	CREATE TABLE updates_begun_files (
		slug TEXT NOT NULL REFERENCES updates_begun (slug) ON DELETE CASCADE,
		path TEXT NOT NULL,
		content BLOB NOT NULL,
		PRIMARY KEY (slug, path)
	);`

// begunAnswers are an install's answers (installAnswers) as they are kept.
type begunAnswers struct {
	Guests      *begunGuests `json:"guests,omitempty"`
	Open        []string     `json:"open,omitempty"`
	Closed      []string     `json:"closed,omitempty"`
	Let         []string     `json:"let,omitempty"`
	Withheld    []string     `json:"withheld,omitempty"`
	Joined      []string     `json:"joined,omitempty"`
	Cut         []string     `json:"cut,omitempty"`
	Who         *audience    `json:"who,omitempty"`
	Credentials *bool        `json:"credentials,omitempty"`
	Over        string       `json:"over,omitempty"`
}

type begunGuests struct {
	Links   bool `json:"links"`
	Address bool `json:"address"`
}

func (said installAnswers) kept() string {
	answers := begunAnswers{Open: said.open, Closed: said.closed, Let: said.let, Withheld: said.withheld, Joined: said.joined, Cut: said.cut,
		Who: said.who, Credentials: said.credentials, Over: said.over}
	if said.guests != nil {
		answers.Guests = &begunGuests{Links: said.guests.Links, Address: said.guests.Address}
	}
	raw, _ := json.Marshal(answers)
	return string(raw)
}

func readAnswers(text string) (installAnswers, error) {
	kept := begunAnswers{}
	if err := json.Unmarshal([]byte(text), &kept); err != nil {
		return installAnswers{}, err
	}
	said := installAnswers{open: kept.Open, closed: kept.Closed, let: kept.Let, withheld: kept.Withheld, joined: kept.Joined, cut: kept.Cut,
		who: kept.Who, credentials: kept.Credentials, over: kept.Over}
	if kept.Guests != nil {
		said.guests = &guestsAllowed{Links: kept.Guests.Links, Address: kept.Guests.Address}
	}
	return said, nil
}

// beginUpdate keeps a package before the app's data takes its steps, where it
// has some to take, in place of one begun before.
func (service *Service) beginUpdate(ctx context.Context, pack Package, by string, from source, said installAnswers, data *appData) error {
	taken, err := data.taken(ctx)
	if err != nil || taken >= len(pack.Manifest.Storage.Migrations) {
		return err
	}
	tx, err := service.records().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	slug := pack.Manifest.Slug
	if err := dropBegun(ctx, tx, slug); err != nil {
		return err
	}
	manifest, _ := json.Marshal(pack.Manifest)
	if _, err := tx.ExecContext(ctx, `INSERT INTO updates_begun (slug, manifest, digest, signed_by, source, installed_by, answers, taken, signature) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		slug, string(manifest), pack.Digest, pack.SignedBy, from.kept(), by, said.kept(), taken, signatureKept(pack)); err != nil {
		return err
	}
	for name, content := range pack.Files {
		if _, err := tx.ExecContext(ctx, `INSERT INTO updates_begun_files (slug, path, content) VALUES (?, ?, ?)`, slug, name, content); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// updateFailed lets go of what beginUpdate kept of a version that isn't
// installed, its data as it was. Where the data has the steps all the same —
// platform.db couldn't be written after them — it stays, for the next start to
// finish.
func (service *Service) updateFailed(ctx context.Context, pack Package, data *appData) {
	ctx = context.WithoutCancel(ctx)
	if taken, err := data.taken(ctx); err != nil || taken >= len(pack.Manifest.Storage.Migrations) {
		return
	}
	if err := dropBegun(ctx, service.records(), pack.Manifest.Slug); err != nil {
		// The next start finds the data without the steps, and lets go of it.
		panicLog.Warn("leafen apps: a version that wasn't installed stays noted as begun until the next start", "service", Name, "app", pack.Manifest.ID, "error", err)
	}
}

// dropBegun lets go of a version begun, installed now or never to be.
func dropBegun(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, slug string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM updates_begun WHERE slug = ?`, slug)
	return err
}

// begunUpdate is a version a start found begun.
type begunUpdate struct {
	pack  Package
	by    string
	from  source
	said  installAnswers
	taken int
}

// finishUpdates has each version the server was cut off in the middle of stand
// or not, as the server starts and before anything of the apps runs. One that
// can't be finished now — its package doesn't read, the disk is full — stays as
// it is for the next start, and its app alone unusable meanwhile.
func (service *Service) finishUpdates(ctx context.Context) {
	begun, err := service.updatesBegun(ctx)
	if err != nil {
		panicLog.Error("leafen apps: a version a stop cut off couldn't be read, and is at the next start", "service", Name, "error", err)
	}
	for _, each := range begun {
		id, version := each.pack.Manifest.ID, each.pack.Manifest.Version
		installed, err := service.finishUpdate(ctx, each)
		switch {
		case err != nil:
			panicLog.Error("leafen apps: a version a stop cut off couldn't be finished, and is tried at the next start",
				"service", Name, "app", id, "version", version, "error", err)
		case installed:
			panicLog.Warn("leafen apps: a version a stop cut off is installed", "service", Name, "app", id, "version", version)
		default:
			panicLog.Warn("leafen apps: a version a stop cut off had done nothing yet, and the app goes on as it was", "service", Name, "app", id, "version", version)
		}
	}
}

func (service *Service) finishUpdate(ctx context.Context, begun begunUpdate) (installed bool, err error) {
	manifest := begun.pack.Manifest
	taken, err := stepsKept(ctx, service.appFile(manifest.Slug))
	if err != nil {
		return false, fmt.Errorf("how far its data has gone: %w", err)
	}
	if taken != len(manifest.Storage.Migrations) {
		return false, dropBegun(ctx, service.records(), manifest.Slug)
	}
	if digest(begun.pack.Files) != begun.pack.Digest {
		return false, errors.New("its package isn't whole")
	}
	// Whether the stop came before what is kept of the steps or after, they are these.
	if err := service.keepStepDigests(ctx, manifest, begun.taken); err != nil {
		return false, err
	}
	begun.said.cutOff = true
	return true, service.install(ctx, begun.pack, begun.by, begun.from, begun.said)
}

// updatesBegun are the versions begun and not installed: those that read, with
// why the others don't.
func (service *Service) updatesBegun(ctx context.Context) ([]begunUpdate, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT manifest, digest, signed_by, source, installed_by, answers, taken, signature FROM updates_begun ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	begun, unread := []begunUpdate{}, error(nil)
	for rows.Next() {
		each, manifest, from, answers := begunUpdate{}, "", "", ""
		if err := rows.Scan(&manifest, &each.pack.Digest, &each.pack.SignedBy, &from, &each.by, &answers, &each.taken, &each.pack.Signature); err != nil {
			return nil, err
		}
		said, err := readAnswers(answers)
		if err := errors.Join(err, json.Unmarshal([]byte(manifest), &each.pack.Manifest)); err != nil {
			unread = errors.Join(unread, err)
			continue
		}
		each.said, each.from = said, readSource(from)
		begun = append(begun, each)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for at := range begun {
		if begun[at].pack.Files, err = service.begunFiles(ctx, begun[at].pack.Manifest.Slug); err != nil {
			return nil, err
		}
	}
	return begun, unread
}

func (service *Service) begunFiles(ctx context.Context, slug string) (map[string][]byte, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT path, content FROM updates_begun_files WHERE slug = ?`, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := map[string][]byte{}
	for rows.Next() {
		name, content := "", []byte(nil)
		if err := rows.Scan(&name, &content); err != nil {
			return nil, err
		}
		files[name] = content
	}
	return files, rows.Err()
}
