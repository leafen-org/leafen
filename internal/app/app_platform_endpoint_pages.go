//go:build !leafen_noapps

package app

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/outbound"
)

// An endpoint's pages: a public endpoint that declares "pages" may answer
// with one of its package's site/ files — a web app of its own, such as the
// Vault app's web vault, beside the API the endpoint serves. Leafen sends the
// file as it is in the package (as <name>.gz when the package keeps it
// compressed), never a body the worker made, under the policy every
// endpoint's pages have (outbound.PagePolicy): no origin (sandbox), so a page
// can't read Leafen's storage or cookies; scripts only from the endpoint's
// address; and a page's storage kept in memory, since a page with no origin
// has none. Requests such a page makes carry the origin "null", which the
// endpoint answers for, with credentials (outbound.PageCORS) — its sign-in
// is the app's own bearer token, never Leafen's.

// appEndpointServePage sends one of the package's site/ files as the
// worker named it.
func appEndpointServePage(event *core.RequestEvent, install storedAppInstall, endpoint appManifestEndpoint, name string, status int) error {
	clean := path.Clean("/" + name)[1:]
	if !endpoint.Pages || clean == "" || clean != name {
		return appEndpointPlain(event, http.StatusBadGateway, "The app's answer isn't one Leafen sends.")
	}
	full := appEndpointPagesFolder + clean
	compressed := true
	file, err := findAppPackageFile(event.App, install.PackageHash, full+".gz")
	if errors.Is(err, sql.ErrNoRows) {
		compressed = false
		file, err = findAppPackageFile(event.App, install.PackageHash, full)
	}
	if errors.Is(err, sql.ErrNoRows) {
		// Pages kept apart from the package come from their pack
		// (app_platform_page_packs.go).
		if pack, found := appPagePackFor(install.AppID, endpoint.Key); found {
			return appEndpointServePackPage(event, pack, clean, status)
		}
		return appEndpointPlain(event, http.StatusNotFound, "Not found.")
	}
	if err != nil {
		return appEndpointFailure(event, "Leafen couldn't read the app.", err)
	}
	html, accepts := appEndpointPageHeaders(event, clean)
	if compressed && !html && accepts {
		// Sent compressed as kept; the browser opens it.
		event.Response.Header().Set("Content-Encoding", "gzip")
		event.Response.Header().Add("Vary", "Accept-Encoding")
		return appEndpointSendPackageFile(event, file, status)
	}
	data := file.Data
	if !file.inRow() {
		if data, err = loadAppPackageFile(event.App, install.PackageHash, full+map[bool]string{true: ".gz"}[compressed]); err != nil {
			return appEndpointFailure(event, "Leafen couldn't read the app.", err)
		}
	}
	if compressed {
		reader, err := gzip.NewReader(bytes.NewReader(data))
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(reader, appPackageMaxFileBytes))
		}
		if err != nil {
			return appEndpointFailure(event, "Leafen couldn't read the app.", err)
		}
	}
	if html {
		data = outbound.PageWithShim(data)
	}
	event.Response.WriteHeader(status)
	if event.Request.Method == http.MethodHead {
		return nil
	}
	_, err = event.Response.Write(data)
	return err
}

// appEndpointPageHeaders sets a page's headers, and says whether it is a
// document and whether the browser takes it compressed.
func appEndpointPageHeaders(event *core.RequestEvent, name string) (bool, bool) {
	header := event.Response.Header()
	html := outbound.PageHeaders(header, name, false, appEndpointPageFolders(event.Request)...)
	if header.Get("Cache-Control") == "private, no-store" {
		header.Set("Cache-Control", "no-cache")
	}
	accepts := slices.ContainsFunc(strings.Split(event.Request.Header.Get("Accept-Encoding"), ","), func(part string) bool {
		return strings.TrimSpace(strings.SplitN(part, ";", 2)[0]) == "gzip"
	})
	return html, accepts
}

// appEndpointPageFolders are the endpoint's own address at each of the
// server's addresses, for its pages' policy (outbound.PagePolicy).
func appEndpointPageFolders(request *http.Request) []string {
	origins, _ := framingOrigins(request)
	folders := []string{}
	for _, origin := range origins {
		folder := appframe.FolderSource(origin, appEndpointAddressPrefix+request.PathValue("slug")+"/"+request.PathValue("key")+"/")
		if folder != "" {
			folders = append(folders, folder)
		}
	}
	return folders
}

// appEndpointWritePage sends a page held in memory, compressed or not.
func appEndpointWritePage(event *core.RequestEvent, name string, data []byte, compressed bool, status int) error {
	html, accepts := appEndpointPageHeaders(event, name)
	if compressed && (html || !accepts) {
		reader, err := gzip.NewReader(bytes.NewReader(data))
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(reader, appPackageMaxFileBytes))
		}
		if err != nil {
			return appEndpointFailure(event, "Leafen couldn't read the app.", err)
		}
		compressed = false
	}
	if compressed {
		event.Response.Header().Set("Content-Encoding", "gzip")
		event.Response.Header().Add("Vary", "Accept-Encoding")
	}
	if html {
		data = outbound.PageWithShim(data)
	}
	event.Response.WriteHeader(status)
	if event.Request.Method == http.MethodHead {
		return nil
	}
	_, err := event.Response.Write(data)
	return err
}

// appEndpointSendPackageFile sends a kept file's bytes as they are.
func appEndpointSendPackageFile(event *core.RequestEvent, file storedAppPackageFile, status int) error {
	if file.inRow() {
		event.Response.WriteHeader(status)
		if event.Request.Method == http.MethodHead {
			return nil
		}
		_, err := event.Response.Write(file.Data)
		return err
	}
	fsys, reader, err := openAppPackageFile(event.App, file)
	if err != nil {
		return appEndpointFailure(event, "Leafen couldn't read the app.", err)
	}
	defer fsys.Close()
	defer reader.Close()
	event.Response.WriteHeader(status)
	if event.Request.Method == http.MethodHead {
		return nil
	}
	_, err = io.Copy(event.Response, reader)
	return err
}

// appEndpointFailure answers an endpoint that failed on the server's side
// as appEndpointPlain does, through the rules of every failure's answer
// (answeredFailure): logged with its cause, and told busy — 503 with
// Retry-After, the shared busy words — when the database stayed busy, so an
// app or a sync tool waits and sends it again.
func appEndpointFailure(event *core.RequestEvent, message string, cause error) error {
	status, _, said := answeredFailure(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, message, cause,
		diagnosticSourcePosition(1))
	return appEndpointPlain(event, status, said)
}
