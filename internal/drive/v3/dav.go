package v3

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"strings"
	"time"

	"leafen.org/leafen/internal/servedfiles"
)

// The drive as a WebDAV disk, for Finder, Windows Explorer, rclone and the
// like: My Drive and the shared drives the person is a member of, each file
// its current content; writing a file saves a new version of it, deleting
// one puts it in the trash, as the drive's own screens do. Office apps save
// by renaming and deleting around the document; those saves land as the
// document's new version, so it keeps its ID, its history and its sharing.
// System files (macOS's ._ and .DS_Store, Windows' thumbnails) are taken and
// let go.
const DavRoot = "/drive/dav/"

var (
	myDriveNames = []string{"My Drive", "내 드라이브"}
	drivesNames  = []string{"Shared drives", "공유 드라이브"}
)

// davJunk are files systems make for themselves.
func davJunk(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(name, "._") || lower == ".ds_store" || lower == "thumbs.db" || lower == "desktop.ini" ||
		lower == ".trashes" || lower == ".spotlight-v100" || lower == ".fseventsd" || lower == ".temporaryitems" || lower == ".localized"
}

// davNode is what a path names: the top, My Drive's or the shared drives'
// top, or an item.
type davNode struct {
	kind   string // "top", "drives", "item"
	item   *file
	role   string
	name   string
	folder string // the folder an unmapped path's last name would go in
	within string // the folder the path shows the item in: My Drive for one of the person's own in a folder they don't see
}

func (node davNode) collection() bool {
	return node.kind != "item" || node.item.isFolder()
}

// davResolve finds what a path names; found is false for a path whose last
// name is unmapped in a folder that is there (node.folder says which).
func (api *API) davResolve(ctx context.Context, q querier, person member, segments []string) (davNode, bool, error) {
	if len(segments) == 0 {
		return davNode{kind: "top"}, true, nil
	}
	var at davNode
	rest := segments[1:]
	switch {
	case named(myDriveNames, segments[0]):
		item, role, err := api.find(ctx, q, person, person.rootFolderID, "reader")
		if err != nil {
			return davNode{}, false, err
		}
		at = davNode{kind: "item", item: item, role: role, name: segments[0]}
	case named(drivesNames, segments[0]):
		if len(rest) == 0 {
			return davNode{kind: "drives", name: segments[0]}, true, nil
		}
		drives, err := api.davDrives(ctx, q, person)
		if err != nil {
			return davNode{}, false, err
		}
		found := false
		for _, drive := range drives {
			if strings.EqualFold(drive.name, rest[0]) {
				at, found = davNode{kind: "item", item: drive.item, role: drive.role, name: drive.name}, true
				break
			}
		}
		if !found {
			return davNode{}, false, errNotFound
		}
		rest = rest[1:]
	default:
		return davNode{}, false, errNotFound
	}
	for index, name := range rest {
		if !at.item.isFolder() {
			return davNode{}, false, errNotFound
		}
		children, err := api.davChildrenNamed(ctx, q, person, at.item.ID, name)
		if err != nil {
			return davNode{}, false, err
		}
		found := false
		for _, child := range children {
			if strings.EqualFold(child.name, name) {
				at, found = davNode{kind: "item", item: child.item, role: child.role, name: child.name, within: at.item.ID}, true
				break
			}
		}
		if !found {
			if index == len(rest)-1 {
				return davNode{kind: "item", folder: at.item.ID, name: name, role: at.role}, false, nil
			}
			return davNode{}, false, errNotFound
		}
	}
	return at, true, nil
}

// davSegments are a path's names under DavRoot.
func davSegments(address string) []string {
	var segments []string
	for _, segment := range strings.Split(strings.TrimPrefix(address, DavRoot), "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	return segments
}

func davHref(segments []string, collection bool) string {
	escaped := make([]string, len(segments))
	for at, segment := range segments {
		escaped[at] = url.PathEscape(segment)
	}
	href := strings.TrimSuffix(DavRoot, "/")
	if len(escaped) > 0 {
		href += "/" + strings.Join(escaped, "/")
	}
	if collection {
		href += "/"
	}
	return href
}

func (api *API) serveDav(response http.ResponseWriter, request *http.Request, person member) {
	response.Header().Set("DAV", "1, 2")
	response.Header().Set("MS-Author-Via", "DAV")
	segments := davSegments(request.URL.Path)
	ctx := request.Context()
	if len(segments) > 0 && davJunk(segments[len(segments)-1]) {
		switch request.Method {
		case "PUT":
			_, _ = io.Copy(io.Discard, request.Body)
			response.WriteHeader(http.StatusCreated)
		case "DELETE", "UNLOCK", "PROPPATCH":
			response.WriteHeader(http.StatusNoContent)
		case "LOCK":
			api.davLock(response, request, segments)
		default:
			http.Error(response, "Not found.", http.StatusNotFound)
		}
		return
	}
	switch request.Method {
	case http.MethodOptions:
		response.Header().Set("Allow", "OPTIONS, PROPFIND, PROPPATCH, GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, LOCK, UNLOCK")
		response.WriteHeader(http.StatusOK)
	case "PROPFIND":
		api.davPropfind(ctx, response, request, person, segments)
	case "PROPPATCH":
		api.davProppatch(response, request, segments)
	case http.MethodGet, http.MethodHead:
		api.davGet(ctx, response, request, person, segments)
	case http.MethodPut:
		api.davPut(ctx, response, request, person, segments)
	case "MKCOL":
		api.davMkcol(ctx, response, request, person, segments)
	case http.MethodDelete:
		api.davDelete(ctx, response, person, segments)
	case "MOVE", "COPY":
		api.davMoveOrCopy(ctx, response, request, person, segments, request.Method == "COPY")
	case "LOCK":
		api.davLock(response, request, segments)
	case "UNLOCK":
		response.WriteHeader(http.StatusNoContent)
	default:
		response.Header().Set("Allow", "OPTIONS, PROPFIND, PROPPATCH, GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, LOCK, UNLOCK")
		http.Error(response, "Method not allowed.", http.StatusMethodNotAllowed)
	}
}

// davFail answers what went wrong as a WebDAV client reads it.
// errCopyRestricted is a file only its writers may copy, for someone who may only read it.
var errCopyRestricted = forbidden("cannotDownloadFile", "The user doesn't have permission to download or copy this file.")

func davFail(response http.ResponseWriter, err error) {
	var refused *apiError
	switch {
	case errors.Is(err, errNotFound):
		http.Error(response, "Not found.", http.StatusNotFound)
	case errors.Is(err, errInsufficient):
		http.Error(response, "Forbidden.", http.StatusForbidden)
	case errors.As(err, &refused):
		status := refused.status
		if refused.reason == "storageQuotaExceeded" {
			status = http.StatusInsufficientStorage
		}
		http.Error(response, refused.message, status)
	default:
		noteFailure(err)
		http.Error(response, "The drive couldn't do that now.", http.StatusInternalServerError)
	}
}

type davEntry struct {
	segments   []string
	name       string
	collection bool
	item       *file
}

func (api *API) davPropfind(ctx context.Context, response http.ResponseWriter, request *http.Request, person member, segments []string) {
	_, _ = io.Copy(io.Discard, io.LimitReader(request.Body, 1<<16))
	db := api.store.DB()
	node, found, err := api.davResolve(ctx, db, person, segments)
	if err == nil && !found {
		err = errNotFound
	}
	if err != nil {
		davFail(response, err)
		return
	}
	entries := []davEntry{{segments: segments, name: node.name, collection: node.collection(), item: node.item}}
	if request.Header.Get("Depth") != "0" && node.collection() {
		var children []davChild
		switch node.kind {
		case "top":
			language := api.languageOf(ctx, person.UserID)
			mine, drives := myDriveNames[0], drivesNames[0]
			if strings.HasPrefix(language, "ko") {
				mine, drives = myDriveNames[1], drivesNames[1]
			}
			entries = append(entries, davEntry{segments: []string{mine}, name: mine, collection: true},
				davEntry{segments: []string{drives}, name: drives, collection: true})
		case "drives":
			children, err = api.davDrives(ctx, db, person)
		default:
			children, err = api.davChildren(ctx, db, person, node.item.ID)
		}
		if err != nil {
			davFail(response, err)
			return
		}
		for _, child := range children {
			entries = append(entries, davEntry{segments: append(append([]string{}, segments...), child.name), name: child.name,
				collection: child.item.isFolder(), item: child.item})
		}
	}
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<D:multistatus xmlns:D="DAV:">`)
	for _, entry := range entries {
		out.WriteString(`<D:response><D:href>` + xmlEscape(davHref(entry.segments, entry.collection)) + `</D:href><D:propstat><D:prop>`)
		out.WriteString(`<D:displayname>` + xmlEscape(entry.name) + `</D:displayname>`)
		if entry.collection {
			out.WriteString(`<D:resourcetype><D:collection/></D:resourcetype>`)
		} else {
			out.WriteString(`<D:resourcetype/>`)
		}
		if item := entry.item; item != nil {
			modified, _ := time.Parse(timeLayout, item.Modified)
			created, _ := time.Parse(timeLayout, item.Created)
			out.WriteString(`<D:getlastmodified>` + modified.UTC().Format(http.TimeFormat) + `</D:getlastmodified>`)
			out.WriteString(`<D:creationdate>` + created.UTC().Format(time.RFC3339) + `</D:creationdate>`)
			out.WriteString(`<D:getetag>` + xmlEscape(davTag(item)) + `</D:getetag>`)
			if !entry.collection {
				size := int64(0)
				if item.Size.Valid {
					size = item.Size.Int64
				}
				out.WriteString(fmt.Sprintf(`<D:getcontentlength>%d</D:getcontentlength>`, size))
				out.WriteString(`<D:getcontenttype>` + xmlEscape(item.MimeType) + `</D:getcontenttype>`)
			}
		}
		out.WriteString(`<D:supportedlock><D:lockentry><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockentry></D:supportedlock>`)
		out.WriteString(`</D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`)
	}
	out.WriteString(`</D:multistatus>`)
	response.Header().Set("Content-Type", "application/xml; charset=utf-8")
	response.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(response, out.String())
}

func xmlEscape(text string) string {
	var escaped strings.Builder
	_ = xml.EscapeText(&escaped, []byte(text))
	return escaped.String()
}

// davProppatch takes the properties a client sets — Windows' file times —
// and answers each as set, as the drive keeps its own times.
func (api *API) davProppatch(response http.ResponseWriter, request *http.Request, segments []string) {
	decoder := xml.NewDecoder(io.LimitReader(request.Body, 1<<16))
	var names []xml.Name
	depth, inProp := 0, false
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			depth++
			if inProp && depth == 4 {
				names = append(names, element.Name)
			}
			if element.Name.Local == "prop" {
				inProp = true
			}
		case xml.EndElement:
			if element.Name.Local == "prop" {
				inProp = false
			}
			depth--
		}
	}
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<D:multistatus xmlns:D="DAV:"><D:response><D:href>` +
		xmlEscape(davHref(segments, false)) + `</D:href><D:propstat><D:prop>`)
	for _, name := range names {
		out.WriteString(`<x:` + name.Local + ` xmlns:x="` + xmlEscape(name.Space) + `"/>`)
	}
	out.WriteString(`</D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`)
	response.Header().Set("Content-Type", "application/xml; charset=utf-8")
	response.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(response, out.String())
}

func (api *API) davGet(ctx context.Context, response http.ResponseWriter, request *http.Request, person member, segments []string) {
	db := api.store.DB()
	node, found, err := api.davResolve(ctx, db, person, segments)
	if err == nil && !found {
		err = errNotFound
	}
	if err != nil {
		davFail(response, err)
		return
	}
	if node.collection() {
		response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(response, "Leafen Drive\n")
		return
	}
	if !mayTakeContent(node.item, node.role) {
		davFail(response, errCopyRestricted)
		return
	}
	api.read(person, node.item)
	served := servedFile(node.name, node.item.MimeType, node.item.Modified)
	response.Header().Set("ETag", davTag(node.item))
	if !node.item.HeadRevision.Valid {
		servedfiles.ServeSignedIn(response, request, served, strings.NewReader(""))
		return
	}
	var blob string
	if err := db.QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, node.item.HeadRevision.String).Scan(&blob); err != nil {
		davFail(response, err)
		return
	}
	reader, err := api.openContent(ctx, blob)
	if err != nil {
		davFail(response, err)
		return
	}
	defer reader.Close()
	servedfiles.ServeSignedIn(response, request, served, reader)
}

// davTag is the tag a program keeps a file's content under: another once the
// content is, and the same while only what surrounds it changes — a star, a
// comment. A folder's is its version.
func davTag(item *file) string {
	if item.SHA256.Valid && len(item.SHA256.String) > 24 {
		return `"` + item.ID + "-" + item.SHA256.String[:24] + `"`
	}
	return fmt.Sprintf(`"%s-%d"`, item.ID, item.Version)
}
