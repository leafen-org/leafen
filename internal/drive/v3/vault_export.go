package v3

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// An export of a matter is what a search found as it was when the export was
// made: the version of each file, kept until the export's time is over, and a
// list of what they are. It is put together as it is downloaded.

// VaultExportPath is where an export is downloaded, at an address signed for
// ten minutes (prepareExport), which a browser opens with no sign-in.
const VaultExportPath = VaultRoot + "exported/"

// exportMost is how many files an export holds, and exportTurn how many one
// write of it takes.
const (
	exportMost = 100_000
	exportTurn = 200
)

// exportedFile is what an export says of a file.
type exportedFile struct {
	foundFile
	Version       string   `json:"versionId,omitempty"`
	VersionTime   string   `json:"versionTime,omitempty"`
	Collaborators []string `json:"collaborators,omitempty"`
	Viewers       []string `json:"viewers,omitempty"`
	// Signatures are those asked of it, as they were then (exportedSignatures).
	Signatures *fileSignatures `json:"signatures,omitempty"`
}

func (api *API) createExport(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	matter, name, query, search, err := api.namedQuery(ctx, request)
	before := ""
	if err == nil && query.Options != nil && query.Options.Version != "" {
		at, parsed := time.Parse(time.RFC3339, query.Options.Version)
		if parsed != nil {
			err = invalid("versionDate takes an RFC 3339 time.")
		}
		before = at.UTC().Format(timeLayout)
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	id, text := NewID(), []byte{}
	text, _ = json.Marshal(query)
	db := api.store.DB()
	if _, err := db.ExecContext(ctx, `INSERT INTO vault_exports (id, matter_id, name, query, created_by, created_time) VALUES (?, ?, ?, ?, ?, ?)`,
		id, matter.ID, name, string(text), person.UserID, Now()); err != nil {
		writeBackendError(response, err)
		return
	}
	files, bytes, err := api.fillExport(ctx, id, search, before)
	if err != nil {
		_, _ = db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM vault_exports WHERE id = ?`, id)
		writeFailure(response, err)
		return
	}
	if _, err := db.ExecContext(ctx, `UPDATE vault_exports SET files = ?, bytes = ? WHERE id = ?`, files, bytes, id); err != nil {
		writeBackendError(response, err)
		return
	}
	api.tellLog(ctx, "CREATE_EXPORT", "EXPORT_NAME", name, "MATTER_NAME", matter.Name)
	api.answerExports(response, request, matter.ID, id)
}

// fillExport notes the files a search finds in an export, each with the
// version it had before a time, or its last.
func (api *API) fillExport(ctx context.Context, id string, search vaultSearch, before string) (files int, bytes int64, err error) {
	after := ""
	var ahead []foundFile // read and not written yet
	turns := newPace(ctx, api.store.DB(), &api.requests, exportTurn, exportTurn)
	for {
		if len(ahead) == 0 {
			if ahead, after, err = api.findFor(ctx, search, after, vaultReadMost); err != nil {
				return files, bytes, err
			}
		}
		if files+len(ahead) > exportMost {
			return files, bytes, invalid("An export holds up to 100,000 files. Narrow the search.")
		}
		found := ahead[:min(exportTurn, len(ahead))]
		ahead = ahead[len(found):]
		if err := api.labelWrite(ctx, func(ctx context.Context, tx *sql.Tx) error {
			for _, one := range found {
				facts := exportedFile{foundFile: one}
				var blob string
				var size int64
				err := tx.QueryRowContext(ctx, `SELECT id, modified_time, blob, size FROM (
					SELECT id, file_id, modified_time, blob, size FROM revisions UNION ALL SELECT id, file_id, modified_time, blob, size FROM purged_revisions
					UNION ALL SELECT id, file_id, modified_time, blob, size FROM vault_revisions) WHERE file_id = ? AND (? = '' OR modified_time < ?)
					ORDER BY modified_time DESC, id LIMIT 1`, one.ID, before, before).Scan(&facts.Version, &facts.VersionTime, &blob, &size)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				if facts.Collaborators, facts.Viewers, err = exportedPeople(ctx, tx, one.ID); err != nil {
					return err
				}
				if facts.Signatures, err = exportedSignatures(ctx, tx, one.ID); err != nil {
					return err
				}
				facts.Size = size
				text, _ := json.Marshal(facts)
				if _, err := tx.ExecContext(ctx, `INSERT INTO vault_export_files (export_id, seq, file_id, blob, facts) VALUES (?, ?, ?, ?, ?)`, id, files, one.ID, blob, string(text)); err != nil {
					return err
				}
				files, bytes = files+1, bytes+size
			}
			return nil
		}); err != nil {
			return files, bytes, err
		}
		if len(ahead) == 0 && after == "" {
			return files, bytes, nil
		}
		if err := turns.next(ctx); err != nil {
			return files, bytes, err
		}
	}
}

// exportedPeople are those who may edit a file and those who may only see or
// comment on it, by the permissions on itself.
func exportedPeople(ctx context.Context, q querier, id string) (collaborators, viewers []string, err error) {
	for _, each := range []struct {
		roles string
		into  *[]string
	}{{`'writer', 'fileOrganizer', 'organizer'`, &collaborators}, {`'reader', 'commenter'`, &viewers}} {
		if *each.into, err = idsOf(ctx, q, `SELECT DISTINCT CASE WHEN p.type IN ('anyone', 'domain') THEN p.type
			ELSE COALESCE(p.email_address, m.email_address, m.display_name, p.group_id, '') END
			FROM (SELECT type, role, file_id, email_address, user_id, group_id FROM permissions UNION ALL SELECT type, role, file_id, email_address, user_id, group_id FROM purged_permissions) p
			LEFT JOIN members m ON m.user_id = p.user_id WHERE p.file_id = ? AND p.role IN (`+each.roles+`)`, id); err != nil {
			return nil, nil, err
		}
	}
	return collaborators, viewers, nil
}

func (api *API) listExports(response http.ResponseWriter, request *http.Request, _ member) {
	api.answerExports(response, request, request.PathValue("matter"), "")
}

// answerExports answers a matter's exports, or one alone as it was made.
func (api *API) answerExports(response http.ResponseWriter, request *http.Request, matter, only string) {
	rows, err := api.store.DB().QueryContext(request.Context(), `SELECT e.id, e.name, e.query, e.created_time, e.files, e.bytes, COALESCE((SELECT COALESCE(NULLIF(m.email_address, ''), m.display_name)
		FROM members m WHERE m.user_id = e.created_by), ''), EXISTS (SELECT 1 FROM vault_export_files f WHERE f.export_id = e.id) FROM vault_exports e
		WHERE e.matter_id = ? AND (? = '' OR e.id = ?) ORDER BY e.created_time DESC`, matter, only, only)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer rows.Close()
	exports := []exportWire{}
	for rows.Next() {
		var id, name, query, created, by string
		var files, bytes int64
		var there bool
		if err := rows.Scan(&id, &name, &query, &created, &files, &bytes, &by, &there); err != nil {
			writeBackendError(response, err)
			return
		}
		state := "COMPLETED"
		if files > 0 && !there {
			state = "EXPIRED"
		}
		made, _ := time.Parse(timeLayout, created)
		exports = append(exports, exportWire{ID: id, MatterID: matter, Name: name, Query: json.RawMessage(query), Created: created, Requester: exportRequesterWire{Email: by},
			Status: state, Stats: exportStatsWire{Files: strconv.FormatInt(files, 10), Bytes: strconv.FormatInt(bytes, 10)},
			Expires: made.Add(exportKept).UTC().Format(timeLayout)})
	}
	if err := rows.Err(); err != nil {
		writeBackendError(response, err)
		return
	}
	if only != "" && len(exports) == 1 {
		writeJSON(response, http.StatusOK, written(exports[0]))
		return
	}
	writeJSON(response, http.StatusOK, written(exportListWire{Exports: exports}))
}

func (api *API) deleteExport(response http.ResponseWriter, request *http.Request, _ member) {
	api.changeAlert(response, request, `DELETE FROM vault_exports WHERE id = ? AND matter_id = ?`, request.PathValue("export"), request.PathValue("matter"))
}

func exportSignature(export, userID string, until int64) string {
	mac := hmac.New(sha256.New, takeoutKey)
	fmt.Fprintf(mac, "vault|%s|%s|%d", export, userID, until)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// prepareExport gives the administrator an address to download an export
// from for ten minutes.
func (api *API) prepareExport(response http.ResponseWriter, request *http.Request, person member) {
	ctx, id, name := request.Context(), request.PathValue("export"), ""
	if err := api.store.DB().QueryRowContext(ctx, `SELECT name FROM vault_exports e WHERE id = ? AND matter_id = ? AND (files = 0 OR EXISTS (SELECT 1 FROM vault_export_files f WHERE f.export_id = e.id))`,
		id, request.PathValue("matter")).Scan(&name); err != nil {
		writeError(response, http.StatusNotFound, "notFound", "There is no such export, or its fifteen days are over.")
		return
	}
	until := time.Now().Add(takeoutLife).Unix()
	api.tellLog(ctx, "DOWNLOAD_EXPORT", "EXPORT_NAME", name)
	writeJSON(response, http.StatusOK, written(downloadLinkWire{Expires: time.Unix(until, 0).UTC().Format(timeLayout),
		URL: VaultExportPath + id + "." + person.UserID + "." + strconv.FormatInt(until, 10) + "." + exportSignature(id, person.UserID, until)}))
}

// exportByKey answers an export's signed address: its files, named by their
// own names and IDs, and the list of them.
func (api *API) exportByKey(response http.ResponseWriter, request *http.Request) {
	fields := strings.Split(request.PathValue("key"), ".")
	if len(fields) != 4 {
		http.NotFound(response, request)
		return
	}
	until, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || time.Now().Unix() > until || !hmac.Equal([]byte(exportSignature(fields[0], fields[1], until)), []byte(fields[3])) {
		writeError(response, http.StatusForbidden, "forbidden", "This download address has lapsed; ask for a new one.")
		return
	}
	ctx := request.Context()
	if api.checks.Administrator != nil {
		if administers, err := api.checks.Administrator(ctx, fields[1]); err != nil || !administers {
			writeError(response, http.StatusForbidden, "forbidden", "Not Authorized to access this resource/api")
			return
		}
	}
	var name string
	if err := api.store.DB().QueryRowContext(ctx, `SELECT name FROM vault_exports WHERE id = ?`, fields[0]).Scan(&name); err != nil {
		http.NotFound(response, request)
		return
	}
	entries, list, signed, err := api.exportEntries(ctx, fields[0], fields[1])
	if err != nil {
		writeBackendError(response, err)
		return
	}
	plain := strings.Map(func(each rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, each) || each < ' ' {
			return '-'
		}
		return each
	}, name)
	entries = append(entries, &zipEntry{id: "metadata", name: plain + "-metadata.csv", mimeType: "text/csv", modified: Now(), text: list})
	if signed != "" {
		entries = append(entries, &zipEntry{id: "signatures", name: plain + "-signatures.json", mimeType: "application/json", modified: Now(), text: signed})
	}
	api.zipOut(ctx, response, entries, plain+".zip", "", plain+"-errors.txt")
}

// exportEntries are an export's files, the list of them, and the signatures
// asked of them, "" for none. A file of an app passed on since it was made is
// in the list with no name, and not among the files, until the app is taken back.
func (api *API) exportEntries(ctx context.Context, id, userID string) (entries []*zipEntry, listed, signed string, err error) {
	handed, err := api.handedPlaces(ctx, api.store.DB(), userID)
	if err != nil {
		return nil, "", "", err
	}
	unnamed := api.unnamed(ctx, userID, handed)
	rows, err := api.store.DB().QueryContext(ctx, `SELECT blob, facts FROM vault_export_files WHERE export_id = ? ORDER BY seq`, id)
	if err != nil {
		return nil, "", "", err
	}
	defer rows.Close()
	var text strings.Builder
	var signatures []map[string]any
	// A byte order mark has a spreadsheet read the list as UTF-8.
	text.WriteString("\xef\xbb\xbf")
	list := csv.NewWriter(&text)
	_ = list.Write([]string{"DocID", "Title", "DocumentType", "Author", "SharedDrive", "SharedDriveID", "DateCreated", "DateModified", "State", "DateDeleted", "Collaborators", "Viewers", "VersionID",
		"VersionDate", "FileName", "FileSize", "Held", "RetainedUntil", "SignatureRequest"})
	for rows.Next() {
		var blob, facts string
		if err := rows.Scan(&blob, &facts); err != nil {
			return nil, "", "", err
		}
		var one exportedFile
		if err := json.Unmarshal([]byte(facts), &one); err != nil {
			return nil, "", "", err
		}
		if title, without := unnamed(one.DriveID); without {
			one.Name, one.Collaborators, one.Viewers, one.Signatures, blob = title, nil, nil, nil, ""
		}
		asked := ""
		if one.Signatures != nil {
			asked = one.Signatures.Status
			signatures = append(signatures, map[string]any{"DocID": one.ID, "Title": one.Name, "signatures": one.Signatures})
		}
		ending := path.Ext(one.Name)
		name := strings.TrimSuffix(one.Name, ending) + "_" + one.ID + ending
		if blob != "" {
			entries = append(entries, &zipEntry{id: one.ID, name: name, mimeType: one.MimeType, blob: blob, modified: one.VersionTime})
		}
		_ = list.Write([]string{one.ID, cellText(one.Name), one.MimeType, one.Owner, cellText(one.Drive), one.DriveID, one.Created, one.Modified, one.State, one.Deleted, strings.Join(one.Collaborators, ", "),
			strings.Join(one.Viewers, ", "), one.Version, one.VersionTime, cellText(name), strconv.FormatInt(one.Size, 10), strconv.FormatBool(one.Held), one.Until, asked})
	}
	list.Flush()
	if len(signatures) > 0 {
		written, err := json.MarshalIndent(signatures, "", "  ")
		if err != nil {
			return nil, "", "", err
		}
		signed = string(written)
	}
	return entries, text.String(), signed, rows.Err()
}

// cellText keeps a spreadsheet from taking a file's name for a formula.
func cellText(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}
