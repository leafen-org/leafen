package app

import (
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/linkcard"
	"leafen.org/leafen/web"
)

// A page's own address (/pages/…, or /p/… before) previews as the page — its title, its first
// words and its cover — only while the page is published to the web, by its
// web link or a site, the same publishing that opens it to anyone
// (authorizePublicVisibilityPages: the organization lets its people publish,
// the page isn't in the trash or a teamspace that can't publish); any other
// page's address previews as the server (link_preview_card.go), its title and
// words never read for a reader signed in to nothing.

const linkPreviewPageCoverPath = "/link-preview/p/{pageId}/cover"

var (
	appDocumentPagePath = regexp.MustCompile(`^/p/([^/]{1,255})/?$`)
	compactPageID       = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

func registerLinkPreviewRoutes(event *core.ServeEvent) {
	event.Router.GET(linkPreviewCardPath, serveLinkPreviewCard)
	event.Router.GET(linkPreviewPageCoverPath, serveLinkPreviewPageCover)
	registerHomeScreenNameRoutes(event)
}

// appDocumentPath says whether a request for requestPath is for the app's
// own document, which the app's files fall back to: the root, or any address
// no file of the build answers, read as appDocumentAddress reads it.
func appDocumentPath(requestPath string) bool {
	name := strings.TrimPrefix(appDocumentAddress(requestPath), "/")
	if name == "" || name == "index.html" {
		return true
	}
	_, err := fs.Stat(web.Dist(), name)
	return err != nil
}

// appDocumentAddress is the address a request for the app's document is
// read as: with a slash at its end, the same address without it, as the app
// reads its own (web/src/lib/router.ts). An app's home screen icon starts at
// /apps/<slug>/, the scope its manifest keeps it in, so that address is
// served as itself rather than sent on to one outside the scope; and a link
// may be written so. Read as a file's name, such an address answered "not a
// valid name" rather than "no such file", and went out as the build's
// document unheaded (2026-12-12): an app's page naming Leafen's manifest,
// no home screen name and no link preview.
func appDocumentAddress(requestPath string) string {
	return path.Clean("/" + requestPath)
}

// serveAppDocument serves the app's document headed with its link preview:
// the published page its address names, or the server.
func serveAppDocument(event *core.RequestEvent) error {
	return serveAppDocumentAs(event, http.StatusOK)
}

// serveAppDocumentAs serves the app's document with status: 404 for an
// address no file is at, which the app then says it hasn't (web_build_files.go).
func serveAppDocumentAs(event *core.RequestEvent, status int) error {
	// A page named after its title goes to its own address first, a
	// browser by a redirect, another reader with that address's head
	// (page_address_title_form.go).
	address := appDocumentAddress(event.Request.URL.Path)
	redirected, previewPath, err := redirectPageAddressTitleForm(event, address)
	if redirected || err != nil {
		return err
	}
	index, err := fs.ReadFile(web.Dist(), "index.html")
	if err != nil {
		return err
	}
	document := string(index)
	naming := loadLinkPreviewNaming(event.App, event.Request)
	if origin, err := publicServerOrigin(event.Request); err == nil {
		if head, ok := publishedPageDocument(event, document, origin, previewPath); ok {
			document = head
		} else {
			document = appDocumentWithServerCard(document, origin, naming)
		}
	}
	// A home screen icon made from any of its pages goes by the server's name (home_screen_name.go).
	document = appDocumentWithHomeScreenName(document, naming, address)
	event.Response.Header().Set("Cache-Control", "no-cache")
	return event.HTML(status, document)
}

// linkPreviewPageID is the page an address names, in the form its record
// keeps (an address may write the id without its dashes).
func linkPreviewPageID(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if compactPageID.MatchString(raw) {
		return raw[0:8] + "-" + raw[8:12] + "-" + raw[12:16] + "-" + raw[16:20] + "-" + raw[20:]
	}
	return raw
}

// linkPreviewAddressPage is the page an address names for its preview, and
// the address it goes by: a page by its ID, its dashes left out or not, or a
// full-page database by its database's ID (its block's, its own or its
// public one), read as the page link route reads it (databaseAddressRecord)
// — a published full-page database at its own address previewed as the
// server (2026-11-23). A database in a page names no page of its own here.
func linkPreviewAddressPage(app core.App, raw string) (pageID, address string) {
	pageID = linkPreviewPageID(raw)
	// dropped read: a preview only; unread, the address previews as given
	if _, err := app.FindRecordById(pagesCollection, pageID); err == nil {
		return pageID, pageID
	}
	found, err := databaseAddressRecord(app, strings.TrimSpace(raw))
	if err != nil || found.PageID == "" {
		return pageID, pageID
	}
	// dropped read: a preview only; unread, the address previews as the page's
	if blockID, err := loadFullPageDatabaseBlock(app, found.PageID); err != nil || blockID != found.ID {
		return pageID, pageID
	}
	return found.PageID, found.ID
}

// publishedPageAuthorization reads the web link or site that publishes a
// page, the page itself or a page it is under. Every link that may publish
// it is read, the page's own first, before the ended ones are left out:
// eight read in no order and then the live ones kept, a page under nine
// links that had ended previewed as unpublished while a live one published
// it (2026-11-23). A page is under few links, one for each page above it
// published. A site stays up past the end of its page's web link.
func publishedPageAuthorization(app core.App, pageID string, now time.Time) (publicVisibilityAuthorization, error) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return publicVisibilityAuthorization{}, refusedUnlessStorage(errPublicVisibilityNotFound, err)
	}
	rows := []storedPublicShareAuthority{}
	err = app.DB().NewQuery(`
		SELECT [[link]].[[id]] AS [[link_id]], '' AS [[site_id]], [[link]].[[workspace_id]], [[link]].[[root_page_id]],
			[[link]].[[root_container_id]], [[link]].[[source_revision]],
			CASE WHEN [[site]].[[id]] IS NULL THEN [[link]].[[expires_at]] ELSE '' END AS [[expires_at]]
		FROM {{leafen_public_share_links}} [[link]]
		LEFT JOIN {{leafen_public_sites}} [[site]] ON [[site]].[[share_link_id]] = [[link]].[[id]] AND [[site]].[[published]] = 1
			AND [[site]].[[workspace_id]] = [[link]].[[workspace_id]] AND [[site]].[[root_page_id]] = [[link]].[[root_page_id]]
			AND [[site]].[[root_container_id]] = [[link]].[[root_container_id]]
		WHERE [[link]].[[workspace_id]] = {:workspaceId} AND [[link]].[[enabled]] = 1
			AND ([[link]].[[web_enabled]] = 1 OR [[site]].[[id]] IS NOT NULL)
			AND ([[link]].[[root_page_id]] = {:pageId} OR EXISTS (
				SELECT 1 FROM {{leafen_public_share_graph_memberships}} [[membership]]
				WHERE [[membership]].[[share_link_id]] = [[link]].[[id]] AND [[membership]].[[page_id]] = {:pageId}
					AND [[membership]].[[root_page_id]] = [[link]].[[root_page_id]]
					AND [[membership]].[[source_revision]] = [[link]].[[source_revision]] AND [[membership]].[[state]] = 'complete'
					AND ` + publicGraphMemberShownSQL("[[membership]]", "[[link]]") + `))
		ORDER BY [[link]].[[root_page_id]] = {:pageId} DESC, [[link]].[[id]]
	`).Bind(dbx.Params{"workspaceId": page.GetString("workspace"), "pageId": pageID}).All(&rows)
	if err != nil {
		return publicVisibilityAuthorization{}, err
	}
	for _, row := range rows {
		if publicVisibilityExpired(row.ExpiresAt, now) {
			continue
		}
		if authorization, err := authorizePublicVisibilityPages(app, row, []string{pageID}); err == nil || storageFailure(err) {
			return authorization, err
		}
	}
	return publicVisibilityAuthorization{}, errPublicVisibilityNotFound
}

// publishedPageDocument heads the app's document with the page the address
// at path names, when that page is published to the web.
func publishedPageDocument(event *core.RequestEvent, document, origin, path string) (string, bool) {
	match := appDocumentPagePath.FindStringSubmatch(path)
	if match == nil {
		return "", false
	}
	pageID, address := linkPreviewAddressPage(event.App, match[1])
	authorization, err := publishedPageAuthorization(event.App, pageID, time.Now().UTC())
	// dropped read: a preview only; unread, the page previews as unpublished
	if err != nil {
		return "", false
	}
	title, cover := publicPageHeadTitleAndCover(event.App, authorization, pageID)
	title = publicHeadTitleOrProduct(closedMentionsInTitle(title, requestTextLanguageIn(event.App, event.Request)))
	// With no cover, the server's card (publicPreviewDocumentHTML).
	return publicPreviewDocumentHTML(document, title, publicHeadDescription(event.App, authorization, pageID),
		origin, origin+pagesPagePath(url.PathEscape(address)), linkPreviewPageCoverURL(cover, origin, pageID)), true
}

// linkPreviewPageCoverURL is where a published page's preview finds its
// cover: a gallery picture or an address as it is, a picture kept here or a
// gradient by the page's own preview address, which reads its publishing.
func linkPreviewPageCoverURL(cover, origin, pageID string) string {
	cover = strings.TrimSpace(cover)
	_, managed := productFilePresentationID(cover)
	switch {
	case bundledGalleryCoverPaths[cover]:
		return origin + cover
	case managed || publicCoverGradientPattern.MatchString(cover):
		return origin + strings.Replace(linkPreviewPageCoverPath, "{pageId}", url.PathEscape(pageID), 1)
	}
	if parsed, err := url.Parse(cover); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
		return parsed.String()
	}
	return ""
}

// serveLinkPreviewPageCover serves a published page's cover for its
// preview: a picture kept here, as its public pages show it, or its
// gradient drawn; nothing for a page not published.
func serveLinkPreviewPageCover(event *core.RequestEvent) error {
	pageID := linkPreviewPageID(event.Request.PathValue("pageId"))
	now := time.Now().UTC()
	authorization, err := publishedPageAuthorization(event.App, pageID, now)
	if err != nil {
		return refusalUnlessStorage(err, func() error { return publicContentFileNotFound(event) })
	}
	_, cover := publicPageTitleAndCover(event.App, authorization, pageID)
	cover = strings.TrimSpace(cover)
	if fileID, managed := productFilePresentationID(cover); managed {
		visible, err := publicContentFileVisible(event.App, authorization, fileID, now)
		if err != nil || !visible {
			return publicContentFileNotFound(event)
		}
		return servePublicProductFile(event, authorization.Workspace, fileID, nil,
			[]string{dlpOutboundPublicSharing, dlpOutboundFileDownloads}, "public, max-age=300")
	}
	picture, ok := publicGradientCover(cover, publicCoverPreviewWidth, publicCoverPreviewHeight)
	if !ok {
		return publicContentFileNotFound(event)
	}
	encoded, err := linkcard.Encode(picture)
	if err != nil {
		return publicContentFileNotFound(event)
	}
	event.Response.Header().Set("Cache-Control", "public, max-age=300")
	return event.Blob(http.StatusOK, "image/png", encoded)
}
