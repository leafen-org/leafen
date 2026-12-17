package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// An organization's move from another drive, as the admin console's data
// migration: an administrator says whose files there, or which folder, go to
// whom or to which shared drive here, and who the people there are here;
// each such line is then brought by an import (import.go) — its ZIPs, or
// what an agent sends to its door — into that person's My Drive as theirs,
// or into the shared drive, and the move says how far each is and what was
// left out. What was shared there is shared again only as the administrator
// asks, by who is who.

// MigrationsPath is where the drive answers data migrations.
const MigrationsPath = ImportPath + "migrations"

const (
	// migrationLinesMost is how many lines a move holds, and
	// migrationPeopleMost how many people it knows there.
	migrationLinesMost  = 5000
	migrationPeopleMost = 20_000
	migrationsListed    = 100
)

func (api *API) migrationRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle("GET "+MigrationsPath, api.admin(api.listMigrations))
	handle("POST "+MigrationsPath, api.admin(api.createMigration))
	handle("GET "+MigrationsPath+"/{migrationId}", api.admin(api.getMigration))
	handle("PATCH "+MigrationsPath+"/{migrationId}", api.admin(api.updateMigration))
	handle("DELETE "+MigrationsPath+"/{migrationId}", api.admin(api.deleteMigration))
	handle("POST "+MigrationsPath+"/{migrationId}/lines/{line}/start", api.admin(api.startMigrationLine))
	handle("POST "+MigrationsPath+"/{migrationId}/shares", api.admin(api.shareMigration))
	handle("GET "+MigrationsPath+"/{migrationId}/report", api.admin(api.migrationReport))
}

// migrationInput is a move as an administrator writes it. A line's target is
// a person's address or ID, or a shared drive's ID or name; people are who
// each address at the source is here, an address or an ID.
type migrationInput struct {
	Name   *string           `json:"name"`
	Source string            `json:"source"`
	Lines  []migrationTarget `json:"lines"`
	People map[string]string `json:"people"`
	// Settings are its own, as the original's fourth step (data_migration_settings.go).
	Settings *migrationSettings `json:"settings"`
}

type migrationTarget struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// refusedLine names a line a move can't take, with why.
type refusedLine struct {
	Line    int    `json:"line"`
	Source  string `json:"source"`
	Target  string `json:"target"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func (api *API) createMigration(response http.ResponseWriter, request *http.Request, person member) {
	var wanted migrationInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if _, known := importSources[wanted.Source]; !known {
		writeInvalid(response, "source is one of googleDrive, dropbox, oneDrive and sharePoint.")
		return
	}
	ctx := request.Context()
	name := ""
	if wanted.Name != nil {
		name = strings.TrimSpace(*wanted.Name)
	}
	if name == "" {
		name = importSources[wanted.Source]
	}
	lines, people, ok := api.migrationSound(response, request, person, wanted, 0)
	if !ok {
		return
	}
	settings, ok := settingsSound(response, wanted.Settings)
	if !ok {
		return
	}
	id := NewID()
	if err := inTransaction(ctx, api.store.DB(), func(q querier) error {
		if _, err := q.ExecContext(ctx, `INSERT INTO data_migrations (id, name, source, people, settings, created_by, created_time) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, name, wanted.Source, people, settings, person.UserID, Now()); err != nil {
			return err
		}
		return addMigrationLines(ctx, q, id, 0, lines)
	}); err != nil {
		writeBackendError(response)
		return
	}
	api.tellLog(ctx, "CREATE_DATA_MIGRATION", "DATA_MIGRATION_NAME", name, "NEW_VALUE", importSources[wanted.Source])
	api.answerMigration(response, request, id)
}

// migrationLine is a line as it is kept.
type migrationLine struct {
	seq                     int
	source, userID, driveID string
}

func addMigrationLines(ctx context.Context, q querier, id string, after int, lines []migrationLine) error {
	for at, line := range lines {
		if _, err := q.ExecContext(ctx, `INSERT INTO data_migration_lines (migration_id, seq, source, user_id, drive_id) VALUES (?, ?, ?, ?, ?)`,
			id, after+at+1, line.source, line.userID, line.driveID); err != nil {
			return err
		}
	}
	return nil
}

// migrationSound reads a move's lines and people, refusing it with each line
// it can't take, so a list of hundreds is mended at once.
func (api *API) migrationSound(response http.ResponseWriter, request *http.Request, person member, wanted migrationInput, held int) ([]migrationLine, string, bool) {
	ctx := request.Context()
	if held+len(wanted.Lines) > migrationLinesMost || len(wanted.People) > migrationPeopleMost {
		writeInvalid(response, fmt.Sprintf("A migration holds at most %d lines and knows at most %d people at the source.", migrationLinesMost, migrationPeopleMost))
		return nil, "", false
	}
	lines, refused := []migrationLine{}, []refusedLine{}
	for at, given := range wanted.Lines {
		line, err := api.migrationTo(ctx, person, strings.TrimSpace(given.Target))
		line.source = strings.TrimSpace(given.Source)
		var refusal *apiError
		switch {
		case errors.As(err, &refusal):
			refused = append(refused, refusedLine{Line: at + 1, Source: given.Source, Target: given.Target, Reason: refusal.reason, Message: refusal.message})
		case err != nil:
			writeBackendError(response)
			return nil, "", false
		case line.source == "":
			refused = append(refused, refusedLine{Line: at + 1, Target: given.Target, Reason: "noSource", Message: "The line doesn't say whose files, or which folder, at the source."})
		}
		lines = append(lines, line)
	}
	if len(refused) > 0 {
		writeJSON(response, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": http.StatusBadRequest, "status": "INVALID_ARGUMENT",
			"message": fmt.Sprintf("%d of %d lines can't be taken. The first: line %d, %s", len(refused), len(wanted.Lines), refused[0].Line, refused[0].Message),
			"errors":  []any{map[string]any{"domain": "global", "reason": "migrationLines", "message": refused[0].Message}}}, "lines": refused})
		return nil, "", false
	}
	people := map[string]string{}
	for at, here := range wanted.People {
		if at, here = strings.ToLower(strings.TrimSpace(at)), strings.TrimSpace(here); at != "" && here != "" {
			people[at] = here
		}
	}
	text, _ := json.Marshal(people)
	return lines, string(text), true
}

// migrationTo is where a line's files go: a person of the organization, by
// their address or ID, or a shared drive the administrator may add files to,
// by its ID or its name.
func (api *API) migrationTo(ctx context.Context, person member, target string) (migrationLine, error) {
	if target == "" {
		return migrationLine{}, lineRefused("noTarget", "The line doesn't say to whom, or to which shared drive, here.")
	}
	one, err := api.migrationPerson(ctx, target)
	if err != nil || one.UserID != "" {
		return migrationLine{userID: one.UserID}, err
	}
	drives, err := idsOf(ctx, api.store.DB(), `SELECT id FROM drives WHERE id = ? UNION SELECT id FROM drives WHERE name = ? LIMIT 2`, target, target)
	if err != nil {
		return migrationLine{}, err
	}
	switch len(drives) {
	case 0:
		return migrationLine{}, lineRefused("targetNotFound", "No one here has this address, and no shared drive this name: "+target+".")
	case 2:
		return migrationLine{}, lineRefused("manyDrives", "More than one shared drive is called "+target+": give its ID.")
	}
	role, err := api.memberRole(ctx, api.store.DB(), person, drives[0])
	if err != nil {
		return migrationLine{}, err
	}
	if !atLeast(role, "writer") {
		return migrationLine{}, lineRefused("notMember", "You can't add files to the shared drive "+api.driveName(ctx, drives[0])+": make yourself its member first.")
	}
	return migrationLine{driveID: drives[0]}, nil
}

// lineRefused is why a line can't be taken.
func lineRefused(reason, message string) error {
	return &apiError{status: http.StatusBadRequest, reason: reason, message: message}
}

// migrationPerson is the account of the organization's an address or an ID
// names, {} for none: as the administrator knows it, proven theirs or not.
func (api *API) migrationPerson(ctx context.Context, named string) (account.Account, error) {
	if api.checks.Accounts == nil {
		return account.Account{}, errors.New("drive: the server gives no accounts")
	}
	wanted := account.AccountsWanted{IDs: []string{named}, Most: 1}
	if strings.Contains(named, "@") {
		wanted = account.AccountsWanted{Find: named, Most: 20}
	}
	found, err := api.checks.Accounts(ctx, wanted)
	if err != nil {
		return account.Account{}, err
	}
	at := slices.IndexFunc(found, func(one account.Account) bool {
		return one.UserID == named || strings.EqualFold(one.Email, named) ||
			slices.ContainsFunc(one.Addresses, func(address string) bool { return strings.EqualFold(address, named) })
	})
	if at < 0 {
		return account.Account{}, nil
	}
	if outside, err := api.isOutside(ctx, found[at].UserID); err != nil || outside || found[at].Suspended {
		if err == nil {
			err = lineRefused("notOurs", named+" is a guest or a suspended account: files move to the organization's own people.")
		}
		return account.Account{}, err
	}
	return found[at], nil
}

func (api *API) updateMigration(response http.ResponseWriter, request *http.Request, person member) {
	var wanted migrationInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx, id := request.Context(), request.PathValue("migrationId")
	if _, ok := api.migrationNamed(response, request, id); !ok {
		return
	}
	var last, held int
	if err := api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0), COUNT(*) FROM data_migration_lines WHERE migration_id = ?`, id).Scan(&last, &held); err != nil {
		writeBackendError(response)
		return
	}
	lines, people, ok := api.migrationSound(response, request, person, wanted, held)
	if !ok {
		return
	}
	settings, ok := settingsSound(response, wanted.Settings)
	if !ok {
		return
	}
	if err := inTransaction(ctx, api.store.DB(), func(q querier) error {
		if wanted.Settings != nil {
			if _, err := q.ExecContext(ctx, `UPDATE data_migrations SET settings = ? WHERE id = ?`, settings, id); err != nil {
				return err
			}
		}
		if wanted.Name != nil && strings.TrimSpace(*wanted.Name) != "" {
			if _, err := q.ExecContext(ctx, `UPDATE data_migrations SET name = ? WHERE id = ?`, strings.TrimSpace(*wanted.Name), id); err != nil {
				return err
			}
		}
		if wanted.People != nil {
			if _, err := q.ExecContext(ctx, `UPDATE data_migrations SET people = ? WHERE id = ?`, people, id); err != nil {
				return err
			}
		}
		return addMigrationLines(ctx, q, id, last, lines)
	}); err != nil {
		writeBackendError(response)
		return
	}
	api.answerMigration(response, request, id)
}

// deleteMigration puts a move away: the imports still going on are given
// up, and what came stays.
func (api *API) deleteMigration(response http.ResponseWriter, request *http.Request, person member) {
	ctx, id := request.Context(), request.PathValue("migrationId")
	one, ok := api.migrationNamed(response, request, id)
	if !ok {
		return
	}
	db := api.store.DB()
	going, err := idsOf(ctx, db, `SELECT id FROM imports WHERE migration_id = ? AND migration_id <> '' AND state <> 'done'`, id)
	for _, each := range going {
		if err == nil {
			_, err = db.ExecContext(ctx, `UPDATE imports SET state = 'stopped', dismissed = 1, door = '', updated_time = ? WHERE id = ? AND state <> 'done'`, Now(), each)
		}
		if err == nil {
			api.importing.stop(each)
			err = api.dropArchives(context.WithoutCancel(ctx), each)
		}
	}
	if err == nil {
		err = inTransaction(ctx, db, func(q querier) error {
			// Their own people's from here on, and let go of as any ended import is.
			if _, err := q.ExecContext(ctx, `UPDATE imports SET migration_id = '', dismissed = 1 WHERE migration_id = ? AND migration_id <> ''`, id); err != nil {
				return err
			}
			_, err := q.ExecContext(ctx, `DELETE FROM data_migrations WHERE id = ?`, id)
			return err
		})
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	api.tellLog(ctx, "DELETE_DATA_MIGRATION", "DATA_MIGRATION_NAME", one.name)
	response.WriteHeader(http.StatusNoContent)
}

// startMigrationLine starts bringing one line's files: by its ZIPs, or with
// list true by a list and what it needs, as an import of a person's own is
// started (createImport), with an address that takes them (door).
func (api *API) startMigrationLine(response http.ResponseWriter, request *http.Request, person member) {
	var wanted importInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx, id := request.Context(), request.PathValue("migrationId")
	one, ok := api.migrationNamed(response, request, id)
	if !ok {
		return
	}
	line := migrationLine{}
	err := api.store.DB().QueryRowContext(ctx, `SELECT seq, source, user_id, drive_id FROM data_migration_lines WHERE migration_id = ? AND seq = ?`,
		id, request.PathValue("line")).Scan(&line.seq, &line.source, &line.userID, &line.driveID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "The migration has no line "+request.PathValue("line")+".")
		return
	}
	var going bool
	if err == nil {
		err = api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM imports WHERE migration_id = ? AND migration_id <> '' AND line = ? AND state IN ('receiving', 'waiting', 'running'))`,
			id, line.seq).Scan(&going)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	if going {
		writeFailure(response, &apiError{status: http.StatusConflict, reason: "conflict", message: "The line's files are coming already: go on with its import, or stop it first."})
		return
	}
	receiver := person
	if line.userID != "" {
		if receiver, err = api.migrationReceiver(ctx, line.userID); err != nil {
			writeFailure(response, err)
			return
		}
		receiver.origin = person.origin
	}
	wanted.Source, wanted.Door, wanted.ParentID, wanted.FolderID, wanted.migration, wanted.line = one.source, true, line.driveID, "", id, line.seq
	// What came of the line before goes on in its own folder.
	if err := api.store.DB().QueryRowContext(ctx, `SELECT i.folder_id FROM imports i JOIN files f ON f.id = i.folder_id AND f.trashed = 0
		WHERE i.migration_id = ? AND i.migration_id <> '' AND i.line = ? ORDER BY i.created_time DESC LIMIT 1`, id, line.seq).Scan(&wanted.FolderID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeBackendError(response)
		return
	}
	// A second folder of one source there is another's: its own here too.
	wanted.NewFolder = wanted.FolderID == ""
	made, more, err := api.startImport(ctx, receiver, wanted)
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.answerImportWith(response, request, person, made, more)
}

// migrationReceiver is the person a line's files go to, with a My Drive to
// take them where they never opened the drive.
func (api *API) migrationReceiver(ctx context.Context, userID string) (member, error) {
	one, err := api.migrationPerson(ctx, userID)
	if err != nil {
		return member{}, err
	}
	if one.UserID == "" {
		return member{}, invalid("The line's person has no account here any more.")
	}
	return api.join(ctx, account.Identity{UserID: one.UserID, Name: one.Name, Email: one.Email})
}

// shareMigration shares the items of the lines that are done again, as they
// were at the source, with whom its people are here; links and organization
// as an import's own (sharesWanted). No one is told.
func (api *API) shareMigration(response http.ResponseWriter, request *http.Request, person member) {
	var wanted sharesWanted
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx, id := request.Context(), request.PathValue("migrationId")
	one, ok := api.migrationNamed(response, request, id)
	if !ok {
		return
	}
	wanted.People = one.people
	if len(wanted.People) == 0 && one.settings.Unmapped == "" && !wanted.Links && !wanted.Organization {
		writeInvalid(response, "The migration doesn't say who the people at the source are here: give it people or settings.unmapped first, or ask for links or organization.")
		return
	}
	asked, _ := json.Marshal(wanted)
	done, err := api.store.DB().ExecContext(ctx, `UPDATE imports SET state = 'waiting', reason = '', shares_wanted = ?, shares_after = '', finished_time = NULL, updated_time = ?
		WHERE migration_id = ? AND migration_id <> '' AND state = 'done' AND had_shares = 1 AND NOT EXISTS (SELECT 1 FROM imports later
			WHERE later.migration_id = imports.migration_id AND later.migration_id <> '' AND later.line = imports.line AND later.created_time > imports.created_time)`, string(asked), Now(), id)
	if err != nil {
		writeBackendError(response)
		return
	}
	api.importSoon()
	count, _ := done.RowsAffected()
	api.tellLog(ctx, "SHARE_DATA_MIGRATION", "DATA_MIGRATION_NAME", one.name, "NEW_VALUE", fmt.Sprint(count))
	api.answerMigration(response, request, id)
}
