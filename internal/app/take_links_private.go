package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// What of this server's own no link's file may hold, whatever a service left
// in it (bringin.Private): who its people are to it, their addresses, what is
// known of its live tokens, where steps send and what they send with, and what
// its apps were given. They are read as each file is made.

// takePrivateSteps are the documents of every step that sends. Finding the
// buttons among a server's blocks reads all of them, so what they send to is
// kept a while: it is a second look at what the pages' own service took out.
const (
	takePrivateStepsKey = "leafenTakePrivateSteps"
	takePrivateStepsFor = 5 * time.Minute
)

type takePrivateSteps struct {
	at        time.Time
	documents []string
}

func takePrivate(app core.App) (*bringin.Private, error) {
	private := bringin.NewPrivate()
	for _, held := range []struct {
		kind bringin.PrivateKind
		from string
	}{
		{bringin.PrivateAccount, `SELECT [[id]] FROM {{users}}`},
		{bringin.PrivateEmail, `SELECT [[email]] FROM {{users}} UNION SELECT [[email]] FROM {{leafen_account_emails}} UNION SELECT [[email]] FROM {{leafen_unproven_account_emails}}`},
		{bringin.PrivateToken, `SELECT [[token_prefix]] FROM {{leafen_notion_personal_access_tokens}} WHERE [[status]]='active'
			UNION SELECT [[token_prefix]] FROM {{leafen_scim_tokens}} WHERE [[status]]='active'
			UNION SELECT [[token_prefix]] FROM {{leafen_notion_admin_tokens}} WHERE [[status]]='active'`},
		{bringin.PrivateSend, `SELECT [[url]] FROM {{leafen_webhook_subscriptions}}`},
		{bringin.PrivateSecret, `SELECT [[value]] FROM {{leafen_app_setting_values}}`},
	} {
		values := []string{}
		if err := queryColumn(app.DB().NewQuery(held.from), &values); err != nil {
			return nil, err
		}
		for _, value := range values {
			private.Add(held.kind, value)
		}
	}
	sealed := []string{}
	if err := queryColumn(app.DB().NewQuery(`SELECT [[sealed]] FROM {{leafen_app_secrets}} UNION SELECT [[sealed]] FROM {{leafen_app_hook_secrets}}
		UNION SELECT [[sealed]] FROM {{leafen_app_hook_org_secrets}} UNION SELECT [[sealed]] FROM {{leafen_app_person_credentials}}`), &sealed); err != nil {
		return nil, err
	}
	if _, err := administratorSettingsSecret(app); err != nil {
		return nil, err
	}
	for _, each := range sealed {
		// One the server's key opens no more, let go of or sealed by another's
		// (settings_key_forget.go), is no one's to read here, nor in a file:
		// it holds no link back.
		if secret, err := decryptAdministratorSetting(app, each); err == nil {
			private.Add(bringin.PrivateSecret, secret)
		}
	}
	documents, err := takePrivateSending(app)
	if err != nil {
		return nil, err
	}
	for _, document := range documents {
		var steps any
		if json.Unmarshal([]byte(document), &steps) == nil {
			addSentTo(private, steps)
		}
	}
	return private, nil
}

func takePrivateSending(app core.App) ([]string, error) {
	if kept, ok := app.Store().Get(takePrivateStepsKey).(takePrivateSteps); ok && time.Since(kept.at) < takePrivateStepsFor {
		return kept.documents, nil
	}
	documents := []string{}
	params := dbx.Params{"button": graphBlockTypeButton, "property": graphValueTypeButton}
	if err := queryColumn(app.DB().NewQuery(`SELECT [[action_json]] FROM {{leafen_database_automation_definitions}}
		UNION ALL SELECT [[config]] FROM {{leafen_database_properties}} WHERE [[type]]={:property}
		UNION ALL SELECT [[content]] FROM {{leafen_blocks}} WHERE [[type]]={:button}`).Bind(params), &documents); err != nil {
		return nil, err
	}
	app.Store().Set(takePrivateStepsKey, takePrivateSteps{at: time.Now(), documents: documents})
	return documents, nil
}

// addSentTo adds where the steps in a document send, and the headers they send with.
func addSentTo(private *bringin.Private, held any) {
	switch typed := held.(type) {
	case []any:
		for _, item := range typed {
			addSentTo(private, item)
		}
	case map[string]any:
		if sendingSteps[mapString(typed, "type")] {
			private.Add(bringin.PrivateSend, mapString(typed, "url"))
			headers, _ := typed["headers"].([]any)
			for _, each := range headers {
				if header, ok := each.(map[string]any); ok {
					private.Add(bringin.PrivateSend, mapString(header, "value"))
				}
			}
		}
		for _, item := range typed {
			addSentTo(private, item)
		}
	}
}
