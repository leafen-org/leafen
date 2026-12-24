package v3

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TakeoutPath answers a person's drive to download: what they own in My
// Drive, out of the trash, in its folders, each file's current content, under
// "Leafen Drive" (exportTops) — all of it, or only what is in the folders at
// My Drive's top they chose. Asked for (POST), it is one zip downloaded at
// once where it holds 2 GB or less, else parts of at most 2 GB, each
// downloaded on its own: an export is split so a download that breaks off is
// begun again for its part alone. Where the organization keeps its people from
// exporting (takeoutAllowed), neither the zip nor an address for it is given,
// nor one given before it did.
const TakeoutPath = "/drive/takeout/v1/archive"

// exportName is what an export's zips are called, and exportTops the folder
// everything in one stands in, in English and in Korean: an import of such a
// zip knows it by both (layoutOf), and brings what the folder holds without it.
const exportName = "leafen-drive"

var exportTops = [...]string{"Leafen Drive", "리펜 드라이브"}

// takeoutPartMost is what one part of an export holds at most: an export is
// split so each part is a download of a size to begin again. A file bigger
// than that is a part of its own.
var takeoutPartMost int64 = 2 << 30

// takeoutLife is how long a part's download address answers; the parts of an
// export are asked for again for as long as the export is kept (takeoutKept),
// each the files it had when the export was made.
const (
	takeoutLife = 10 * time.Minute
	takeoutKept = 7 * 24 * time.Hour
)

// takeoutAsk is what POST asks for: a new export of the folders named (none
// for all of My Drive), or another address for a part of one made before.
type takeoutAsk struct {
	Folders []string `json:"folders,omitempty"`
	Export  string   `json:"export,omitempty"`
	Part    int      `json:"part,omitempty"`
}

type takeoutPartWire struct {
	Size  int64 `json:"size"`
	Files int   `json:"files"`
}

// takeoutWire answers it: the export, an address that downloads the part
// asked for (the first of a new one) for ten minutes, and its parts.
type takeoutWire struct {
	Export      string            `json:"export"`
	Part        int               `json:"part"`
	DownloadURL string            `json:"downloadUrl"`
	ExpiresTime string            `json:"expiresTime"`
	Parts       []takeoutPartWire `json:"parts"`
}

// takeoutExport is an export made: whose, of which folders, when, and the
// files of each part as they were then. A person keeps their latest.
type takeoutExport struct {
	id, userID string
	folders    []string
	made       time.Time
	parts      [][]string
	sizes      []int64
}

var takeouts = struct {
	sync.Mutex
	byUser map[string]*takeoutExport
}{byUser: map[string]*takeoutExport{}}

// takeout answers a signed-in GET with all of the person's My Drive as one zip.
func (api *API) takeout(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	if !api.mayTakeOut(response, request, person) {
		return
	}
	entries, _, err := api.takeoutEntries(ctx, person, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	api.takeoutOut(ctx, response, person, entries, zipPaths(entries), exportName+"-"+archiveStamp()+".zip")
}

// takeoutOut answers the entries as an export's zip, telling the log.
func (api *API) takeoutOut(ctx context.Context, response http.ResponseWriter, person member, entries []*zipEntry, paths map[string]string, name string) {
	files := 0
	for _, entry := range entries {
		if entry.mimeType != FolderType && entry.mimeType != ShortcutType {
			files++
		}
	}
	api.saw(person, nil, eventTakeout, map[string]any{"files": files})
	top, missed := exportTops[0], "Files not exported.txt"
	if strings.HasPrefix(api.languageOf(ctx, person.UserID), "ko") {
		top, missed = exportTops[1], "내보내지 못한 파일.txt"
	}
	api.zipOutAt(ctx, response, entries, paths, name, top+"/", missed)
}

// takeoutEntries reads what an export holds — the person's own in My Drive,
// out of the trash — and each file's size; with folders named, only those at
// My Drive's top and what is in them.
func (api *API) takeoutEntries(ctx context.Context, person member, folders []string) ([]*zipEntry, map[string]int64, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT f.id, COALESCE(f.parent_id, ''), f.name, f.mime_type, COALESCE(r.blob, ''), f.modified_time,
		COALESCE(r.size, 0)
		FROM files f LEFT JOIN revisions r ON r.id = f.head_revision_id
		WHERE f.owner_id = ? AND f.drive_id IS NULL AND f.trashed = 0 AND f.id <> ?`, person.UserID, person.rootFolderID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var entries []*zipEntry
	sizes := map[string]int64{}
	for rows.Next() {
		entry, size := &zipEntry{}, int64(0)
		if err := rows.Scan(&entry.id, &entry.parent, &entry.name, &entry.mimeType, &entry.blob, &entry.modified, &size); err != nil {
			return nil, nil, err
		}
		entries, sizes[entry.id] = append(entries, entry), size
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(folders) == 0 {
		return entries, sizes, nil
	}
	chosen, byID := map[string]bool{}, make(map[string]*zipEntry, len(entries))
	for _, id := range folders {
		chosen[id] = true
	}
	for _, entry := range entries {
		byID[entry.id] = entry
	}
	inside := func(entry *zipEntry) bool {
		for depth := 0; entry != nil && depth <= maxDepth; depth++ {
			if chosen[entry.id] && entry.mimeType == FolderType && entry.parent == person.rootFolderID {
				return true
			}
			entry = byID[entry.parent]
		}
		return false
	}
	var kept []*zipEntry
	for _, entry := range entries {
		if inside(entry) {
			kept = append(kept, entry)
		}
	}
	return kept, sizes, nil
}

// takeoutParts cuts an export's files, in the order of their paths, into
// parts of at most takeoutPartMost.
func takeoutParts(entries []*zipEntry, sizes map[string]int64, paths map[string]string) ([][]string, []int64) {
	var files []*zipEntry
	for _, entry := range entries {
		if entry.mimeType != FolderType && entry.mimeType != ShortcutType {
			files = append(files, entry)
		}
	}
	sort.Slice(files, func(i, j int) bool { return paths[files[i].id] < paths[files[j].id] })
	parts, held := [][]string{nil}, []int64{0}
	for _, file := range files {
		at := len(parts) - 1
		if len(parts[at]) > 0 && held[at]+sizes[file.id] > takeoutPartMost {
			parts, held, at = append(parts, nil), append(held, 0), at+1
		}
		parts[at], held[at] = append(parts[at], file.id), held[at]+sizes[file.id]
	}
	return parts, held
}

// mayTakeOut answers for a person the organization keeps from exporting.
func (api *API) mayTakeOut(response http.ResponseWriter, request *http.Request, person member) bool {
	allowed, err := api.takeoutAllowed(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return false
	}
	if !allowed {
		writeForbidden(response, "domainPolicy", "The domain administrators don't let you export your data.")
	}
	return allowed
}

// takeoutKey signs the addresses an export downloads from; a new one each
// time the server starts.
var takeoutKey = func() []byte {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return key
}()

func takeoutSignature(userID string, until int64, export string, part int) string {
	mac := hmac.New(sha256.New, takeoutKey)
	fmt.Fprintf(mac, "takeout|%s|%d|%s|%d", userID, until, export, part)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// prepareTakeout makes the signed-in person an export, or finds the one they
// made, and gives an address to download a part of it from for ten minutes,
// which a browser opens with no sign-in of its own, so the archive goes
// straight to the person's disk.
func (api *API) prepareTakeout(response http.ResponseWriter, request *http.Request, person member) {
	var ask takeoutAsk
	if err := readJSON(request.Body, &ask); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if !api.mayTakeOut(response, request, person) {
		return
	}
	var export *takeoutExport
	if ask.Export != "" {
		takeouts.Lock()
		export = takeouts.byUser[person.UserID]
		takeouts.Unlock()
		if export == nil || export.id != ask.Export || time.Since(export.made) > takeoutKept {
			writeError(response, http.StatusNotFound, "notFound", "This export has lapsed; make a new one.")
			return
		}
	} else {
		entries, sizes, err := api.takeoutEntries(request.Context(), person, ask.Folders)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		id := make([]byte, 12)
		if _, err := rand.Read(id); err != nil {
			writeBackendError(response, err)
			return
		}
		export = &takeoutExport{id: base64.RawURLEncoding.EncodeToString(id), userID: person.UserID, folders: ask.Folders, made: time.Now()}
		export.parts, export.sizes = takeoutParts(entries, sizes, zipPaths(entries))
		takeouts.Lock()
		takeouts.byUser[person.UserID] = export
		takeouts.Unlock()
	}
	part := max(ask.Part, 1)
	if part > len(export.parts) {
		writeInvalid(response, "The export has no such part.")
		return
	}
	until := time.Now().Add(takeoutLife).Unix()
	key := strings.Join([]string{person.UserID, strconv.FormatInt(until, 10), export.id, strconv.Itoa(part),
		takeoutSignature(person.UserID, until, export.id, part)}, ".")
	answer := takeoutWire{Export: export.id, Part: part, DownloadURL: TakeoutPath + "/" + key, ExpiresTime: time.Unix(until, 0).UTC().Format(timeLayout)}
	for at, files := range export.parts {
		answer.Parts = append(answer.Parts, takeoutPartWire{Size: export.sizes[at], Files: len(files)})
	}
	writeJSON(response, http.StatusOK, answer)
}

// takeoutByKey answers a part's signed address: its files as they are now,
// with the folders their paths go through — the first part with every
// folder, so an empty one is kept too — at the paths the whole export gives
// them, so the parts unpacked together make one tree.
func (api *API) takeoutByKey(response http.ResponseWriter, request *http.Request) {
	fields := strings.Split(request.PathValue("key"), ".")
	if len(fields) != 5 {
		http.NotFound(response, request)
		return
	}
	until, err := strconv.ParseInt(fields[1], 10, 64)
	part, partErr := strconv.Atoi(fields[3])
	if err != nil || partErr != nil || time.Now().Unix() > until ||
		!hmac.Equal([]byte(takeoutSignature(fields[0], until, fields[2], part)), []byte(fields[4])) {
		writeError(response, http.StatusForbidden, "forbidden", "This download address has lapsed; ask for a new one.")
		return
	}
	ctx := request.Context()
	if api.checks.MayAct != nil {
		if may, err := api.checks.MayAct(ctx, fields[0]); err != nil || !may {
			writeError(response, http.StatusForbidden, "forbidden", "The user does not have access to the drive.")
			return
		}
	}
	takeouts.Lock()
	export := takeouts.byUser[fields[0]]
	takeouts.Unlock()
	if export == nil || export.id != fields[2] || part < 1 || part > len(export.parts) {
		writeError(response, http.StatusForbidden, "forbidden", "This download address has lapsed; ask for a new one.")
		return
	}
	person := member{}
	person.UserID = fields[0]
	if err := api.store.DB().QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, person.UserID).Scan(
		&person.organizationID, &person.rootFolderID); err != nil {
		http.NotFound(response, request)
		return
	}
	if !api.mayTakeOut(response, request, person) {
		return
	}
	entries, _, err := api.takeoutEntries(ctx, person, export.folders)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	api.takeoutOut(ctx, response, person, takeoutPartEntries(entries, export.parts[part-1], part == 1), zipPaths(entries), takeoutName(export, part))
}

// takeoutPartEntries is what a part holds of the export's entries now.
func takeoutPartEntries(entries []*zipEntry, files []string, allFolders bool) []*zipEntry {
	byID, wanted := make(map[string]*zipEntry, len(entries)), make(map[string]bool, len(files))
	for _, entry := range entries {
		byID[entry.id] = entry
	}
	for _, id := range files {
		for entry, depth := byID[id], 0; entry != nil && !wanted[entry.id] && depth <= maxDepth; entry, depth = byID[entry.parent], depth+1 {
			wanted[entry.id] = true
		}
	}
	var held []*zipEntry
	for _, entry := range entries {
		if wanted[entry.id] || allFolders && entry.mimeType == FolderType {
			held = append(held, entry)
		}
	}
	return held
}

// takeoutName names a part's zip: the export's time, and of more than one,
// which of them.
func takeoutName(export *takeoutExport, part int) string {
	stamp := export.made.UTC().Format("20060102T150405Z")
	if len(export.parts) == 1 {
		return exportName + "-" + stamp + ".zip"
	}
	return fmt.Sprintf("%s-%s-%03d.zip", exportName, stamp, part)
}
