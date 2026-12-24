package v3

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"

	"leafen.org/leafen/internal/servedfiles"
)

// What an import left out, each with why: nothing is left out unsaid.

// failuresPage is how many lines of what an import left out one page holds.
const failuresPage = 200

// importFailures answers what an import left out, each with why, in the
// order it met them; alt=csv gives the whole list as a file.
func (api *API) importFailures(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("importId")
	ctx := request.Context()
	one, err := api.importOf(ctx, api.store.DB(), person, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	if request.URL.Query().Get("alt") == "csv" {
		api.failuresFile(response, request, one)
		return
	}
	after, _ := strconv.ParseInt(request.URL.Query().Get("pageToken"), 10, 64)
	lines, err := api.failuresAfter(ctx, id, after, failuresPage+1)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	answer := importFailureListWire{Kind: "drive#importFailureList", Failures: []importFailureWire{}}
	if len(lines) > failuresPage {
		lines = lines[:failuresPage]
		answer.NextPageToken = strconv.FormatInt(lines[failuresPage-1].Seq, 10)
	}
	for _, line := range lines {
		answer.Failures = append(answer.Failures, importFailureWire{Path: line.Path, Reason: line.Reason, Message: line.Message, Count: line.Count})
	}
	// Written field by field in the records' order, as it always was.
	writeJSON(response, http.StatusOK, answer)
}

// importFailure is a line of what an import left out: what, why, and how
// many files it stands for.
type importFailure struct {
	Seq     int64  `json:"-"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Count   int64  `json:"count"`
}

func (api *API) failuresAfter(ctx context.Context, id string, after int64, most int) ([]importFailure, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT seq, path, reason, message, count FROM import_failures
		WHERE import_id = ? AND seq > ? ORDER BY seq LIMIT ?`, id, after, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []importFailure
	for rows.Next() {
		var line importFailure
		if err := rows.Scan(&line.Seq, &line.Path, &line.Reason, &line.Message, &line.Count); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

// failuresFile answers the whole list as a CSV file, opened by a
// spreadsheet as it is: its mark says it is UTF-8, and a path that begins as
// a formula does is kept a text.
func (api *API) failuresFile(response http.ResponseWriter, request *http.Request, one *importRow) {
	response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	response.Header().Set("Content-Disposition", servedfiles.Disposition("attachment", "import-"+one.created[:10]+".csv"))
	_, _ = response.Write([]byte{0xEF, 0xBB, 0xBF})
	sheet := csv.NewWriter(response)
	_ = sheet.Write([]string{"path", "reason", "detail", "files"})
	for after := int64(0); ; {
		lines, err := api.failuresAfter(request.Context(), one.id, after, 1000)
		if err != nil || len(lines) == 0 {
			break
		}
		for _, line := range lines {
			_ = sheet.Write([]string{sheetText(line.Path), line.Reason, line.Message, strconv.FormatInt(line.Count, 10)})
			after = line.Seq
		}
	}
	sheet.Flush()
}

// importReasons say why an import stopped or left something out, by the
// code the screens have in the person's language.
var importReasons = map[string]string{
	"storageQuotaExceeded": "Storage is at its limit. Free up space, then continue the import.",
	"serverFull":           "The server is out of space. Continue the import after some is freed.",
	"backendError":         "The drive couldn't write it now.",
	"serverStopped":        "The server stopped again and again as it unpacked this ZIP: it may need more memory. Continue the import once it has it.",
	"accountEnded":         "The account may no longer use the drive.",
	"noAccess":             "You can no longer add to the folder it goes in.",
	"folderGone":           "The import's folder was put in the trash or deleted.",
	"archivesGone":         "The archives were let go of after a week. Import them again: only what is missing comes.",
	"notZip":               "It isn't a ZIP file, or it wasn't downloaded whole. Download it again and import it.",
	"unreadable":           "The archive holds it broken. Download the archive again and import it.",
	"encrypted":            "It is locked with a password in the archive.",
	"unsupported":          "The archive packs it in a way the drive can't unpack.",
	"deletedHere":          "It was deleted here after an earlier import, and stays so.",
	"changedHere":          "It was changed both here and at the source: yours stays as it is.",
	"openHere":             "Someone here has it open in an editor: it stays as it is. Import it again once they are done.",
	"otherProduct":         "It belongs to another product of the export, not to the drive.",
	"notWanted":            "The data migration's settings leave it out: its type, its size, or its time.",
	"tooDeep":              "Its folder is deeper than folders go here.",
	"refused":              "The drive couldn't take it.",
	"lapsed":               "Nothing came for a week.",
	"notSent":              "The list named it, but its content never came.",
	"unlike":               "What came isn't what the list said: its hash is another. Send it again.",
	"notShared":            "It couldn't be shared again.",
	"junk":                 "A file a system made for itself, left out.",
}

func importReason(code string) string {
	return importReasons[code]
}
