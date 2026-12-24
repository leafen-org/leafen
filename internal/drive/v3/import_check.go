package v3

import (
	"net/http"
	"strings"
)

// checkedShown is how many of the items that differ a check names.
const checkedShown = 100

// checkImport compares what the source said there was with what is here: each
// file listed, whether it is here, and its size and hash, where the source
// gave one the drive reckons too, with the version the import wrote. What a
// ZIP held was checked as it was unpacked, against the archive's own sums;
// of it the check says what is here still as it came.
func (api *API) checkImport(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	one, err := api.importOf(ctx, api.store.DB(), person, request.PathValue("importId"))
	if err != nil {
		writeFailure(response, err)
		return
	}
	var same, changedSince, deletedSince, folders int64
	if err := api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(SUM(f.id IS NOT NULL AND NOT f.trashed AND f.head_revision_id = i.revision_id), 0),
		COALESCE(SUM(f.id IS NOT NULL AND NOT f.trashed AND i.revision_id <> '' AND f.head_revision_id <> i.revision_id), 0),
		COALESCE(SUM(i.revision_id <> '' AND (f.id IS NULL OR f.trashed)), 0), COALESCE(SUM(f.id IS NOT NULL AND NOT f.trashed AND i.revision_id = ''), 0)
		FROM import_items i LEFT JOIN files f ON f.id = i.file_id WHERE i.place = ? AND i.origin NOT LIKE '//version/%'`, one.folderID).
		Scan(&same, &changedSince, &deletedSince, &folders); err != nil {
		writeBackendError(response, err)
		return
	}
	answer := importCheckWire{Kind: "drive#importCheck", ImportID: one.id, State: one.state, FilesAsTheyCame: same, Folders: folders,
		ChangedHereSince: changedSince, DeletedHereSince: deletedSince}
	if one.door {
		rows, err := api.store.DB().QueryContext(ctx, `SELECT l.target, l.size, l.sign, r.size, COALESCE(r.md5_checksum, ''), COALESCE(r.sha256_checksum, '')
			FROM import_listed l LEFT JOIN import_items i ON i.place = l.place AND i.origin = l.target LEFT JOIN revisions r ON r.id = i.revision_id
			WHERE l.place = ? AND l.import_id = ? AND l.folder = 0`, one.folderID, one.id)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		defer rows.Close()
		var listed, matched, hashed, differs int64
		different := []importDifferenceWire{}
		for rows.Next() {
			var at, sign, md5, sha256 string
			var size int64
			var here *int64
			if err := rows.Scan(&at, &size, &sign, &here, &md5, &sha256); err != nil {
				writeBackendError(response, err)
				return
			}
			listed++
			why := ""
			switch {
			case here == nil:
				why = "notHere"
			case size >= 0 && *here != size:
				why = "size"
			case !matches(sign, &content{md5: md5, sha256: sha256}):
				why = "hash"
			}
			if why == "" {
				matched++
				if strings.HasPrefix(sign, "md5:") || strings.HasPrefix(sign, "sha256:") {
					hashed++
				}
				continue
			}
			if differs++; len(different) < checkedShown {
				different = append(different, importDifferenceWire{Path: at, Why: why})
			}
		}
		answer.Listed, answer.Matching, answer.MatchingByHash, answer.Different, answer.Differences = &listed, &matched, &hashed, &differs, different
	}
	writeJSON(response, http.StatusOK, written(answer))
}
