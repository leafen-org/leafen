package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// The organization's template gallery, a resource of Leafen's own, as the Drive
// API has none: files its people start new ones from — by copying them, as
// anyone in the organization may, which is what submitting one gives — in the
// categories an administrator keeps. Who may submit, and whether an
// administrator looks first, is a unit's setting (templatesSetting). A template
// taken from the gallery stays a file as it was.

// templatesAt is what a person's unit lets them do with the gallery, which
// is the organization's: none is there for a guest.
func (api *API) templatesAt(ctx context.Context, person member) (enabled bool, submission string, administrator bool, err error) {
	if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside {
		return false, "RESTRICTED", false, err
	}
	values, err := api.directory.SettingFor(ctx, person.UserID, templatesSetting)
	if err != nil {
		return false, "", false, err
	}
	if api.checks.Administrator != nil {
		if administrator, err = api.checks.Administrator(ctx, person.UserID); err != nil {
			return false, "", false, err
		}
	}
	return values.Flag("enableCustomTemplates"), values.Word("submission"), administrator, nil
}

// listTemplates answers the gallery: its templates of the types asked for
// (mimeTypes, all without), an administrator's and the submitter's own with
// those waiting or turned down.
func (api *API) listTemplates(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	enabled, submission, administrator, err := api.templatesAt(ctx, person)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	organizationName, err := api.directory.OrganizationName(ctx, person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	answer := templateListWire{Kind: "drive#templateList", Enabled: enabled, Submission: submission, OrganizationName: organizationName,
		CanSubmit: enabled && (submission != "RESTRICTED" || administrator), CanManage: administrator, Categories: []templateCategoryWire{}, Templates: []templateWire{}}
	if enabled {
		db := api.store.DB()
		categories, err := templateCategories(ctx, db)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		answer.Categories = categories
		var types []string
		if given := request.URL.Query().Get("mimeTypes"); given != "" {
			types = strings.Split(given, ",")
		}
		templates, err := api.templatesSeen(ctx, db, person, administrator, types)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		answer.Templates = templates
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, answer)
}

const templateSelect = `SELECT t.file_id, COALESCE(t.category_id, ''), t.submitter_id, t.status, t.submitted_time, COALESCE(m.display_name, ''), COALESCE(m.email_address, '')
	FROM templates t JOIN files f ON f.id = t.file_id LEFT JOIN members m ON m.user_id = t.submitter_id`

type template struct {
	fileID, category, submitter, status, when, name, email string
}

func (api *API) templatesSeen(ctx context.Context, q querier, person member, administrator bool, types []string) ([]templateWire, error) {
	rows, err := q.QueryContext(ctx, templateSelect+` WHERE f.organization_id = ? AND f.trashed = 0 ORDER BY t.submitted_time DESC`, person.organizationID)
	if err != nil {
		return nil, err
	}
	var found []template
	for rows.Next() {
		var one template
		if err := rows.Scan(&one.fileID, &one.category, &one.submitter, &one.status, &one.when, &one.name, &one.email); err != nil {
			rows.Close()
			return nil, err
		}
		if one.status == "APPROVED" || administrator || one.submitter == person.UserID {
			found = append(found, one)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	list, held := []templateWire{}, api.rolesOf(q, person)
	for _, one := range found {
		item, role, err := api.find(ctx, q, person, one.fileID, "reader")
		if errors.Is(err, errNotFound) {
			// No longer shared with the organization: not a template any of it can use.
			continue
		}
		if err != nil {
			return nil, err
		}
		if !mayTakeContent(item, role) || len(types) > 0 && !slices.Contains(types, item.MimeType) {
			continue
		}
		file, err := api.resourceOf(ctx, person, item, role, held)
		if err != nil {
			return nil, err
		}
		list = append(list, one.resource(file, person, administrator || atLeast(role, "writer")))
	}
	return list, nil
}

func (one template) resource(file *fileWire, person member, manages bool) templateWire {
	mine := one.submitter == person.UserID
	return templateWire{Kind: "drive#template", FileID: one.fileID, File: file, CategoryID: one.category, Status: one.status, SubmittedTime: one.when,
		Submitter:    templateSubmitterWire{DisplayName: one.name, EmailAddress: one.email, Me: mine},
		Capabilities: templateCapabilitiesWire{CanChangeCategory: mine || manages, CanRemove: mine || manages}}
}

// submitTemplate puts a file — or, as asked, a copy of it, kept in the
// person's My Drive — in the gallery. Everyone in the organization may read
// it from then on, whether or not an administrator looks at it first.
func (api *API) submitTemplate(response http.ResponseWriter, request *http.Request, person member) {
	var wanted templateChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	enabled, submission, administrator, err := api.templatesAt(ctx, person)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if !enabled || submission == "RESTRICTED" && !administrator {
		writeError(response, http.StatusForbidden, "domainPolicy", "Submitting templates is turned off for this user's organizational unit.")
		return
	}
	status := "APPROVED"
	if submission == "MODERATED" && !administrator {
		status = "PENDING"
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	id, err := api.putInGallery(ctx, tx, person, wanted, status)
	if !api.answerRefused(response, wanted.FileID, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerTemplate(response, request, person, id, administrator)
}

func (api *API) putInGallery(ctx context.Context, tx *sql.Tx, person member, wanted templateChangeWire, status string) (string, error) {
	item, role, err := api.find(ctx, tx, person, wanted.FileID, "reader")
	if err != nil {
		return "", err
	}
	if item.isFolder() || item.isShortcut() || item.Trashed {
		return "", invalid("Only a file that isn't in the trash can be a template.")
	}
	if !mayTakeContent(item, role) {
		return "", forbidden("cannotCopyFile", "This file can't be copied by the user, so no one could start from it.")
	}
	if err := categoryThere(ctx, tx, wanted.CategoryID); err != nil {
		return "", err
	}
	if wanted.Copy {
		if item, role, err = api.copyForGallery(ctx, tx, person, item, strings.TrimSpace(wanted.Name)); err != nil {
			return "", err
		}
	}
	// Open to the whole organization already, by the link or otherwise, it stays as it is.
	var shared bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM permissions WHERE file_id = ? AND type IN ('domain', 'anyone'))`, item.ID).Scan(&shared); err != nil {
		return "", err
	}
	if !shared {
		if _, err := api.grant(ctx, tx, person, item, role, permissionInput{permissionChangeWire: permissionChangeWire{Type: "domain", Role: "reader"}, gallery: true}, false, false); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO templates (file_id, category_id, submitter_id, status, submitted_time) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (file_id) DO UPDATE SET category_id = excluded.category_id, submitter_id = excluded.submitter_id, status = excluded.status,
			submitted_time = excluded.submitted_time`, item.ID, wanted.CategoryID, person.UserID, status, Now()); err != nil {
		return "", err
	}
	if status == "PENDING" {
		administrators, err := api.administrators(ctx, tx)
		if err != nil {
			return "", err
		}
		for _, administrator := range administrators {
			if err := tell(ctx, tx, notice{user: administrator, kind: "templateRequest", file: item.ID, actor: person.UserID}); err != nil {
				return "", err
			}
		}
	}
	return item.ID, nil
}

// copyForGallery makes the person's own copy of a file for the gallery, under
// name, or the file's own where none is given.
func (api *API) copyForGallery(ctx context.Context, tx *sql.Tx, person member, source *file, name string) (*file, string, error) {
	if name == "" {
		name = source.Name
	}
	var body *content
	if source.HeadRevision.Valid {
		revision, err := scanRevision(tx.QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, source.ID, source.HeadRevision.String))
		if err != nil {
			return nil, "", err
		}
		body = revision.content(source.MimeType)
	}
	wanted := metadata{madeOf: source, fileChangeWire: fileChangeWire{Name: &name, MimeType: &source.MimeType, Parents: []string{person.rootFolderID}}}
	wanted.Description, wanted.LeafenDescription = source.describes()
	id, err := api.insertFile(ctx, tx, person, wanted, body)
	if err != nil {
		return nil, "", err
	}
	if body != nil {
		if err := api.roomFor(ctx, tx, id, body.size); err != nil {
			return nil, "", err
		}
	}
	if err := copyThumbnail(ctx, tx, source.ID, id); err != nil {
		return nil, "", err
	}
	return api.find(ctx, tx, person, id, "reader")
}

// administrators are the drive's people who administer the server.
func (api *API) administrators(ctx context.Context, q querier) ([]string, error) {
	if api.checks.Administrator == nil {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT user_id FROM members WHERE left_time IS NULL`)
	if err != nil {
		return nil, err
	}
	var people []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		people = append(people, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	var found []string
	for _, id := range people {
		yes, err := api.checks.Administrator(ctx, id)
		if err != nil {
			return nil, err
		}
		if yes {
			found = append(found, id)
		}
	}
	return found, nil
}

func (api *API) answerTemplate(response http.ResponseWriter, request *http.Request, person member, id string, administrator bool) {
	ctx := request.Context()
	db := api.store.DB()
	var one template
	err := db.QueryRowContext(ctx, templateSelect+` WHERE t.file_id = ?`, id).Scan(&one.fileID, &one.category, &one.submitter, &one.status, &one.when, &one.name, &one.email)
	if errors.Is(err, sql.ErrNoRows) {
		err = errNotFound
	}
	if !api.answerFind(response, id, err) {
		return
	}
	item, role, err := api.find(ctx, db, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	file, err := api.resourceOf(ctx, person, item, role, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, "*", one.resource(file, person, administrator || atLeast(role, "writer")))
}

// templateFor finds a template the person may change or take away: its
// submitter, who may edit the file, or an administrator.
func (api *API) templateFor(ctx context.Context, q querier, person member, id string) (one template, administrator bool, err error) {
	if _, _, administrator, err = api.templatesAt(ctx, person); err != nil {
		return template{}, false, err
	}
	err = q.QueryRowContext(ctx, templateSelect+` WHERE t.file_id = ?`, id).Scan(&one.fileID, &one.category, &one.submitter, &one.status, &one.when, &one.name, &one.email)
	if errors.Is(err, sql.ErrNoRows) {
		return template{}, false, errNotFound
	}
	if err != nil {
		return template{}, false, err
	}
	if administrator || one.submitter == person.UserID {
		return one, administrator, nil
	}
	_, role, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return template{}, false, err
	}
	if !atLeast(role, "writer") {
		return template{}, false, forbidden("insufficientFilePermissions", "Only who submitted a template, or an administrator, can change it.")
	}
	return one, false, nil
}

// updateTemplate moves a template to another category, or, for an
// administrator, approves one that waits or turns it down.
func (api *API) updateTemplate(response http.ResponseWriter, request *http.Request, person member) {
	var wanted templateChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	one, administrator, err := api.templateFor(ctx, tx, person, id)
	if err == nil {
		err = api.changeTemplate(ctx, tx, person, one, administrator, wanted)
	}
	if !api.answerRefused(response, id, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerTemplate(response, request, person, id, administrator)
}

func (api *API) changeTemplate(ctx context.Context, tx *sql.Tx, person member, one template, administrator bool, wanted templateChangeWire) error {
	if wanted.CategoryID != nil {
		category := wanted.CategoryID
		if *category == "" {
			category = nil
		}
		if err := categoryThere(ctx, tx, category); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE templates SET category_id = ? WHERE file_id = ?`, category, one.fileID); err != nil {
			return err
		}
	}
	if wanted.Status == "" || wanted.Status == one.status {
		return nil
	}
	if !administrator {
		return forbidden("forbidden", "Only an administrator can approve a template or turn it down.")
	}
	if wanted.Status != "APPROVED" && wanted.Status != "DECLINED" {
		return invalid("Invalid value for status: " + wanted.Status)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE templates SET status = ? WHERE file_id = ?`, wanted.Status, one.fileID); err != nil {
		return err
	}
	return tell(ctx, tx, notice{user: one.submitter, kind: "templateResult", file: one.fileID, actor: person.UserID, role: wanted.Status})
}

// removeTemplate takes a template from the gallery; its file stays, shared as it was.
func (api *API) removeTemplate(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	_, _, err := api.templateFor(ctx, api.store.DB(), person, id)
	if !api.answerRefused(response, id, err) {
		return
	}
	if _, err := api.store.DB().ExecContext(ctx, `DELETE FROM templates WHERE file_id = ?`, id); err != nil {
		writeBackendError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
