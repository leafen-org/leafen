package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// The steps an app's data took, each by a digest of its SQL (app_steps). A
// step that went out never changes: data that took it once doesn't take it
// again, so a version that says it otherwise would run on data its code
// doesn't know, and no one would hear of it until something was missing. A
// version whose step isn't the one the data took is refused as it is
// installed, saying which and what to do.
//
// A digest is kept of each step from when these were first kept on; one the
// data took before that isn't known here, and is let be. The digests are the
// app's as long as its data is — they stay as the app is removed, and go as
// its data is deleted —, and in platform.db, so they go with the server's data
// to another server or its standby.

const stepAppSteps = `
	-- The steps of storage.migrations each app's data took, by their number
	-- from 0, with a digest of each (app_steps.go).
	CREATE TABLE app_steps (
		app_id TEXT NOT NULL,
		number INTEGER NOT NULL,
		digest TEXT NOT NULL,
		PRIMARY KEY (app_id, number)
	);`

// errStepChanged refuses a version one of whose steps isn't the one its data took.
var errStepChanged = errors.New("a step the app's data took was changed")

// stepDigest is a step's digest: of its text, whatever ends its lines and stands around it.
func stepDigest(step string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(strings.ReplaceAll(step, "\r\n", "\n"))))
	return hex.EncodeToString(sum[:])
}

// stepsKnown are the digests kept of an app's steps, by their number.
func (service *Service) stepsKnown(ctx context.Context, appID string) (map[int]string, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT number, digest FROM app_steps WHERE app_id = ?`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[int]string{}
	for rows.Next() {
		number, digest := 0, ""
		if err := rows.Scan(&number, &digest); err != nil {
			return nil, err
		}
		known[number] = digest
	}
	return known, rows.Err()
}

// stepsSame refuses a version that changed a step the app's data took once:
// one it has taken, or, where the data came back from a backup of before it,
// one it takes again. Data that took none yet takes them as they are.
func (service *Service) stepsSame(ctx context.Context, manifest Manifest, taken int) error {
	if taken == 0 {
		return nil
	}
	known, err := service.stepsKnown(ctx, manifest.ID)
	if err != nil {
		return fmt.Errorf("the steps the app's data took couldn't be read: %w", err)
	}
	for number, step := range manifest.Storage.Migrations {
		if digest, kept := known[number]; kept && digest != stepDigest(step) {
			return fmt.Errorf("%w: storage.migrations[%d] (data/%d.sql, as leafen app build numbers them) isn't what it was when the data took it, and data that took a step never takes it again. "+
				"Put the step back as it was, and add what is new as a step after the last. While you are still writing the app, you can instead remove it, delete its data in Server admin › Apps and install it again",
				errStepChanged, number, number+1)
		}
	}
	return nil
}

// taken is how many steps the file has taken, once its turn comes.
func (data *appData) taken(ctx context.Context) (int, error) {
	if err := data.take(ctx); err != nil {
		return 0, err
	}
	defer data.give()
	return data.steps(ctx)
}

// takeSteps brings an app's file up to its version's steps, and keeps a digest
// of each it took. Digests that aren't written — the server stopped between
// the two — are as the install is finished (updates_begun.go), and leave those
// steps unknown where the start itself took them, as those of before are.
func (service *Service) takeSteps(ctx context.Context, data *appData, manifest Manifest) error {
	// The platform's own tables first, as the app's steps are held off them.
	if err := service.keepHidden(ctx, data, manifest); err != nil {
		return err
	}
	taken, err := data.taken(ctx)
	if err == nil {
		err = service.stepsSame(ctx, manifest, taken)
	}
	if err != nil {
		return err
	}
	from, err := data.migrate(ctx, manifest.Storage.Migrations, service.keepBefore(ctx, manifest))
	if err != nil {
		return err
	}
	return service.keepStepDigests(ctx, manifest, from)
}

// keepStepDigests keeps a digest of each step the app's data took after the first from.
func (service *Service) keepStepDigests(ctx context.Context, manifest Manifest, from int) error {
	if from >= len(manifest.Storage.Migrations) {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	tx, err := service.records().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for number := from; number < len(manifest.Storage.Migrations); number++ {
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_steps (app_id, number, digest) VALUES (?, ?, ?)
			ON CONFLICT (app_id, number) DO UPDATE SET digest = excluded.digest`, manifest.ID, number, stepDigest(manifest.Storage.Migrations[number])); err != nil {
			return err
		}
	}
	return tx.Commit()
}
