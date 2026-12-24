package v3

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servedfiles"
	"leafen.org/leafen/internal/zipentry"
)

// A folder, or several items, as one zip to download: each folder with what is
// in it at any depth, out of the trash, that the person may see and take the
// content of. A browser asks for it first (files/archive, Leafen's) and is
// given an address to download from for ten minutes, so the archive goes
// straight to the person's disk as it is made, no copy of it kept on the
// server; what the person may take is asked again as it is made.

// ArchivePath is where archives are downloaded from, under the drive's own path.
const ArchivePath = "/drive/archive/"

const (
	archiveLife = 10 * time.Minute
	archiveMost = 1000 // items picked for one archive
)

// archiving holds the archives asked for, each by its address until it lapses.
type archiving struct {
	mutex sync.Mutex
	asked map[string]archiveAsked
	// walks are the turns of those asked for with no sign-in (anonymousWalks).
	walks chan struct{}
}

type archiveAsked struct {
	userID string
	// by is who asked for it and through what, for the log.
	by    account.Identity
	ids   []string
	until time.Time
	// apps says the request that asked for it shows apps' files (place.go).
	apps bool
}

// keep keeps an archive asked for until it lapses, letting go of those that
// have and, of those asked for with no sign-in, of the oldest past how many
// may wait; the caller holds the mutex.
func (held *archiving) keep(key string, asked archiveAsked, now time.Time) {
	if held.asked == nil {
		held.asked = map[string]archiveAsked{}
	}
	oldest, anonymous := "", 0
	for old, one := range held.asked {
		if now.After(one.until) {
			delete(held.asked, old)
		} else if one.userID == AnonymousID {
			if anonymous++; oldest == "" || one.until.Before(held.asked[oldest].until) {
				oldest = old
			}
		}
	}
	if asked.userID == AnonymousID && anonymous >= anonymousArchives {
		delete(held.asked, oldest)
	}
	held.asked[key] = asked
}

// zipEntry is an item as an archive holds it.
type zipEntry struct {
	id, parent, name, mimeType, blob, modified string
	// text is what is in it when it is no file's: a list made for the archive.
	text string
}

// prepareArchive answers POST files/archive, Leafen's: an address to
// download the items named (fileIds) from as one zip, how many files it
// holds, and how many it leaves out because the person may not download them.
func (api *API) prepareArchive(response http.ResponseWriter, request *http.Request, person member) {
	var wanted archiveRequestWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	most := archiveMost
	if person.anonymous() {
		most = anonymousPicked
	}
	if len(wanted.FileIDs) == 0 || len(wanted.FileIDs) > most {
		writeInvalid(response, fmt.Sprintf("fileIds names from one to %d items.", most))
		return
	}
	ctx := request.Context()
	entries, kept, err := api.archiveEntries(ctx, person, wanted.FileIDs)
	if err != nil {
		writeFailure(response, err)
		return
	}
	files := 0
	for _, entry := range entries {
		if entry.mimeType != FolderType {
			files++
		}
	}
	if files == 0 && kept > 0 {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download these files.")
		return
	}
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		writeBackendError(response, err)
		return
	}
	key, now := base64.RawURLEncoding.EncodeToString(bytes), time.Now()
	api.archives.mutex.Lock()
	api.archives.keep(key, archiveAsked{person.UserID, person.Identity, wanted.FileIDs, now.Add(archiveLife), person.apps != nil}, now)
	api.archives.mutex.Unlock()
	writeJSON(response, http.StatusOK, written(archiveWire{DownloadURL: ArchivePath + key, Files: files, LeftOut: kept,
		ExpiresTime: now.Add(archiveLife).UTC().Format(timeLayout)}))
}

// archiveByKey answers an archive's address.
func (api *API) archiveByKey(response http.ResponseWriter, request *http.Request) {
	api.archives.mutex.Lock()
	asked, found := api.archives.asked[request.PathValue("key")]
	api.archives.mutex.Unlock()
	if !found || time.Now().After(asked.until) {
		writeError(response, http.StatusForbidden, "forbidden", "This download address has lapsed; ask for a new one.")
		return
	}
	ctx := request.Context()
	person, ok := api.addressee(response, request, asked.userID)
	if !ok {
		return
	}
	if asked.apps {
		person.apps = &appDoor{}
	}
	entries, _, err := api.archiveEntries(ctx, person, asked.ids)
	if err != nil {
		writeFailure(response, err)
		return
	}
	person.Identity = asked.by
	for _, entry := range entries {
		if entry.mimeType != FolderType {
			api.saw(person, &file{ID: entry.id, Name: entry.name, MimeType: entry.mimeType}, eventDownload, nil)
			api.keepUp()
		}
	}
	// One folder's is named for it, any other pick's for the drive it came
	// from.
	name := "drive-download"
	if len(asked.ids) == 1 && len(entries) > 0 {
		name = safeName(entries[0].name)
	}
	missed := "Files not downloaded.txt"
	language := spokenBy(request)
	if !person.anonymous() {
		language = api.languageOf(ctx, person.UserID)
	}
	if strings.HasPrefix(language, "ko") {
		missed = "다운로드하지 못한 파일.txt"
	}
	api.zipOut(ctx, response, entries, name+"-"+archiveStamp()+"-1-001.zip", "", missed)
}

// archiveEntries are the items named and what is in them, folders before
// what they hold, that the person may take, and how many files they may see
// but not download.
func (api *API) archiveEntries(ctx context.Context, person member, ids []string) ([]*zipEntry, int, error) {
	if person.anonymous() {
		select {
		case api.archives.walks <- struct{}{}:
			defer func() { <-api.archives.walks }()
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}
	db := api.store.DB()
	held := api.rolesOf(db, person)
	for _, id := range ids {
		role, err := held.on(ctx, id)
		if err != nil {
			return nil, 0, err
		}
		if role.role == "" {
			return nil, 0, notFound(id)
		}
	}
	most := -1
	if person.anonymous() {
		most = anonymousArchiveMost
	}
	depths, err := archiveTree(ctx, db, ids, most)
	if err != nil {
		return nil, 0, err
	}
	placed, _ := json.Marshal(depths)
	rows, err := db.QueryContext(ctx, `SELECT f.id, COALESCE(f.parent_id, ''), f.name, f.mime_type, COALESCE(r.blob, ''), f.modified_time, f.owner_id, f.drive_id,
			f.inherited_permissions_disabled, f.copy_requires_writer_permission, f.download_restricted_for_writers,
			`+rulesOfDrive+`
		FROM json_each(?) t CROSS JOIN files f ON f.id = t.key
		LEFT JOIN revisions r ON r.id = f.head_revision_id ORDER BY t.value, f.name`, string(placed))
	if err != nil {
		return nil, 0, err
	}
	type found struct {
		zipEntry
		item file
	}
	var all []*found
	for rows.Next() {
		one := &found{}
		if err := rows.Scan(&one.id, &one.parent, &one.name, &one.mimeType, &one.blob, &one.modified, &one.item.Owner, &one.item.Drive,
			&one.item.InheritedOff, &one.item.CopyNeedsWriter, &one.item.WritersRestricted, &one.item.Rules); err != nil {
			rows.Close()
			return nil, 0, err
		}
		one.item.ID, one.item.MimeType = one.id, one.mimeType
		one.item.Parent.String, one.item.Parent.Valid = one.parent, one.parent != ""
		all = append(all, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var entries []*zipEntry
	kept := 0
	for _, one := range all {
		role, err := held.of(ctx, &one.item)
		if err != nil {
			return nil, 0, err
		}
		switch {
		case role == "" || one.item.isShortcut():
		case !one.item.isFolder() && !mayTakeContent(&one.item, role):
			kept++
		default:
			entries = append(entries, &one.zipEntry)
		}
	}
	return entries, kept, nil
}

// archiveTree is how deep each item named, and each in them, stands under
// the items named, read a level at a time; an item inside another named
// comes with it, not twice, as deep as it stands. With most past 0 it reads
// no more than one item past that many and refuses an archive of more (what
// one asked for with no sign-in holds, anonymousArchiveMost): each level is
// one read that stops there, however many items a folder holds.
func archiveTree(ctx context.Context, q querier, ids []string, most int) (map[string]int, error) {
	depths, level, read := map[string]int{}, slices.Compact(slices.Sorted(slices.Values(ids))), 0
	for depth := 0; len(level) > 0; depth++ {
		for _, id := range level {
			depths[id] = depth
		}
		if read += len(level); most > 0 && read > most {
			return nil, forbidden("archiveTooLarge", fmt.Sprintf("An archive asked for without logging in holds at most %d items.", most))
		}
		if depth == maxDepth {
			break
		}
		limit := -1
		if most > 0 {
			limit = most - read + 1
		}
		var err error
		if level, err = idsOf(ctx, q, `SELECT f.id FROM json_each(?) t CROSS JOIN files f INDEXED BY files_parent ON f.parent_id = t.value
			WHERE f.trashed = 0 LIMIT ?`, listed(level), limit); err != nil {
			return nil, err
		}
	}
	return depths, nil
}

func archiveStamp() string { return time.Now().UTC().Format("20060102T150405Z") }

// safeName is an item's name as a name in an archive or on a disk.
func safeName(name string) string {
	name = strings.NewReplacer("/", "_", "\\", "_").Replace(strings.TrimSpace(name))
	if name == "" || name == "." || name == ".." {
		return "_"
	}
	return name
}

// zipPaths are the entries' paths in their archive, by their IDs: each
// under its folder when that is an entry too, or at the top; names that meet
// in a folder take " (1)", " (2)".
func zipPaths(entries []*zipEntry) map[string]string {
	byID := make(map[string]*zipEntry, len(entries))
	for _, entry := range entries {
		byID[entry.id] = entry
	}
	paths, taken := map[string]string{}, map[string]bool{}
	var pathOf func(entry *zipEntry, depth int) string
	pathOf = func(entry *zipEntry, depth int) string {
		if known, ok := paths[entry.id]; ok {
			return known
		}
		folder := ""
		if parent, ok := byID[entry.parent]; ok && depth < maxDepth {
			folder = pathOf(parent, depth+1)
		}
		name := safeName(entry.name)
		candidate := path.Join(folder, name)
		for count := 1; taken[strings.ToLower(candidate)]; count++ {
			extension := path.Ext(name)
			candidate = path.Join(folder, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, extension), count, extension))
		}
		taken[strings.ToLower(candidate)] = true
		paths[entry.id] = candidate
		return candidate
	}
	for _, entry := range entries {
		pathOf(entry, 0)
	}
	return paths
}

// zipOut answers the entries as a zip under top, made as it is sent. What
// goes in is only what could be read whole: a file whose bytes can't all be
// found stays out and is named, with why, in a list the archive ends with
// (missedName); one whose bytes stop partway, once its entry has begun, cuts
// the download off, so it ends as a failed download rather than an archive
// that seems whole.
func (api *API) zipOut(ctx context.Context, response http.ResponseWriter, entries []*zipEntry, fileName, top, missedName string) {
	api.zipOutAt(ctx, response, entries, zipPaths(entries), fileName, top, missedName)
}

// zipOutAt is zipOut with the entries' paths given, as each part of an export
// takes them from the whole export.
func (api *API) zipOutAt(ctx context.Context, response http.ResponseWriter, entries []*zipEntry, paths map[string]string, fileName, top, missedName string) {
	response.Header().Set("Content-Type", "application/zip")
	response.Header().Set("Content-Disposition", servedfiles.Disposition("attachment", fileName))
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Header().Set("Cache-Control", "private, no-store")
	archive := zip.NewWriter(response)
	var missed []string
	for _, entry := range entries {
		if entry.mimeType == ShortcutType {
			continue
		}
		name := top + paths[entry.id]
		modified, _ := time.Parse(timeLayout, entry.modified)
		if entry.mimeType == FolderType {
			folder := zipentry.Folder(name + "/")
			folder.Modified = modified
			if _, err := archive.CreateHeader(folder); err != nil {
				return
			}
			continue
		}
		var reader io.ReadSeekCloser
		if entry.blob != "" {
			var err error
			if err = api.readable(ctx, entry.blob); err == nil {
				reader, err = api.openContent(ctx, entry.blob)
			}
			if err != nil {
				missed = append(missed, name+"\t"+err.Error())
				continue
			}
		}
		header := zipentry.File(name, zipMethod(entry.mimeType))
		header.Modified = modified
		writer, err := archive.CreateHeader(header)
		if err != nil {
			if reader != nil {
				reader.Close()
			}
			return
		}
		if entry.text != "" {
			if _, err := io.WriteString(writer, entry.text); err != nil {
				return
			}
		}
		if reader == nil {
			continue
		}
		read := &watchedReader{from: reader}
		_, err = io.Copy(writer, read)
		reader.Close()
		if read.err != nil {
			panic(http.ErrAbortHandler)
		}
		if err != nil {
			return
		}
	}
	if len(missed) > 0 {
		writer, err := zipentry.Create(archive, top+missedName)
		if err != nil {
			return
		}
		if _, err := io.WriteString(writer, strings.Join(missed, "\n")+"\n"); err != nil {
			return
		}
	}
	_ = archive.Close()
}

// zipMethod is how an entry is kept: a kind already compressed — pictures,
// films, sounds, archives and the office formats that are zips — as it is.
func zipMethod(mimeType string) uint16 {
	for _, packed := range []string{"image/jpeg", "image/png", "image/webp", "image/heic", "video/", "audio/mp", "audio/aac", "application/zip",
		"application/x-7z", "application/gzip", "application/x-rar", "application/vnd.openxmlformats-", "application/vnd.oasis.", "application/hwp+zip"} {
		if strings.HasPrefix(mimeType, packed) {
			return zip.Store
		}
	}
	return zip.Deflate
}

// watchedReader remembers a read that failed, which io.Copy doesn't tell
// apart from a write that did.
type watchedReader struct {
	from io.Reader
	err  error
}

func (reader *watchedReader) Read(buffer []byte) (int, error) {
	n, err := reader.from.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		reader.err = err
	}
	return n, err
}
