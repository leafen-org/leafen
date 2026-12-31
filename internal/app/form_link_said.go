package app

import (
	"cmp"
	"context"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who may answer a form is said twice: by its view, which its builder draws
// ("open only to members of …"), and by its link, which lets them in. The
// link is made the first time its builder is asked for it, so a form no one
// opened there since it came — brought in with an archive or a moved
// workspace, duplicated, made from a template or by an agent — has a view
// that says who may answer and no link. A button that opened such a form
// told even the workspace's owner that it isn't open, until someone pressed
// Preview.
//
// So the view is what is gone by where there is no link: the first one who
// needs it has it made here as the view says, in the name of whoever made the
// view, and what only reads who may answer reads the view.

// formAudienceSaid is who may answer a form as its view says it: none for one
// closed or never set up.
func formAudienceSaid(config map[string]any) string {
	if _, configured := config["leafenForm"]; !configured {
		return formAudienceNone
	}
	switch audience, _ := config["leafenFormAudience"].(string); audience {
	case formAudienceWorkspace, formAudienceWeb:
		return audience
	}
	return formAudienceNone
}

// formAudienceNow is who may answer a form now: as its link has it, or its
// view's stored settings where it has none yet.
func formAudienceNow(link storedFormLink, found bool, viewConfig string) string {
	if found {
		return link.Audience
	}
	return formAudienceSaid(formViewSettings(viewConfig))
}

// formViewSettings are a form view's stored settings; ones that don't read
// say no one may answer it, and give a respondent nothing.
func formViewSettings(stored string) map[string]any {
	config := map[string]any{}
	// dropped read: settings that don't read are none
	_ = json.Unmarshal([]byte(stored), &config)
	return config
}

// formSubmitterAccessSaid is what a respondent may do on their answer's page
// as the form's view says it.
func formSubmitterAccessSaid(config map[string]any) string {
	access, _ := config["leafenFormSubmitterAccess"].(string)
	if _, valid := formSubmitterAccessRole(access); !valid {
		return formSubmitterAccessNone
	}
	return access
}

// broughtFormViewConfig is a form view's settings as they come into another
// workspace, with an archive or a copy: a form anyone on the web could answer
// is open to the members there, until someone there opens it to the web. The
// link the web had stays with the form it was made for.
func broughtFormViewConfig(viewType string, raw json.RawMessage) (json.RawMessage, error) {
	if viewType != graphViewTypeForm {
		return raw, nil
	}
	config := map[string]any{}
	if json.Unmarshal(raw, &config) != nil || config["leafenFormAudience"] != formAudienceWeb {
		return raw, nil
	}
	config["leafenFormAudience"] = formAudienceWorkspace
	return json.Marshal(config)
}

// formLinkAsSaid is a form's link, made now as its view says where it has
// none, for one who may answer it so; false for a form that takes no answers
// from them. It writes, so it is asked outside a read.
func formLinkAsSaid(app core.App, principalID string, page *core.Record, viewID string) (storedFormLink, bool, error) {
	owner := page.GetString("owner")
	link, found, err := loadStoredFormLinkByView(app, owner, page.Id, viewID)
	if err != nil || found {
		return link, found, err
	}
	view, exists, err := loadDatabaseViewRecord(app, page.Id, viewID)
	if err != nil || !exists || view.Type != graphViewTypeForm {
		return storedFormLink{}, false, err
	}
	maker := ""
	if err := app.DB().NewQuery(`SELECT [[created_by]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": viewID}).Row(&maker); err != nil {
		return storedFormLink{}, false, err
	}
	audience := formAudienceSaid(view.Config)
	form := mcpViewFormConfiguration(view.Config)
	_, configured := view.Config["leafenForm"]
	// saved is whether the form itself is written with its link, not the link
	// alone: one never set up, or one that came in saying the web may answer.
	saved := false
	if !configured && view.Config["leafenFormAudience"] == nil && view.Config[formStartConfigKey] == formStartTitleAlone {
		audience, saved = formAudienceWorkspace, true
		if form.Questions, err = loadFormStartQuestions(app, principalID, view.DataSourceID, view.Config); err != nil {
			return storedFormLink{}, false, err
		}
	} else if audience == formAudienceWeb {
		// A form an archive brought in before its settings were narrowed on
		// their way (broughtFormViewConfig) isn't put on the web by a press.
		if err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_workspace_archive_import_pages}} WHERE [[page_id]] = {:pageId})`).
			Bind(dbx.Params{"pageId": page.Id}).Row(&saved); err != nil {
			return storedFormLink{}, false, err
		}
		if saved {
			audience = formAudienceWorkspace
		}
	}
	if audience == formAudienceNone {
		return storedFormLink{}, false, nil
	}
	link = storedFormLink{
		ID: core.GenerateDefaultRandomId(), Owner: owner, WorkspaceID: page.GetString("workspace"), PageID: page.Id,
		DataSourceID: view.DataSourceID, ViewID: viewID, Audience: audience, Enabled: true,
		SubmitterAccess: formSubmitterAccessSaid(view.Config),
		CreatedBy:       cmp.Or(maker, owner), CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if err := authorizeFormDefinition(app, principalID, link); err != nil {
		return storedFormLink{}, false, refusedUnlessStorage(nil, err)
	}
	if saved {
		return savedFormLink(app, principalID, link, form)
	}
	token, err := formToken(app, link.ID)
	if err != nil {
		return storedFormLink{}, false, err
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		// Another press, or its builder, may have made it meanwhile.
		made, found, err := loadStoredFormLinkByView(txApp, owner, page.Id, viewID)
		if err != nil {
			return err
		}
		if found {
			link = made
			return nil
		}
		link.TokenDigest = formTokenDigest(token)
		return setFormAudience(txApp, link, link.TokenDigest, audience, link.CreatedBy)
	})
	return link, err == nil, err
}

// savedFormLink saves a form as its builder does when it is first drawn — one
// an agent or the API made and no one opened yet asks its title's question
// alone, open to the workspace's members — and gives its link. It is written
// in the name of who made the view, or of who needs it where they may no
// longer change its page.
func savedFormLink(app core.App, principalID string, link storedFormLink, form formViewConfiguration) (storedFormLink, bool, error) {
	persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok || persistence == nil {
		return storedFormLink{}, false, nil
	}
	var err error
	for _, writer := range []string{link.CreatedBy, principalID} {
		if _, err = configureForm(context.Background(), persistence, app, writer, formConfigureRequest{
			Action: formActionConfigure, MutationID: core.GenerateDefaultRandomId(), PageID: link.PageID,
			DataSourceID: link.DataSourceID, ViewID: link.ViewID, Audience: link.Audience,
			SubmitterAccess: link.SubmitterAccess, Form: form,
		}); err == nil {
			return loadStoredFormLinkByView(app, link.Owner, link.PageID, link.ViewID)
		}
	}
	return storedFormLink{}, false, refusedUnlessStorage(nil, err)
}
