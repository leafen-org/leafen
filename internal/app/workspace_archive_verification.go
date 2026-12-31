package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Leafen archive's page, database page and data source line carries its own
// verification — who verified it, when, until when, and its owners — so that
// a workspace exported, or moved to another server, is as verified as it was.
// One verified by its database's Verification property carries it in that
// value, which the import has its page follow as the data source names the
// property again (publishWorkspaceArchiveVerificationPairs). Before, an archive
// held a wiki's alone: every other page came in unverified, its cell still
// saying it was, and what was to run out never did.
//
// Who verified a page is, as who made one is, whoever a move paired them with;
// a file is anyone's to write, so it makes no one here a page's verifier but
// the person importing it, and names another beside
// (workspace_import_archive_writers.go), to be matched later
// (mapImportedPeoplePairs). Its owners are too, but for the workspace's own
// members, who may be its owners.
// Whoever brings an archive in is a member of the workspace, who may verify
// each of its pages: a guest brings none in.

// archiveVerification is a page's or a database's own verification in an archive.
type archiveVerification struct {
	VerifiedAt string   `json:"verifiedAt,omitempty"`
	VerifiedBy string   `json:"verifiedBy,omitempty"`
	ExpiresAt  string   `json:"expiresAt,omitempty"`
	Owners     []string `json:"owners,omitempty"`
}

// workspaceExportVerificationPatch is what a line adds for the verification
// kept on the row aliased — a page's or a data source's — with the owners of
// that page and data source; '{}' for one with neither. A page verified by its
// database's property, where holds is false, adds none.
func workspaceExportVerificationPatch(alias, pageID, dataSourceID, holds string) string {
	owners := `FROM {{leafen_wiki_page_owners}} AS [[page_owner]]
		WHERE [[page_owner]].[[page_id]] = ` + pageID + ` AND [[page_owner]].[[data_source_id]] = ` + dataSourceID
	return `CASE WHEN ` + holds + ` AND (` + alias + `.[[verified_at]] != '' OR EXISTS (SELECT 1 ` + owners + `)) THEN json_object('verification', json_object(
		'verifiedAt', NULLIF(` + alias + `.[[verified_at]], ''), 'verifiedBy', NULLIF(` + alias + `.[[verified_by]], ''),
		'expiresAt', NULLIF(` + alias + `.[[verification_expires_at]], ''), 'owners', json((SELECT json_group_array([[owned]].[[user_id]])
			FROM (SELECT [[page_owner]].[[user_id]] ` + owners + ` ORDER BY [[page_owner]].[[position]]) AS [[owned]])))) ELSE '{}' END`
}

// workspaceImportArchiveVerification is a line's verification with the people
// here; nil for none.
func workspaceImportArchiveVerification(db workspaceImportArchiveQueryer, given *archiveVerification) (*archiveVerification, error) {
	if given == nil {
		return nil, nil
	}
	read := &archiveVerification{}
	for _, part := range []struct {
		given string
		read  *string
		name  string
	}{{given.VerifiedAt, &read.VerifiedAt, "verifiedAt"}, {given.ExpiresAt, &read.ExpiresAt, "expiresAt"}} {
		if part.given == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, part.given)
		if err != nil {
			return nil, workspaceImportInvalid("verification." + part.name + " isn't a time as RFC 3339 writes it")
		}
		*part.read = at.UTC().Format(time.RFC3339Nano)
	}
	if read.VerifiedAt == "" {
		read.ExpiresAt = ""
	} else if given.VerifiedBy != "" {
		person, _, _, err := workspaceImportArchiveWriter(db, given.VerifiedBy)
		if err != nil {
			return nil, err
		}
		read.VerifiedBy = person
	}
	for _, owner := range given.Owners {
		person, _, _, err := workspaceImportArchiveWriter(db, owner)
		if err != nil {
			return nil, err
		}
		if person != "" && !slices.Contains(read.Owners, person) && len(read.Owners) < maxWikiOwnersPerPage {
			read.Owners = append(read.Owners, person)
		}
	}
	return read, nil
}

// workspaceImportArchiveVerifiers are whoever a line says verified what it
// holds, or owns it so: its page or database, or a database page by its values.
func workspaceImportArchiveVerifiers(line map[string]any) []string {
	verifiers := []string{}
	if verification, ok := line["verification"].(map[string]any); ok {
		owners, _ := verification["owners"].([]any)
		for _, person := range append(owners, verification["verifiedBy"]) {
			if id, _ := person.(string); id != "" {
				verifiers = append(verifiers, id)
			}
		}
	}
	values, _ := line["values"].(map[string]any)
	for _, cell := range values {
		cell, _ := cell.(map[string]any)
		if cell["type"] != graphValueTypeVerification {
			continue
		}
		value, _ := cell["value"].(map[string]any)
		if id, _ := value["verified_by"].(string); id != "" {
			verifiers = append(verifiers, id)
		}
	}
	return verifiers
}

// workspaceImportArchiveVerificationValue is a Verification value with
// whoever verified it as they are here.
func workspaceImportArchiveVerificationValue(db workspaceImportArchiveQueryer, raw json.RawMessage) (json.RawMessage, error) {
	value := map[string]any{}
	if json.Unmarshal(raw, &value) != nil {
		return raw, nil
	}
	verifier, _ := value["verified_by"].(string)
	if verifier == "" {
		return raw, nil
	}
	person, _, _, err := workspaceImportArchiveWriter(db, verifier)
	if err != nil {
		return nil, err
	}
	value["verified_by"] = person
	return json.Marshal(value)
}

// keepWorkspaceImportVerification gives an imported page or database the
// verification its line carried, with its reminder when it is still to run
// out. Its owners are at least whoever verified it, or the importer.
func keepWorkspaceImportVerification(app core.App, target verificationTarget, importerID string, brought *archiveVerification, now time.Time) error {
	if brought == nil {
		return nil
	}
	stored, _, err := loadStoredVerification(app, target)
	if err != nil {
		return err
	}
	owners := make([]string, 0, len(brought.Owners))
	for _, owner := range brought.Owners {
		account := strings.TrimPrefix(owner, workspaceImportPersonPrefix)
		if member, err := pageVerificationWorkspaceMember(app, stored.WorkspaceID, account); err != nil {
			return err
		} else if member {
			owner = account
		}
		if !slices.Contains(owners, owner) {
			owners = append(owners, owner)
		}
	}
	if len(owners) == 0 && brought.VerifiedAt != "" {
		owners = []string{firstNonempty(brought.VerifiedBy, importerID)}
	}
	if err := setVerificationOwners(app, target, owners, now); err != nil {
		return err
	}
	next := stored
	next.VerifiedAt, next.VerifiedBy, next.ExpiresAt = brought.VerifiedAt, brought.VerifiedBy, brought.ExpiresAt
	if next.VerifiedAt == "" && stored.VerifiedAt == "" {
		return nil
	}
	next.Generation++
	if err := scheduleVerification(app, target, next, now); err != nil {
		return err
	}
	return saveVerification(app, target, stored.Revision, next)
}

// publishWorkspaceArchiveVerificationPairs has each imported data source that
// was no wiki's name its Verification property and that one's Owner, as the
// data source it was exported from did, and its pages follow their values. An
// archive made before it carried anything of it brings it too, its property
// lines saying as much, or, of a database an earlier version moved from Notion,
// the two by their names, as that database names them once its server is
// updated (database_verification_naming.go).
func publishWorkspaceArchiveVerificationPairs(txApp core.App, jobID string, authorization workspaceAuthorization, now time.Time) error {
	unnamed, err := unnamedVerifications(txApp, `[[source]].[[workspace_id]] = {:workspaceId} AND [[source]].[[wiki]] = 0`,
		dbx.Params{"workspaceId": authorization.WorkspaceID})
	if err != nil {
		return err
	}
	for _, found := range unnamed {
		if brought, err := workspaceImportBroughtPage(txApp, jobID, found.PageID); err != nil {
			return err
		} else if !brought {
			continue
		}
		if err := found.follow(txApp, now); err != nil {
			return err
		}
	}
	return nil
}

// workspaceImportPagesOver is how many databases' pages over a page an
// import's own is looked for.
const workspaceImportPagesOver = 1000

// workspaceImportBroughtPage is whether an import made the page: one of its
// own, or a page of a database on one, however many over.
func workspaceImportBroughtPage(app core.App, jobID, pageID string) (bool, error) {
	for range workspaceImportPagesOver {
		var brought bool
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspace_archive_import_pages}}
			WHERE [[job_id]] = {:jobId} AND [[page_id]] = {:pageId})`).
			Bind(dbx.Params{"jobId": jobID, "pageId": pageID}).Row(&brought); err != nil || brought {
			return brought, err
		}
		err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": pageID}).Row(&pageID)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	return false, nil
}
