package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The one license file a server holds (commercial_license.go), as it was put
// in, with when its number was last checked against the revoked numbers and
// what that said. It goes with the server's data — a backup, a restore, a
// standby, a server's move — because the license is the company's, not the
// server's. Migration 924 makes its table.

const commercialLicenseTable = "leafen_commercial_license"

// How long a check of the revoked numbers may take before it says it
// couldn't reach them.
const commercialLicenseRevocationLimit = 15 * time.Second

var (
	errCommercialLicenseListUnreachable = errors.New("commercial license revocation list unreachable")
	commercialLicenseNumberHashPattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type storedCommercialLicense struct {
	Content             string `db:"content"`
	Number              string `db:"number"`
	AddedBy             string `db:"added_by"`
	AddedAt             int64  `db:"added_at"`
	RevocationCheckedAt int64  `db:"revocation_checked_at"`
	Revoked             bool   `db:"revoked"`
}

func ensureNativeCommercialLicenseSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE {{leafen_commercial_license}} (
		[[id]] TEXT PRIMARY KEY NOT NULL CHECK ([[id]] = 'current'),
		[[content]] TEXT NOT NULL CHECK (length([[content]]) BETWEEN 1 AND 16384),
		[[number]] TEXT NOT NULL CHECK (length([[number]]) BETWEEN 1 AND 40),
		[[added_by]] TEXT NOT NULL,
		[[added_at]] INTEGER NOT NULL CHECK ([[added_at]] > 0),
		[[revocation_checked_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[revocation_checked_at]] >= 0),
		[[revoked]] INTEGER NOT NULL DEFAULT 0 CHECK ([[revoked]] IN (0, 1))
	)`).Execute(); err != nil {
		return err
	}
	if err := trackInstanceProductExportSourceRevisions(app, commercialLicenseTable); err != nil {
		return err
	}
	return validateNativeCommercialLicenseSchema(app)
}

func validateNativeCommercialLicenseSchema(app core.App) error {
	if !app.HasTable(commercialLicenseTable) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// loadCommercialLicense is the file the server holds, or false when it holds
// none.
func loadCommercialLicense(app core.App) (storedCommercialLicense, bool, error) {
	stored := storedCommercialLicense{}
	err := app.DB().NewQuery(`SELECT [[content]], [[number]], [[added_by]], [[added_at]], [[revocation_checked_at]], [[revoked]]
		FROM {{leafen_commercial_license}} WHERE [[id]] = 'current'`).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return storedCommercialLicense{}, false, nil
	}
	return stored, err == nil, err
}

// putCommercialLicense keeps a file whose signature and terms were read, in
// place of any held before, and says the number it replaced.
func putCommercialLicense(app core.App, content string, terms commercialLicenseTerms, actorID string) (string, error) {
	replaced := ""
	err := app.RunInTransaction(func(tx core.App) error {
		previous, held, err := loadCommercialLicense(tx)
		if err != nil {
			return err
		}
		if held {
			replaced = previous.Number
		}
		_, err = tx.DB().NewQuery(`INSERT INTO {{leafen_commercial_license}}
			([[id]], [[content]], [[number]], [[added_by]], [[added_at]], [[revocation_checked_at]], [[revoked]])
			VALUES ('current', {:content}, {:number}, {:actor}, {:at}, 0, 0)
			ON CONFLICT ([[id]]) DO UPDATE SET [[content]] = excluded.[[content]], [[number]] = excluded.[[number]],
				[[added_by]] = excluded.[[added_by]], [[added_at]] = excluded.[[added_at]],
				[[revocation_checked_at]] = 0, [[revoked]] = 0`).
			Bind(dbx.Params{"content": content, "number": terms.Number, "actor": actorID, "at": time.Now().UnixMilli()}).Execute()
		if err != nil {
			return err
		}
		return keepCommercialLicenseAudit(tx, actorID, "commercial_license", replaced, terms.Number)
	})
	return replaced, err
}

// removeCommercialLicense takes the held file out, and says its number; ""
// when there was none.
func removeCommercialLicense(app core.App, actorID string) (string, error) {
	removed := ""
	err := app.RunInTransaction(func(tx core.App) error {
		previous, held, err := loadCommercialLicense(tx)
		if err != nil || !held {
			return err
		}
		removed = previous.Number
		if _, err := tx.DB().NewQuery(`DELETE FROM {{leafen_commercial_license}} WHERE [[id]] = 'current'`).Execute(); err != nil {
			return err
		}
		return keepCommercialLicenseAudit(tx, actorID, "commercial_license", removed, "")
	})
	return removed, err
}

// keepCommercialLicenseAudit keeps the change in the server's audit log, its
// numbers as from and to; these count apart from the main settings', under
// their own name.
func keepCommercialLicenseAudit(tx core.App, actorID, field, from, to string) error {
	revision := 0
	if err := tx.DB().NewQuery(`SELECT COALESCE(MAX([[revision]]), 0) + 1 FROM {{leafen_server_settings_audit_events}}
		WHERE [[field]] = {:field}`).Bind(dbx.Params{"field": field}).Row(&revision); err != nil {
		return err
	}
	_, err := tx.DB().Insert("leafen_server_settings_audit_events", dbx.Params{
		"id": core.GenerateDefaultRandomId(), "actor_id": actorID, "revision": revision,
		"field": field, "from_value": from, "to_value": to, "details": serverAuditThrough(tx), "created_at": time.Now().UnixMilli(),
	}).Execute()
	return err
}

// commercialLicenseRevocationAddress is where the revoked numbers are read:
// beside the release's lists, or "" where this build names no list address.
func commercialLicenseRevocationAddress() string {
	source := releaseListURL()
	if source == "" {
		return ""
	}
	return source + "/" + commercialLicenseRevocationsFile
}

// commercialLicenseRevocations is the revoked numbers' file.
type commercialLicenseRevocations struct {
	Format  int      `json:"format"`
	Revoked []string `json:"revoked"`
}

var commercialLicenseRevocationClient = &http.Client{
	Timeout: commercialLicenseRevocationLimit,
	CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !allowedReleaseManifestURL(request.URL.String()) {
			return errCommercialLicenseListUnreachable
		}
		return nil
	},
}

// fetchCommercialLicenseRevocations reads the revoked numbers as a plain GET
// that carries nothing about this server: no cookies, no query, no number.
func fetchCommercialLicenseRevocations(ctx context.Context) (map[string]bool, error) {
	address := commercialLicenseRevocationAddress()
	if address == "" || outwardConnectionsOff() {
		return nil, errCommercialLicenseListUnreachable
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.Join(errCommercialLicenseListUnreachable, err)
	}
	request.Header.Set("User-Agent", "Leafen")
	request.Header.Set("Accept", "application/json")
	response, err := commercialLicenseRevocationClient.Do(request)
	if err != nil {
		return nil, errors.Join(errCommercialLicenseListUnreachable, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxReleaseManifestBytes+1))
	if err != nil || response.StatusCode != http.StatusOK || len(raw) > maxReleaseManifestBytes {
		return nil, errors.Join(errCommercialLicenseListUnreachable, err)
	}
	list := commercialLicenseRevocations{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&list) != nil || list.Format != 1 {
		return nil, errCommercialLicenseListUnreachable
	}
	revoked := map[string]bool{}
	for _, hash := range list.Revoked {
		if !commercialLicenseNumberHashPattern.MatchString(hash) {
			return nil, errCommercialLicenseListUnreachable
		}
		revoked[hash] = true
	}
	return revoked, nil
}

// checkCommercialLicenseRevocation sets the held file's number against the
// revoked numbers and keeps what they said; changed says whether that turned.
func checkCommercialLicenseRevocation(ctx context.Context, app core.App, actorID string) (changed bool, err error) {
	stored, held, err := loadCommercialLicense(app)
	if err != nil || !held {
		return false, err
	}
	revocations, err := fetchCommercialLicenseRevocations(ctx)
	if err != nil {
		return false, err
	}
	revoked := revocations[commercialLicenseNumberHash(stored.Number)]
	err = app.RunInTransaction(func(tx core.App) error {
		result, err := tx.DB().NewQuery(`UPDATE {{leafen_commercial_license}} SET [[revocation_checked_at]] = {:at}, [[revoked]] = {:revoked}
			WHERE [[id]] = 'current' AND [[number]] = {:number}`).
			Bind(dbx.Params{"at": time.Now().UnixMilli(), "revoked": revoked, "number": stored.Number}).Execute()
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil || rows == 0 || revoked == stored.Revoked {
			return err
		}
		changed = true
		return keepCommercialLicenseAudit(tx, actorID, "commercial_license_revoked", strconv.FormatBool(stored.Revoked), strconv.FormatBool(revoked))
	})
	return changed, err
}
