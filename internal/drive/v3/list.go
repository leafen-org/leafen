package v3

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/drive/store"
)

// latinName is the order by name of a reader whose language puts Latin
// letters before others (store.NameKey); the API has no such key.
const latinName = "name latin"

// defaultFileFields are the fields of a file the Drive API answers when none
// are asked for.
const defaultFileFields = "kind,id,name,mimeType"

// orderKeys are files.list's orderBy keys as SQL on files f and the
// person's state s.
var orderKeys = map[string]string{
	// A shortcut to a folder goes with the folders.
	"folder":           "CASE WHEN " + amongFolders + " THEN 0 ELSE 1 END",
	"modifiedTime":     "f.modified_time",
	"modifiedByMeTime": "s.modified_by_me_time",
	"viewedByMeTime":   "s.viewed_by_me_time",
	"sharedWithMeTime": "s.shared_with_me_time",
	"createdTime":      "f.created_time",
	"name":             "f.name_key",
	latinName:          store.LatinFirst,
	"quotaBytesUsed":   "COALESCE(f.size, 0) + f.kept_bytes",
	"starred":          "COALESCE(s.starred, 0)",
	"recency": "MAX(f.modified_time, COALESCE(s.modified_by_me_time, ''), COALESCE(s.viewed_by_me_time, ''), " +
		"COALESCE(s.shared_with_me_time, ''))",
	// Leafen's: when an item went in the trash, which the trash goes by.
	"trashedTime": "f.trashed_time",
	// Leafen's: when the person last opened or changed an item, which
	// Recent goes by (the API's recency counts others' changes too).
	"usedByMeTime": "MAX(COALESCE(s.viewed_by_me_time, ''), COALESCE(s.modified_by_me_time, ''))",
}

// pageSizeOf reads pageSize, size when none is given.
func pageSizeOf(response http.ResponseWriter, request *http.Request, size int) (int, bool) {
	if text := request.URL.Query().Get("pageSize"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || parsed > 1000 {
			writeInvalid(response, "Invalid value for pageSize.")
			return 0, false
		}
		size = parsed
	}
	return size, true
}

// pageOf reads pageSize and a pageToken that is how many were given before,
// for the short lists that count (versions, approvals, shared drives).
func pageOf(response http.ResponseWriter, request *http.Request, size int) (int, int, bool) {
	size, ok := pageSizeOf(response, request, size)
	if !ok {
		return 0, 0, false
	}
	offset := 0
	if token := request.URL.Query().Get("pageToken"); token != "" {
		parsed, err := strconv.Atoi(token)
		if err != nil || parsed < 0 {
			writeInvalid(response, "Invalid Value")
			return 0, 0, false
		}
		offset = parsed
	}
	return size, offset, true
}

// pageFrom is the part of a list from offset on, size at most, and the token
// the next starts from, "" at the end.
func pageFrom[T any](all []T, size, offset int) ([]T, string) {
	all = all[min(offset, len(all)):]
	if len(all) <= size {
		return all, ""
	}
	return all[:size], strconv.Itoa(offset + size)
}

// listFiles answers files.list: the items q selects that the person may
// see — when q lists a folder they may see, all its items — in orderBy's
// order, a page at a time.
func (api *API) listFiles(response http.ResponseWriter, request *http.Request, person member) {
	values := request.URL.Query()
	size, ok := pageSizeOf(response, request, 100)
	if !ok {
		return
	}
	if spaces := values.Get("spaces"); spaces != "" && spaces != "drive" {
		writeInvalid(response, "Invalid Value")
		return
	}
	switch values.Get("corpora") {
	case "", "user", "allDrives", "domain", "drive", appsCorpus:
	default:
		writeInvalid(response, "Invalid Value")
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	// What the query asks the drive for may fail: that is the drive's failure,
	// not a query written wrong.
	var failed error
	asked := api.placeAsk(db, person, values)
	findText := api.findText(ctx, person, asked)
	var searched []string
	q, err := parseQuery(values.Get("q"), person, func(text string, in within) (ids []string, more bool, err error) {
		searched = append(searched, text)
		ids, more, err = findText(text, in)
		failed = errors.Join(failed, err)
		return ids, more, err
	}, func(address string) (id string, err error) {
		id, err = api.seenAs(ctx, person, address)
		failed = errors.Join(failed, err)
		return id, err
	}, func(folder string) ([]string, error) {
		if folder != person.rootFolderID || person.run != nil {
			loose, err := api.looseInPlace(ctx, db, person, folder)
			failed = errors.Join(failed, err)
			return loose, err
		}
		groups, err := api.groupsOf(ctx, db, person)
		if err != nil {
			return nil, err
		}
		open, err := idsOf(ctx, db, openFolders, person.UserID, groups, Now())
		if err == nil {
			open, err = api.looseOf(ctx, db, person, open)
		}
		failed = errors.Join(failed, err)
		return open, err
	}, func() (string, error) {
		who, err := api.labelWho(ctx, person)
		if err != nil {
			failed = errors.Join(failed, err)
			return "", err
		}
		return who[1].(string), nil
	}, func() (string, error) {
		guests, err := api.guestsHere(ctx, db)
		failed = errors.Join(failed, err)
		return guests, err
	}, func() (groups, domains string, err error) {
		if groups, err = api.groupsOf(ctx, db, person); err == nil {
			domains, err = api.domainsOf(ctx, person)
		}
		failed = errors.Join(failed, err)
		return groups, domains, err
	})
	if failed != nil {
		writeFailure(response, failed)
		return
	}
	if errors.Is(err, errQueryTooComplex) {
		writeError(response, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	if err != nil {
		writeError(response, http.StatusBadRequest, "invalid", "Invalid Value")
		return
	}
	if len(searched) > 0 && values.Get("pageToken") == "" && person.run == nil {
		api.saw(person, nil, eventSearch, map[string]any{"search_query": strings.Join(searched, " ")})
	}
	order, ok := parseOrder(values.Get("orderBy"), func() bool { return !api.latinAfter(request.Context(), person) })
	if !ok {
		writeInvalid(response, "Invalid Value")
		return
	}
	// A search with no order asked lists the best match first.
	ranked := q.facts.found != "" && strings.TrimSpace(values.Get("orderBy")) == ""
	after, ok := anchorOf(values.Get("pageToken"), len(order))
	if !ok || after != nil && ranked != (after.Place > 0) {
		writeInvalid(response, "Invalid Value")
		return
	}
	wanted := listing{q: q, order: order, size: size, after: after}
	folder := q.parent
	if folder == "" {
		folder = q.facts.under
	}
	if wanted.places, err = asked.of(ctx, folder); err != nil {
		writeBackendError(response, err)
		return
	}
	if len(wanted.places) == 0 {
		// Every other list is of the person's own drive, which holds no app's file.
		person.apps = nil
	}
	if q.parent != "" {
		// A folder the person may see shows all it holds.
		_, _, err := api.find(ctx, db, person, q.parent, "reader")
		switch {
		case err == nil:
			wanted.folder = q.parent
		case !errors.Is(err, errNotFound) && !errors.Is(err, errInsufficient):
			writeBackendError(response, err)
			return
		}
	}
	// Shared drives' items come only to a caller that asks for them, as in
	// Google's API: includeItemsFromAllDrives, or the drive or allDrives
	// corpora; the drive corpus is one shared drive's items.
	switch corpora := values.Get("corpora"); {
	case len(wanted.places) > 0:
		// A list of apps' places is of what shows of them.
		shows, args, err := api.visibleInPlaces(ctx, db, person, wanted.places)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		wanted.q.sql, wanted.q.args = "("+q.sql+") AND "+shows, append(slices.Clone(q.args), args...)
	case corpora == appsCorpus:
		writeFields(response, "*", fileListWire{Kind: "drive#fileList", Files: []*fileWire{}})
		return
	case corpora == "drive":
		wanted.drive = values.Get("driveId")
		if wanted.drive == "" || values.Get("includeItemsFromAllDrives") != "true" {
			writeInvalid(response, "The driveId parameter must be specified if and only if corpora is set to drive.")
			return
		}
	case corpora != "allDrives" && values.Get("includeItemsFromAllDrives") != "true":
		wanted.mine = true
	}
	var ids []string
	start := 0
	if ranked {
		ids, start, err = api.listFound(ctx, db, person, wanted)
	} else {
		ids, err = api.listIDs(ctx, db, person, wanted)
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if q.suggested && !q.incomplete {
		if q.incomplete, err = api.suggestionsBehind(ctx, db, person, wanted); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	answer := fileListWire{Kind: "drive#fileList", IncompleteSearch: q.incomplete}
	if len(ids) > size {
		ids = ids[:size]
		next := &anchor{ID: ids[size-1], Place: start + size}
		if !ranked {
			if next, err = wanted.anchorAt(ctx, db, person, ids[size-1]); err != nil {
				writeBackendError(response, err)
				return
			}
		}
		answer.NextPageToken = next.token()
	}
	found, err := items(ctx, db, person, ids)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	list, listed := make([]*fileWire, 0, len(found)), make([]*file, 0, len(found))
	held := api.rolesOf(db, person)
	for _, item := range found {
		role, err := held.of(ctx, item)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		if role == "" {
			// A limited folder shows its name in the folder it is in, and in
			// no other list: a search and the rest find what opens.
			if wanted.folder == "" {
				continue
			}
			named, err := api.namedOnly(ctx, held, item)
			if err != nil {
				writeBackendError(response, err)
				return
			}
			if !named {
				continue
			}
		}
		resource, err := api.resourceOf(ctx, person, item, role, held)
		if err == nil {
			err = api.fromOutside(ctx, person, item, resource)
		}
		if err != nil {
			writeBackendError(response, err)
			return
		}
		list, listed = append(list, resource), append(listed, item)
	}
	if err := api.addLabels(ctx, person, values.Get("includeLabels"), list); err != nil {
		writeBackendError(response, err)
		return
	}
	answer.Files = list
	fields := values.Get("fields")
	if fields == "" {
		fields = "kind,incompleteSearch,nextPageToken,files(" + defaultFileFields + ")"
	}
	if err := api.addAccess(ctx, person, fields, "files", listed, list); err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, fields, answer)
}

// getFile answers files.get: an item's resource, or with alt=media its
// content.
func (api *API) getFile(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	item, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	media := request.URL.Query().Get("alt") == "media"
	// An app's file it didn't give them says so itself (appDecides).
	unseen := errors.Is(err, errNotFound) && !media && !errors.As(err, new(appDecides))
	if unseen {
		// A limited folder in one they see answers with its name.
		item, err = api.loadNamed(ctx, api.store.DB(), person, id)
	}
	if unseen && errors.Is(err, errNotFound) && api.goneFor(ctx, person, id) {
		writeGone(response, id)
		return
	}
	if !api.answerFind(response, id, err) {
		return
	}
	if media {
		if !item.isFolder() && !item.isShortcut() && mayTakeContent(item, role) {
			api.read(person, item)
		}
		api.serveContent(response, request, item, role)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = defaultFileFields
	}
	resource, err := api.resourceOf(ctx, person, item, role, nil)
	if err == nil {
		err = api.fromOutside(ctx, person, item, resource)
	}
	if err == nil {
		err = api.beside(ctx, api.store.DB(), person, item, role, fields, resource)
	}
	if err == nil {
		err = api.addLabels(ctx, person, request.URL.Query().Get("includeLabels"), []*fileWire{resource})
	}
	if err == nil {
		err = api.addAccess(ctx, person, fields, "", []*file{item}, []*fileWire{resource})
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, fields, resource)
}

// answerFind answers find's refusals, saying whether the method goes on.
func (api *API) answerFind(response http.ResponseWriter, id string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.As(err, new(appDecides)):
		decides := appDecides{}
		errors.As(err, &decides)
		decides.write(response, id)
	case errors.Is(err, errNotFound):
		writeNotFound(response, id)
	case errors.Is(err, errAppManages):
		writeAppManages(response)
	case errors.Is(err, errInsufficient):
		writeForbidden(response, "insufficientFilePermissions",
			"The user does not have sufficient permissions for this file.")
	default:
		writeBackendError(response, err)
	}
	return false
}

// answerRefused answers a call on the item id names that was refused or
// failed, saying whether the method goes on.
func (api *API) answerRefused(response http.ResponseWriter, id string, err error) bool {
	if err == nil || errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
		return api.answerFind(response, id, err)
	}
	writeFailure(response, err)
	return false
}

// generateIDs answers files.generateIds: IDs a client may give items it
// creates.
func (api *API) generateIDs(response http.ResponseWriter, request *http.Request, _ member) {
	values := request.URL.Query()
	count := 10
	if text := values.Get("count"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || parsed > 1000 {
			writeInvalid(response, "Invalid value for count.")
			return
		}
		count = parsed
	}
	space := values.Get("space")
	if space == "" {
		space = "drive"
	}
	if kind := values.Get("type"); space != "drive" || kind != "" && kind != "files" && kind != "shortcuts" {
		writeInvalid(response, "Invalid Value")
		return
	}
	ids := make([]string, count)
	for i := range ids {
		ids[i] = NewID()
	}
	fields := values.Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, generatedIDsWire{Kind: "drive#generatedIds", Space: space, IDs: ids})
}
