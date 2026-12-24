package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A published page draws a linked PDF's pages for a visitor too, as the app
// does for a signed-in reader (url_metadata_pdf.go). The visitor names no
// address: only a block of a page the share link, site or view link shows is
// read, and the server reads the address that block itself holds, so a
// published link makes the server fetch nothing else.

const publicContentLinkedPdfPath = "/public-content/{source}/{key}/blocks/{blockId}/linked-pdf"

func servePublicLinkedPdf(event *core.RequestEvent) error {
	source := event.Request.PathValue("source")
	authorization, address, err := publicLinkedPdfOf(event.App, source,
		strings.TrimSpace(event.Request.PathValue("key")), strings.TrimSpace(event.Request.PathValue("blockId")), time.Now().UTC())
	if errors.Is(err, errPublicVisibilityNotFound) || errors.Is(err, errPublicContentNotFound) || errors.Is(err, errPublicContentInvalid) {
		return publicContentFileNotFound(event)
	}
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodePublicContentFailed,
			"Couldn't load the public page.", "public_content.linked_pdf", "authorize", errorCodePublicContentFailed, err)
	}
	// The rules that keep a published page's uploaded files in keep its linked
	// PDFs in too (authorizePublicContentFile).
	workspace := authorization.Workspace
	if workspace == nil || workspace.GetString("deletion_job_id") != "" || workspace.GetString("organization") == "" {
		return publicContentFileNotFound(event)
	}
	for _, action := range publicContentFileActions(source) {
		if err := enforceOrganizationDLPOutbound(event.App, workspace.GetString("organization"), action); err != nil {
			return publicContentFileNotFound(event)
		}
	}
	release, refused, admitted := admitVisitorFetch(event)
	if !admitted {
		return refused
	}
	defer release()
	return writeLinkedPdf(event, address)
}

// publicLinkedPdfOf finds the linked PDF a block draws for the visitor of a
// share link, site or view link, and what authorizes it.
func publicLinkedPdfOf(app core.App, source, key, blockID string, now time.Time) (publicVisibilityAuthorization, string, error) {
	authorization := publicVisibilityAuthorization{}
	if key == "" || len(key) > maxPublicContentTokenCharacters || blockID == "" || len(blockID) > maxGraphBlockIdentifierLength {
		return authorization, "", errPublicVisibilityNotFound
	}
	block := struct {
		PageID  string `db:"page_id"`
		Owner   string `db:"owner"`
		Type    string `db:"type"`
		Content string `db:"content"`
	}{}
	err := app.DB().NewQuery(`SELECT [[page_id]], [[owner]], [[type]], [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}
		AND ` + blockStandsSQL("")).
		Bind(dbx.Params{"id": blockID}).One(&block)
	if errors.Is(err, sql.ErrNoRows) {
		return authorization, "", errPublicVisibilityNotFound
	}
	if err != nil {
		return authorization, "", err
	}
	content := map[string]any{}
	if err := json.Unmarshal([]byte(block.Content), &content); err != nil {
		return authorization, "", errPublicVisibilityNotFound
	}
	address := publicDrawnPdfAddress(block.Type, content)
	if address == "" || block.PageID == "" {
		return authorization, "", errPublicVisibilityNotFound
	}
	authorization, err = authorizePublicContentBlockPage(app, source, key, block.PageID, now)
	if err != nil {
		return authorization, "", err
	}
	// A database published alone shows no block of its page's but its own.
	if authorization.Workspace == nil || block.Owner != authorization.Workspace.GetString("owner") ||
		authorization.databasesAlone(block.PageID) != nil {
		return authorization, "", errPublicVisibilityNotFound
	}
	return authorization, address, nil
}

// authorizePublicContentBlockPage admits a page by the same rules as reading
// it (authorizePublicContentPage). A view link shows only its own page, which
// its file key names.
func authorizePublicContentBlockPage(app core.App, source, key, pageID string, now time.Time) (publicVisibilityAuthorization, error) {
	if source == publicContentSourceView {
		authorization, err := authorizeViewLinkFiles(app, key, now)
		if err != nil {
			return authorization, err
		}
		if pageID != authorization.RootPageID {
			return authorization, errPublicVisibilityNotFound
		}
		trashed, err := pageInTrashPath(app, pageID)
		if err != nil {
			return authorization, err
		}
		if trashed {
			return authorization, errPublicVisibilityNotFound
		}
		return authorization, nil
	}
	input := publicContentSnapshotRequest{Action: publicContentActionSnapshot, SourceKind: source, PageID: pageID}
	switch source {
	case publicContentSourceShare:
		input.Token = key
	case publicContentSourceSite:
		input.SiteSlug = key
	default:
		return publicVisibilityAuthorization{}, errPublicVisibilityNotFound
	}
	authorization, _, _, err := authorizePublicContentPage(app, &input, "", now)
	return authorization, err
}

// publicDrawnPdfAddress is the address of the linked PDF a block draws: a
// PDF block's link, or an embed's link to a .pdf; "" for any other block, and
// for an uploaded file, which the file route serves.
func publicDrawnPdfAddress(blockType string, content map[string]any) string {
	if blockType != "pdf" && blockType != "embed" {
		return ""
	}
	if _, uploaded := content["fileId"]; uploaded {
		return ""
	}
	stored, _ := content["url"].(string)
	address := storedBlockWebAddress(stored)
	if blockType != "embed" {
		return address
	}
	parsed, err := url.Parse(address)
	if err != nil || !strings.HasSuffix(strings.ToLower(parsed.EscapedPath()), ".pdf") {
		return ""
	}
	return address
}

var storedAddressScheme = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:(?:[^0-9]|$)`)

// storedBlockWebAddress is the web address a block's kept link opens as in
// the app (blockWebAddress): one kept without its scheme over https, "" for
// another scheme or a path of this server.
func storedBlockWebAddress(stored string) string {
	text := strings.TrimSpace(stored)
	if text == "" || strings.HasPrefix(text, "#") {
		return ""
	}
	slash := func(at int) bool { return at < len(text) && (text[at] == '/' || text[at] == '\\') }
	if slash(0) {
		if !slash(1) {
			return ""
		}
		return "https://" + strings.TrimLeft(text, `/\`)
	}
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "http:") || strings.HasPrefix(lower, "https:") {
		return text
	}
	if storedAddressScheme.MatchString(text) {
		return ""
	}
	return "https://" + text
}
