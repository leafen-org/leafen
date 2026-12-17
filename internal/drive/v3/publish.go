package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servedfiles"
)

// Publishing to the web, the editors' File › Share › Publish to the web: a
// document's version at an address of its own, which whoever has it reads with
// no sign-in, or only the organization's people do. The API has it where
// Google's does, on a version (published, publishAuto, publishedOutsideDomain,
// publishedLink). It opens the file to the web, so it goes by all that sharing
// with anyone who has the link does — who may share the file, its shared
// drive, the organization's settings, the trust and the data protection rules
// — and by those as they are each time it is read, not as they were when it
// was published.

// PublishedPath is where a published file answers, under the drive's own
// path and with no sign-in; publishedScreen is the office's page that shows it.
const (
	PublishedPath   = "/drive/published/"
	publishedScreen = "/office/p/"
)

// publication is how a file is published.
type publication struct {
	token, revision, by string
	outside, live       bool
}

// of is the version published of an item.
func (p *publication) of(item *file) string {
	if p.revision != "" {
		return p.revision
	}
	return item.HeadRevision.String
}

// publicationOf is how a file is published, or nil where it never was.
func publicationOf(ctx context.Context, q querier, fileID string) (*publication, error) {
	var p publication
	err := q.QueryRowContext(ctx, `SELECT token, revision_id, published_by, outside, live FROM published_files WHERE file_id = ?`, fileID).Scan(
		&p.token, &p.revision, &p.by, &p.outside, &p.live)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// publishInput is what a version's publishing is changed by.
type publishInput struct {
	Published *bool `json:"published"`
	Auto      *bool `json:"publishAuto"`
	Outside   *bool `json:"publishedOutsideDomain"`
}

func (wanted publishInput) given() bool {
	return wanted.Published != nil || wanted.Auto != nil || wanted.Outside != nil
}

// publishable says whether someone may publish a file, outside the
// organization or only within it.
func publishable(item *file, role string) bool {
	return officeKinds[item.MimeType] && mayShare(item, role) && !item.Trashed
}

// publishingAllows says whether an item may be published, and is asked each
// time what is published is read: as opening it to anyone with the link, or
// to the organization, would be.
func (api *API) publishingAllows(ctx context.Context, q querier, item *file, outside bool) error {
	whom, to := permissionInput{Type: "anyone", Role: "reader"}, recipient{}
	owner := member{Identity: account.Identity{UserID: item.Owner.String}}
	if !outside {
		organization, err := api.directory.Organization(ctx)
		if err != nil {
			return err
		}
		whom.Type, to.organization = "domain", organization.ID
	}
	if err := api.driveAllows(ctx, q, owner, item, whom, to); err != nil {
		return err
	}
	if outside {
		values, err := api.itemSetting(ctx, q, owner, item, externalSharing)
		if err != nil {
			return err
		}
		may, err := api.publishes(ctx, q, item, values)
		if err != nil {
			return err
		}
		if !may {
			return forbidden("publishOutNotPermitted", "This file can't be published outside the organization.")
		}
	}
	rule, err := api.keepingFrom(ctx, q, item, to)
	if err == nil && rule != nil {
		err = forbidden("sensitiveContentBlocked", "What this item holds keeps it from being shared so, by the organization's data protection rules.")
	}
	return err
}

// publisherAllows is publishingAllows for who would publish it: a guest, no
// part of the organization, opens nothing to it.
func (api *API) publisherAllows(ctx context.Context, q querier, person member, item *file, outside bool) error {
	if !outside {
		guest, err := api.isOutside(ctx, person.UserID)
		if err == nil && guest {
			err = forbidden("sharingNotSupported", "Only the organization's people can open an item to it.")
		}
		if err != nil {
			return err
		}
	}
	return api.publishingAllows(ctx, q, item, outside)
}

// mayPublishFile says whether the editors offer a person to publish a file
// (capabilities.leafenCanPublish): outside the organization or, where that
// isn't let, within it; and whether outside it
// (capabilities.leafenCanPublishOutside), where the window keeps it to the
// organization's people otherwise.
func (api *API) mayPublishFile(ctx context.Context, q querier, person member, item *file, role string) (may, outside bool, err error) {
	if !publishable(item, role) {
		return false, false, nil
	}
	for _, out := range []bool{true, false} {
		err := api.publisherAllows(ctx, q, person, item, out)
		if refused := new(apiError); err != nil && !errors.As(err, &refused) {
			return false, false, err
		}
		if err == nil {
			return true, out, nil
		}
	}
	return false, false, nil
}

// publishFile changes how a file is published, by what was asked of one of its
// versions: that version stays the one published until it is published
// again, unless it is to follow the file (publishAuto).
func (api *API) publishFile(ctx context.Context, q querier, person member, item *file, role string, revision string, wanted publishInput) error {
	was, err := publicationOf(ctx, q, item.ID)
	if err != nil {
		return err
	}
	next := publication{token: NewID(), by: person.UserID}
	if was != nil {
		next = *was
	}
	auto := next.live && next.revision == ""
	for _, change := range []struct {
		asked *bool
		to    *bool
	}{{wanted.Published, &next.live}, {wanted.Auto, &auto}, {wanted.Outside, &next.outside}} {
		if change.asked != nil {
			*change.to = *change.asked
		}
	}
	if was == nil && !next.live {
		return nil
	}
	if !mayShare(item, role) {
		return forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	}
	if next.live {
		if !publishable(item, role) {
			return invalid("Only a document of the editors that isn't in the trash is published to the web.")
		}
		if err := api.publisherAllows(ctx, q, person, item, next.outside); err != nil {
			return err
		}
		next.by = person.UserID
	}
	switch {
	case auto || !next.live:
		next.revision = ""
	case wanted.Published != nil || next.revision == "":
		next.revision = revision
	}
	if was != nil && *was == next {
		return nil
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO published_files (file_id, token, revision_id, outside, live, published_by, published_time) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (file_id) DO UPDATE SET revision_id = excluded.revision_id, outside = excluded.outside, live = excluded.live,
			published_by = excluded.published_by, published_time = excluded.published_time`,
		item.ID, next.token, next.revision, boolInt(next.outside), boolInt(next.live), next.by, Now()); err != nil {
		return err
	}
	// A version let go of may be due (pruneRevisions).
	if was != nil && was.revision != "" && was.revision != next.revision {
		if _, err := q.ExecContext(ctx, `INSERT INTO revisions_due (file_id, due_time) VALUES (?, '') ON CONFLICT (file_id) DO UPDATE SET due_time = ''`, item.ID); err != nil {
			return err
		}
	}
	return writeLog(ctx, q, happened(person, item, "publish_change", map[string]any{"old_value": seenBy(was), "new_value": seenBy(&next)}))
}

// seenBy is whom a publication is read by, as the log says it.
func seenBy(p *publication) string {
	switch {
	case p == nil || !p.live:
		return "unpublished"
	case p.outside:
		return "public_on_the_web"
	}
	return "people_within_domain_with_link"
}

// sayPublished adds to a version's resource how it is published. Asked for as
// head, the current version answers for the file: an earlier one published on
// its own is the file's all the same, and the editors' window asks of the file.
func sayPublished(resource map[string]any, p *publication, item *file, revision string, asHead bool, person member) {
	if p == nil || !p.live || revision != p.of(item) && !asHead {
		return
	}
	resource["published"], resource["publishAuto"], resource["publishedOutsideDomain"] = true, p.revision == "", p.outside
	resource["publishedLink"] = person.origin + publishedScreen + p.token
}

// published finds what a token names for whoever asks, with no sign-in or
// with one: nothing where it isn't published now, may not be by what holds
// now, or is the organization's alone and the asker isn't known to be of it.
func (api *API) published(request *http.Request, token string) (*file, *publication, error) {
	ctx, db := request.Context(), api.store.DB()
	var id string
	if err := db.QueryRowContext(ctx, `SELECT file_id FROM published_files WHERE token = ? AND live = 1`, token).Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return nil, nil, errNotFound
	} else if err != nil {
		return nil, nil, err
	}
	p, err := publicationOf(ctx, db, id)
	if err != nil {
		return nil, nil, err
	}
	item, err := loadFile(ctx, db, member{}, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (p == nil || item.Trashed || !officeKinds[item.MimeType]) {
		return nil, nil, errNotFound
	}
	if err == nil {
		err = api.publishingAllows(ctx, db, item, p.outside)
	}
	if refused := new(apiError); errors.As(err, &refused) {
		return nil, nil, errNotFound
	}
	if err != nil || p.outside {
		return item, p, err
	}
	identity, signedIn := account.FromRequest(request)
	if !signedIn {
		return nil, nil, &apiError{status: http.StatusUnauthorized, reason: "required", message: "Only the organization's people read this; log in."}
	}
	may, err := true, error(nil)
	if api.checks.MayAct != nil {
		may, err = api.checks.MayAct(ctx, identity.UserID)
	}
	if err == nil && may {
		var guest bool
		guest, err = api.isOutside(ctx, identity.UserID)
		may = !guest
	}
	if err == nil && !may {
		err = forbidden("domainPolicy", "Only the organization's people read this.")
	}
	return item, p, err
}

// PublishedBy is who published the file a token names, where whoever asks may
// read it: the page that shows it runs the editors' package as theirs.
func (api *API) PublishedBy(request *http.Request, token string) (string, bool) {
	item, p, err := api.published(request, token)
	if err != nil {
		return "", false
	}
	if api.checks.MayAct != nil {
		// Gone since, it is the file's owner.
		if may, err := api.checks.MayAct(request.Context(), p.by); err == nil && !may && item.Owner.Valid {
			return item.Owner.String, true
		}
	}
	return p.by, true
}

// showPublished answers what a published file is called and is, and its
// content's version, which changes as it is published again.
func (api *API) showPublished(response http.ResponseWriter, request *http.Request) {
	item, p, r, ok := api.publishedVersion(response, request)
	if !ok {
		return
	}
	response.Header().Set("Cache-Control", "no-cache")
	writeJSON(response, http.StatusOK, map[string]any{"kind": "drive#published", "name": item.Name, "mimeType": r.mimeType, "size": strconv.FormatInt(r.size, 10),
		"modifiedTime": r.modified, "revisionId": r.id, "publishAuto": p.revision == "", "publishedOutsideDomain": p.outside})
}

// publishedContent answers a published file's bytes, with ranges.
func (api *API) publishedContent(response http.ResponseWriter, request *http.Request) {
	item, _, r, ok := api.publishedVersion(response, request)
	if !ok {
		return
	}
	content, ok := api.openKey(response, request, r.key)
	if !ok {
		return
	}
	defer content.Close()
	response.Header().Set("Cache-Control", "no-cache")
	// An editor's stretch of work keeps a version's ID while its bytes change.
	response.Header().Set("ETag", `"`+r.id+"-"+r.md5.String+`"`)
	servedfiles.ServeSignedIn(response, request, servedFile(item.Name, r.mimeType, r.modified), content)
}

func (api *API) publishedVersion(response http.ResponseWriter, request *http.Request) (*file, *publication, *revisionRow, bool) {
	defer api.Arrived()()
	item, p, err := api.published(request, request.PathValue("token"))
	var r *revisionRow
	if err == nil {
		r, err = scanRevision(api.store.DB().QueryRowContext(request.Context(), revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, item.ID, p.of(item)))
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, errNotFound) {
		writeError(response, http.StatusNotFound, "notFound", "Nothing is published here.")
		return nil, nil, nil, false
	}
	if err != nil {
		writeFailure(response, err)
		return nil, nil, nil, false
	}
	return item, p, r, true
}

// reportPublished answers a report of a published file from its page (Report
// abuse), by whoever may read it there: it goes to the server's
// administrators as any report does (report_admins.go).
func (api *API) reportPublished(response http.ResponseWriter, request *http.Request) {
	defer api.Arrived()()
	reason, words, ok := reportRead(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	item, _, err := api.published(request, request.PathValue("token"))
	if err == nil {
		reporter := ""
		if identity, signedIn := account.FromRequest(request); signedIn {
			reporter = identity.UserID
		}
		err = inTransaction(ctx, api.store.DB(), func(tx querier) error { return keepReport(ctx, tx, item, reporter, reason, words) })
	}
	if errors.Is(err, errNotFound) {
		writeError(response, http.StatusNotFound, "notFound", "Nothing is published here.")
		return
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
