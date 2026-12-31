package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The legal holds in force over all a server holds: the organizations' over
// their pages, and each service's own over its messages or files, whether the
// service is on or off. What takes a whole server's data away asks here, as a
// page's or a workspace's deletion asks of its own
// (legal_hold_deletion_guard.go): resetting the server and moving another in
// its place wait until every hold is released. A restore isn't kept back — it
// is how a damaged server comes back, and the data it replaces goes aside —
// but data put aside with a hold in force in it stays until someone deletes it
// once every hold is released (restore_kept_aside.go).
//
// They are read over the files of a data folder as they lie, so a folder put
// aside answers as the server's own does.

// serverLegalHoldsListed is the most holds an answer names; its count says how
// many there are.
const serverLegalHoldsListed = 20

// legalHoldsIn are the holds in force in a data folder's files, the
// documents' first; it fails where a file that is there can't say.
func legalHoldsIn(ctx context.Context, dataDir string) ([]administratorLegalHold, error) {
	holds := []administratorLegalHold{}
	if err := readRestingDocuments(dataDir, func(db *sql.DB) error {
		return organizationHoldsInForce(ctx, db, func(of, name string) {
			holds = append(holds, administratorLegalHold{Of: of, Name: name})
		})
	}); err != nil {
		return nil, fmt.Errorf("reading the legal holds over the pages: %w", err)
	}
	for _, service := range mountedServices {
		if service.LegalHolds == nil {
			continue
		}
		if err := serviceHoldsIn(ctx, dataDir, service, func(of, name string) {
			holds = append(holds, administratorLegalHold{Service: service.Name, Of: of, Name: name})
		}); err != nil {
			return nil, fmt.Errorf("reading the legal holds in the %s service: %w", service.Name, err)
		}
	}
	return holds, nil
}

// serviceHoldsIn calls hold with each in force in a service's file in a data folder.
func serviceHoldsIn(ctx context.Context, dataDir string, service Service, hold func(of, name string)) error {
	return readRestingFile(ctx, dataDir, service.Name, func(db *sql.DB) error { return service.LegalHolds(ctx, db, hold) })
}

// serviceHeldIn says whether a legal hold is in force in the file a service,
// by its name, has in a data folder.
func serviceHeldIn(ctx context.Context, dataDir, name string) (held bool, err error) {
	for _, service := range mountedServices {
		if service.Name == name && service.LegalHolds != nil {
			err = serviceHoldsIn(ctx, dataDir, service, func(string, string) { held = true })
		}
	}
	return held, err
}

// readRestingDocuments has read use the documents' database as it lies in a
// data folder; one that isn't there isn't read.
func readRestingDocuments(dataDir string, read func(*sql.DB) error) error {
	path := filepath.Join(dataDir, dataDatabaseFile)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	return errors.Join(read(db), db.Close())
}

// organizationHoldsInForce are the organizations' holds in force, whether the
// organization module runs or not; data from before there were any has none.
func organizationHoldsInForce(ctx context.Context, db *sql.DB, hold func(of, name string)) error {
	known := 0
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`,
		organizationLegalHoldsTable).Scan(&known); err != nil || known == 0 {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(organization.name, ''), hold.name FROM leafen_organization_legal_holds AS hold
		LEFT JOIN leafen_organizations AS organization ON organization.id = hold.organization_id
		WHERE hold.status = 'active' ORDER BY hold.created_at, hold.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		of, name := "", ""
		if err := rows.Scan(&of, &name); err != nil {
			return err
		}
		hold(of, name)
	}
	return rows.Err()
}

// legalHoldsListed are the first of them, as an answer names them.
func legalHoldsListed(holds []administratorLegalHold) []administratorLegalHold {
	return holds[:min(len(holds), serverLegalHoldsListed)]
}

// serverHeldError is what would take all a server holds away kept back while
// legal holds are in force.
type serverHeldError struct{ holds []administratorLegalHold }

func (held serverHeldError) Error() string {
	return fmt.Sprintf("%d legal holds are in force on this server", len(held.holds))
}

func (held serverHeldError) Is(target error) bool {
	return target == errLegalHoldPreventsPermanentDelete
}

// assertNoLegalHoldInFolder fails with serverHeldError while a hold is in
// force in a data folder.
func assertNoLegalHoldInFolder(ctx context.Context, dataDir string) error {
	holds, err := legalHoldsIn(ctx, dataDir)
	if err != nil {
		return errors.Join(errLegalHoldUnavailable, err)
	}
	if len(holds) > 0 {
		return serverHeldError{holds}
	}
	return nil
}

// refuseWhileServerHeld answers a request that would take all the server
// holds away, what says so ("Resetting this server erases"), while a legal
// hold is in force: 412 with the holds that are, or that they can't be read.
// named has the refusal say whose and which they are, for whoever may know.
func refuseWhileServerHeld(event *core.RequestEvent, what string, named bool) (refused bool, err error) {
	held := serverHeldError{}
	err = assertNoLegalHoldInFolder(event.Request.Context(), event.App.DataDir())
	switch {
	case err == nil:
		return false, nil
	case errors.As(err, &held):
		return true, apiErrorFrom(event, http.StatusPreconditionFailed, errorCodeLegalHoldPreventsPermanentDelete,
			held.message(what, named), err)
	}
	return true, apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeLegalHoldUnavailable,
		"Couldn't read whether a legal hold is in force on this server, so nothing was changed.", err)
}

func (held serverHeldError) message(what string, named bool) string {
	count := "a legal hold is"
	if len(held.holds) > 1 {
		count = fmt.Sprintf("%d legal holds are", len(held.holds))
	}
	message := what + " what " + count + " keeping. Release every hold first"
	if !named {
		return message + "."
	}
	names := []string{}
	for _, hold := range legalHoldsListed(held.holds) {
		names = append(names, hold.said())
	}
	if left := len(held.holds) - len(names); left > 0 {
		names = append(names, fmt.Sprintf("and %d more", left))
	}
	return message + ": " + strings.Join(names, "; ") + "."
}

// said is a hold as a refusal names it: whose it is, in which service, and its
// own name.
func (hold administratorLegalHold) said() string {
	of := hold.Of
	if at := slices.IndexFunc(mountedServices, func(service Service) bool { return service.Name == hold.Service }); at >= 0 {
		of = strings.TrimSpace(serviceCalled(mountedServices[at]) + " " + of)
	}
	return strings.TrimSpace(of + " “" + hold.Name + "”")
}
