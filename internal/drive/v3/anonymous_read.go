package v3

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/drive/store"
	"leafen.org/leafen/internal/servedfiles"
)

// What whoever has a link reads of an item with no sign-in (anonymous.go).

// readFile answers files.get: an item, or with alt=media its content.
func (api *API) readFile(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	item, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	if request.URL.Query().Get("alt") == "media" {
		api.readContent(response, request, person, item, role)
		return
	}
	resource, err := api.openResource(ctx, person, item, api.rolesOf(api.store.DB(), person))
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, fieldsOr(request, defaultFileFields), resource)
}

// readContent answers an item's bytes. The address opens by itself in any
// browser, so they go out to be saved and never run (servedfiles); a page
// reads them whole.
func (api *API) readContent(response http.ResponseWriter, request *http.Request, person member, item *file, role string) {
	if item.isFolder() || item.isShortcut() {
		writeForbidden(response, "fileNotDownloadable", "Only files with binary content can be downloaded.")
		return
	}
	if !mayTakeContent(item, role) {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return
	}
	var key string
	if err := api.store.DB().QueryRowContext(request.Context(), `SELECT blob FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&key); err != nil {
		writeError(response, http.StatusNotFound, "notFound", "The file's content is missing.")
		return
	}
	content, ok := api.openKey(response, request, key)
	if !ok {
		return
	}
	defer content.Close()
	api.read(person, item)
	if err := servedfiles.ServeByAddress(response, request, servedFile(item.Name, item.MimeType, item.Modified), true, content); err != nil {
		writeBackendError(response, err)
	}
}

// openResource is what an item's resource tells whoever asks with no
// sign-in, each field named here: what the item is, when it last changed and
// how large it is, its small picture, and its folder where that is open too.
// Whose it is and who changed it, who else has it, what it was before, its
// description, labels, properties and checksums, and the ID of the shared
// drive it is in are not told.
func (api *API) openResource(ctx context.Context, person member, item *file, held *roles) (*openFileWire, error) {
	resource := &openFileWire{Kind: "drive#file", ID: item.ID, Name: item.Name, MimeType: item.MimeType,
		ModifiedTime: item.Modified, WebViewLink: person.origin + pageOfItem(item),
		// Every other thing people may do with an item is said to be none of theirs.
		Capabilities: fileCapabilitiesWire{CanDownload: !item.isShortcut() && mayTakeContent(item, "reader"), CanListChildren: item.isFolder()}}
	if item.Parent.Valid {
		above, err := held.on(ctx, item.Parent.String)
		if err != nil {
			return nil, err
		}
		if above.role != "" {
			resource.Parents = []string{item.Parent.String}
		}
	}
	if item.isFolder() {
		resource.FolderColorRgb = "#8f8f8f"
		if item.Color.Valid {
			resource.FolderColorRgb = item.Color.String
		}
		return resource, nil
	}
	pictured := item
	if item.isShortcut() {
		target, _, _, err := api.pointedTo(ctx, person, item)
		if err != nil || target == nil {
			return resource, err
		}
		resource.ShortcutDetails = &shortcutDetailsWire{TargetID: target.ID, TargetMimeType: target.MimeType}
		pictured = target
	} else if item.Size.Valid {
		resource.Size = strconv.FormatInt(item.Size.Int64, 10)
	}
	shown := pictured.thumbnailShown(person, "reader")
	resource.HasThumbnail, resource.ThumbnailVersion, resource.ThumbnailLink = &shown.has, shown.version, shown.link
	resource.ImageMediaMetadata = shown.size
	return resource, nil
}

// inFolder is the one query a folder is listed by with no sign-in.
var inFolder = regexp.MustCompile(`^'([A-Za-z0-9_-]+)' in parents(?: and trashed ?= ?false)?$`)

// openOrder are the keys such a list may be ordered by, and openAsks what its
// request may say at all: another corpus, a drive to walk or a person's own
// times are a person's to ask for.
var (
	openOrder = []string{"folder", "name", latinName, "modifiedTime"}
	openAsks  = []string{"q", "fields", "orderBy", "pageSize", "pageToken", "supportsAllDrives", "includeItemsFromAllDrives"}
)

// readFolder answers files.list for what is in one folder that is open to
// anyone with the link.
func (api *API) readFolder(response http.ResponseWriter, request *http.Request, person member) {
	values := request.URL.Query()
	asked := inFolder.FindStringSubmatch(strings.TrimSpace(values.Get("q")))
	for name := range values {
		if !slices.Contains(openAsks, name) {
			asked = nil
		}
	}
	if asked == nil {
		writeUnsigned(response)
		return
	}
	size, ok := pageSizeOf(response, request, 100)
	if !ok {
		return
	}
	order, ok := parseOrder(values.Get("orderBy"), func() bool { return !store.LatinAfter(spokenBy(request)) })
	if !ok || slices.ContainsFunc(order, func(term orderTerm) bool { return !slices.Contains(openOrder, term.key) }) {
		writeInvalid(response, "Invalid Value")
		return
	}
	ctx := request.Context()
	folder, _, err := api.find(ctx, api.store.DB(), person, asked[1], "reader")
	if !api.answerFind(response, asked[1], err) {
		return
	}
	after, ok := openAnchor(values.Get("pageToken"), folder.ID, order)
	if !ok || after != nil && after.Place > 0 {
		writeInvalid(response, "Invalid Value")
		return
	}
	q, err := parseQuery("'"+folder.ID+"' in parents and trashed = false", person, nil, nil, nil, nil, nil, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	list, next, err := api.openIn(ctx, person, listing{q: q, order: order, size: size, after: after, folder: folder.ID})
	if err != nil {
		writeBackendError(response, err)
		return
	}
	answer := openFileListWire{Kind: "drive#fileList", Files: list, NextPageToken: next}
	writeFields(response, fieldsOr(request, "kind,incompleteSearch,nextPageToken,files("+defaultFileFields+")"), answer)
}

// openIn is a page of what is open in a folder, and the token of the next.
// What isn't open is passed over with nothing said of it, and a page of none
// that are open goes on to the next — as far as openReadMost of the folder's
// items read in all: there the page ends with what it found, none perhaps,
// and its token says more follows. The token stands at the last item read,
// told or not, sealed so that it tells nothing of it (sealAnchor).
func (api *API) openIn(ctx context.Context, person member, wanted listing) ([]*openFileWire, string, error) {
	db := api.store.DB()
	held := api.rolesOf(db, person)
	list := []*openFileWire{}
	for read := 0; ; {
		ids, err := api.listIDs(ctx, db, person, wanted)
		if err != nil {
			return nil, "", err
		}
		more := len(ids) > wanted.size
		if more {
			ids = ids[:wanted.size]
		}
		found, err := items(ctx, db, person, ids)
		if err != nil {
			return nil, "", err
		}
		for _, item := range found {
			role, err := held.of(ctx, item)
			if err != nil {
				return nil, "", err
			}
			if role == "" {
				continue
			}
			resource, err := api.openResource(ctx, person, item, held)
			if err != nil {
				return nil, "", err
			}
			list = append(list, resource)
		}
		if !more {
			return list, "", nil
		}
		if wanted.after, err = wanted.anchorAt(ctx, db, person, ids[len(ids)-1]); err != nil {
			return nil, "", err
		}
		if read += len(ids); len(list) > 0 || read >= openReadMost {
			return list, sealAnchor(wanted.folder, wanted.order, wanted.after), nil
		}
	}
}

// readCaptions answers the caption tracks a film's player shows: each one's
// language and title, and not who made it or from which file.
func (api *API) readCaptions(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.film(response, request, person, "reader")
	if !ok {
		return
	}
	chapters, reading, err := api.filmParts(request.Context(), item)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	rows, err := api.store.DB().QueryContext(request.Context(), `SELECT id, language, name FROM caption_tracks WHERE file_id = ? AND enabled = 1 ORDER BY created_time, id`, item.ID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer rows.Close()
	list := []captionWire{}
	for rows.Next() {
		var id, language, name string
		if err := rows.Scan(&id, &language, &name); err != nil {
			writeBackendError(response, err)
			return
		}
		list = append(list, captionWire{Kind: "drive#caption", ID: id, Language: language, Name: name, Enabled: true})
	}
	if err := rows.Err(); err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, fieldsOr(request, "*"), captionListWire{Kind: "drive#captionList", Captions: list, Chapters: chapters, Reading: reading})
}

// readCaption answers a track's words for a player, as WebVTT; what is kept
// of the track beside them is for those who sign in.
func (api *API) readCaption(response http.ResponseWriter, request *http.Request, person member) {
	if request.URL.Query().Get("alt") != "media" {
		writeUnsigned(response)
		return
	}
	item, ok := api.film(response, request, person, "reader")
	if !ok {
		return
	}
	id := request.PathValue("captionId")
	var content string
	err := api.store.DB().QueryRowContext(request.Context(), `SELECT content FROM caption_tracks WHERE id = ? AND file_id = ? AND enabled = 1`, id, item.ID).Scan(&content)
	if !captionFound(response, id, err) {
		return
	}
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: "captions.vtt", Type: "text/vtt; charset=utf-8"}, true, strings.NewReader(webVTT(content))); err != nil {
		writeBackendError(response, err)
	}
}
