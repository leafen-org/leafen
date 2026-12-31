package app

import (
	"cmp"
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var errFormAuthenticationRequired = errors.New(errorCodeUnauthorized)

// errFormClosed is a form's own link its maker closed, or whose form is gone
// (formGone): it takes no answers, and says so — not that it isn't public,
// nor to log in (2026-12-02: a closed form told outsiders and members alike
// to log in to submit it). It is a form not found to everything else.
var errFormClosed = fmt.Errorf("%w: closed", errFormNotFound)

// errFormLinkUnknown is a link no form has: cut short or mistyped, made on
// another server, or its form's database deleted for good (its link goes
// with it). Its answer names the token (writeFormError), so a visitor is told
// the form is closed or gone rather than that it isn't public and to log in,
// and an agent learns its link is the thing to check (2026-12-06: a link an
// agent wrote on a public page six characters short read as a form not open
// to the public for four days, its form open to the web all along). It is a
// form not found to everything else; anyone may hold such a link, so it tells
// nothing of any form.
var errFormLinkUnknown = fmt.Errorf("%w: no form has this link", errFormNotFound)

func loadStoredFormLinkByToken(app core.App, token string) (storedFormLink, error) {
	if !validFormToken(token) {
		return storedFormLink{}, errFormLinkUnknown
	}
	rows := []storedFormLink{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[workspace_id]], [[page_id]], [[data_source_id]], [[view_id]],
			[[token_digest]], [[audience]], [[enabled]], [[submitter_access]], [[created_by]], [[created_at]], [[updated_at]]
		FROM {{leafen_form_links}}
		WHERE [[token_digest]] = {:tokenDigest}
		LIMIT 2
	`).Bind(dbx.Params{"tokenDigest": formTokenDigest(token)}).All(&rows)
	if err != nil {
		return storedFormLink{}, err
	}
	if len(rows) == 0 {
		return storedFormLink{}, errFormLinkUnknown
	}
	if len(rows) != 1 {
		return storedFormLink{}, errFormNotFound
	}
	expected, err := formToken(app, rows[0].ID)
	if err != nil {
		return storedFormLink{}, err
	}
	if !hmac.Equal([]byte(expected), []byte(token)) {
		return storedFormLink{}, errFormLinkUnknown
	}
	// Its own link, closed: only one who holds the link learns it was a form.
	// So is one whose form is gone — deleted, or its database in the trash or
	// going for good: it reads as closed or deleted, signed in or not, as the
	// guide says, never as a form not open to the public that asks its visitor
	// to log in; a form back from the trash opens again as it was.
	if !rows[0].Enabled {
		return storedFormLink{}, errFormClosed
	}
	if gone, err := formGone(app, rows[0]); err != nil {
		return storedFormLink{}, err
	} else if gone {
		// Its database's parts stand on two pages while it moves between them:
		// that form is held, not gone (form_held.go).
		if held, err := pageHeldForNow(app, rows[0].PageID); err != nil || held == "" {
			return storedFormLink{}, cmp.Or(err, errFormClosed)
		}
	}
	return rows[0], nil
}

// formGone says a form's link has no form behind it any more: its database's
// page is in the trash, under a page there (pageInTrashPath, the one trash
// rule) or being deleted for good, or its form view is deleted, turned into
// another layout, or shows a data source in the trash (loadStoredFormView).
func formGone(app core.App, link storedFormLink) (bool, error) {
	if fenced, err := pagePermanentDeleteFenceActive(app, link.PageID); err != nil || fenced {
		return fenced, err
	}
	if trashed, err := pageInTrashPath(app, link.PageID); err != nil || trashed {
		return trashed, err
	}
	_, _, err := loadStoredFormView(app, link.Owner, link.PageID, link.DataSourceID, link.ViewID)
	switch {
	case errors.Is(err, errFormNotFound):
		return true, nil
	case errors.Is(err, errFormConflict):
		// Its settings unreadable: the read that needs them says so.
		return false, nil
	}
	return false, err
}

func authorizeFormDefinition(
	app core.App,
	principalID string,
	link storedFormLink,
) error {
	if link.Audience == formAudienceWorkspace {
		if principalID == "" {
			return errFormAuthenticationRequired
		}
		if err := refuseHeldForm(app, link); err != nil {
			return err
		}
		// A member of its workspace answers it whether or not they can open
		// its database, a members-only form being for the workspace's members;
		// anyone else as their page access lets them.
		if member, err := formWorkspaceMember(app, principalID, link); err != nil {
			return err
		} else if member {
			_, err := formAnswerAuthority(app, link)
			return movedFormForPerson(app, principalID, link, err)
		}
		authorization, err := authorizePage(app, principalID, link.PageID, permissionWorkspaceRead)
		if err != nil || authorization.Workspace.OwnerID != link.Owner ||
			authorization.Workspace.WorkspaceID != link.WorkspaceID {
			if err != nil && !isPermissionDenied(err) {
				return err
			}
			return refusedUnlessStorage(errFormNotFound, err)
		}
		return movedFormForPerson(app, principalID, link, refuseMovedForm(app, link))
	}
	if link.Audience != formAudienceWeb {
		return errFormNotFound
	}
	// It opens as its answer goes in (formAnswerAuthority): a form that
	// would refuse the answer says so before it is filled in. One that moved
	// says so once nothing else kept it from the web (form_moved.go).
	authority, moved := formAnswerAuthority(app, link)
	if moved != nil && !errors.As(moved, new(*formMovedError)) {
		return moved
	}
	// A form open to anyone with its link is published to the web, and stays
	// down while the organization has publishing turned off.
	turnedOff, err := publicSharingTurnedOff(app, authority.Workspace.Organization.OrganizationID)
	if err != nil {
		return err
	}
	if turnedOff {
		return errFormNotFound
	}
	// So does one whose teamspace has publishing turned off.
	if security, err := teamspacePageSecurity(app, link.PageID); err != nil {
		return err
	} else if security.DisablePublishing {
		return errFormNotFound
	}
	return moved
}

func publicFormProperty(property storedFormProperty) (formPublicProperty, error) {
	result := formPublicProperty{ID: property.ID, Name: property.Name, Type: property.Type}
	choice := property.Type == graphValueTypeSelect || property.Type == graphValueTypeMultiSelect ||
		property.Type == graphValueTypeStatus
	if !choice {
		return result, nil
	}
	config := struct {
		Options []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Color string `json:"color"`
		} `json:"options"`
	}{}
	if jsonUnmarshalObject(property.Config, &config) != nil {
		return formPublicProperty{}, errFormConflict
	}
	// Every option the property holds; how many a respondent picks is the
	// question's own most, if it sets one.
	options := make([]formPublicPropertyOption, 0, len(config.Options))
	for _, option := range config.Options {
		id := strings.TrimSpace(option.ID)
		name := strings.TrimSpace(option.Name)
		if id == "" || name == "" {
			return formPublicProperty{}, errFormConflict
		}
		options = append(options, formPublicPropertyOption{ID: id, Name: name, Color: option.Color})
	}
	result.Config = &formPublicPropertyConfiguration{Options: options}
	return result, nil
}

func jsonUnmarshalObject(raw string, target any) error {
	if strings.TrimSpace(raw) == "" {
		return errFormConflict
	}
	return json.Unmarshal([]byte(raw), target)
}

func readFormDefinition(
	app core.App,
	principalID, token string,
) (formDefinitionResponse, error) {
	response := formDefinitionResponse{}
	err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		link, err := loadStoredFormLinkByToken(txApp, strings.TrimSpace(token))
		if err != nil {
			return err
		}
		if err := authorizeFormDefinition(txApp, principalID, link); err != nil {
			return err
		}
		source, err := loadAskedFormSource(txApp, link)
		if err != nil {
			if errors.Is(err, errFormInvalid) {
				return errFormNotFound
			}
			return err
		}
		if source.ViewConfig["leafenFormAudience"] != link.Audience {
			return errFormNotFound
		}
		revision, err := formDefinitionRevision(link, source)
		if err != nil {
			return err
		}
		properties := make([]formPublicProperty, len(source.Properties))
		byID := make(map[string]storedFormProperty, len(source.Properties))
		for index, property := range source.Properties {
			properties[index], err = publicFormProperty(property)
			if err != nil {
				return err
			}
			byID[property.ID] = property
		}
		// Each question says how many it takes, its property's own bound
		// included, which the respondent's page shows and the answer is held to.
		form := source.Form
		form.Questions = append([]formQuestion(nil), source.Form.Questions...)
		for index, question := range form.Questions {
			form.Questions[index].MaxSelections = formQuestionMostSelections(question, byID[question.PropertyID])
		}
		if form.Cover, err = respondentFormPicture(txApp, link, form.Cover); err != nil {
			return err
		}
		if form.Icon, err = respondentFormPicture(txApp, link, form.Icon); err != nil {
			return err
		}
		response = formDefinitionResponse{
			Form: form, Properties: properties, Revision: revision,
			ResponseCopy: formResponseCopyAvailable(txApp, principalID),
			Place:        formMemberPlaceFor(txApp, principalID, link),
		}
		// Whom it is open to, told to someone signed in, so that a page reading it
		// as a member answers a web one as the web does (PublicFormView); a
		// visitor's read stays least-data.
		if principalID != "" {
			response.Audience = link.Audience
		}
		// The pictures other sites keep that it draws (public_content_pictures.go).
		response.Pictures, err = publicPictureSignatures(txApp, response)
		return err
	})
	return response, err
}

// formMemberPlaceFor says where a form lives to a member who can read its
// database, for the bar of its page ("양식 편집", 즐겨찾기); no one else learns it.
// Its database is the block in that page showing the form's view, whose own
// address names the view as a database's view link does (/p/<database>?v=<view>),
// not the page holding it.
func formMemberPlaceFor(app core.App, principalID string, link storedFormLink) *formMemberPlace {
	if principalID == "" {
		return nil
	}
	authorization, err := authorizePage(app, principalID, link.PageID, permissionWorkspaceRead)
	// dropped read: unread, the form shows no member place, never one the reader can't open
	if err != nil {
		return nil
	}
	_, denied := authorizePageBody(app, principalID, link.PageID, permissionWorkspaceWrite)
	// dropped read: words for the screen only; unread, the member's place reads as one they can't edit
	return &formMemberPlace{PageID: link.PageID, DatabaseID: formViewDatabaseBlock(app, link), DataSourceID: link.DataSourceID, ViewID: link.ViewID,
		Title: rowTitleAsRead(app, principalID, link.PageID, authorization.Page.GetString("title")), CanEdit: denied == nil}
}

// formViewDatabaseBlock is the block of the first database in the form's page
// that shows its view, or "" where none does.
func formViewDatabaseBlock(app core.App, link storedFormLink) string {
	var blockID string
	err := app.DB().NewQuery(`SELECT [[container]].[[block_id]] FROM {{leafen_database_container_views}} AS [[membership]]
		JOIN {{leafen_database_containers}} AS [[container]] ON [[container]].[[id]] = [[membership]].[[container_id]]
		WHERE [[membership]].[[owner]] = {:owner} AND [[membership]].[[page_id]] = {:pageId} AND [[membership]].[[view_id]] = {:viewId}
		ORDER BY [[container]].[[position]], [[container]].[[id]] LIMIT 1`).
		Bind(dbx.Params{"owner": link.Owner, "pageId": link.PageID, "viewId": link.ViewID}).Row(&blockID)
	// dropped read: names the form's database block only; unread, none is named
	if err != nil {
		return ""
	}
	return blockID
}

// formWorkspaceMember says a person is a member of the workspace a form is
// open to; a guest is not.
func formWorkspaceMember(app core.App, principalID string, link storedFormLink) (bool, error) {
	authorization, err := authorizeWorkspace(app, principalID, link.WorkspaceID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return authorization.OwnerID == link.Owner, nil
}

// formPageOpen says a form's database page is there to take answers: its
// own, in its workspace, not being imported or deleted, and out of the trash
// with every page above it (pageInTrashPath, the one trash rule).
func formPageOpen(app core.App, link storedFormLink) error {
	page, err := app.FindRecordById(pagesCollection, link.PageID)
	if err != nil || page.GetString("owner") != link.Owner ||
		page.GetString("workspace") != link.WorkspaceID || page.GetBool("notion_import_staging") {
		return refusedUnlessStorage(errFormNotFound, err)
	}
	if trashed, err := pageInTrashPath(app, link.PageID); err != nil || trashed {
		return refusedUnlessStorage(errFormNotFound, err)
	}
	fenced, err := pagePermanentDeleteFenceActive(app, link.PageID)
	if err != nil {
		return err
	}
	if fenced {
		return errFormNotFound
	}
	return nil
}

// answerableFormToken is a form's link for one who may answer it, as a
// button that opens the form hands it to whoever pressed, opening the
// form's answer page, made then where the form has none yet
// (form_link_said.go); "" when it takes no answers or none
func answerableFormToken(app core.App, principalID, pageID, viewID string) string {
	page, err := app.FindRecordById(pagesCollection, pageID)
	// dropped read: offers the form only; unread, it isn't offered this time
	if err != nil {
		return ""
	}
	link, found, err := formLinkAsSaid(app, principalID, page, viewID)
	// dropped read: offers the form only; unread, it isn't offered this time
	if err != nil || !found || !link.Enabled || authorizeFormDefinition(app, principalID, link) != nil {
		return ""
	}
	token, err := formToken(app, link.ID)
	if err != nil || !strings.EqualFold(link.TokenDigest, formTokenDigest(token)) {
		return ""
	}
	return token
}

// authorizeFormRelationPage reads a related database's page as a form's
// respondent may: whether they open it, and whether it is in the trash or
// under a page there (pageInTrashPath), where it offers none of its pages.
func authorizeFormRelationPage(app core.App, principalID, pageID string) (pageAuthorization, bool, error) {
	authorization, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if err != nil {
		return authorization, false, err
	}
	trashed, err := pageInTrashPath(app, pageID)
	return authorization, trashed, err
}
