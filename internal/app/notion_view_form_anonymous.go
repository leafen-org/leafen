package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// withNotionViewFormAnonymous turns a form's "익명 응답" switch on or off as
// anonymous_submissions and FORM ANONYMOUS ask (notion_view_form_settings.go),
// in the form its view keeps, where the share menu reads it and its answers
// are taken by it (formSourceAnonymous) — never answered as done while kept
// nowhere. A form never set up starts as the screen starts it, and then
// takes it (formStartQuestions).
func withNotionViewFormAnonymous(app core.App, principalID, dataSourceID string, values map[string]any, anonymous *bool) error {
	if anonymous == nil {
		return nil
	}
	_, configured := values["leafenForm"]
	if !configured && !*anonymous {
		return nil
	}
	form := mcpViewFormConfiguration(values)
	if !configured {
		questions, err := loadFormStartQuestions(app, principalID, dataSourceID, values)
		if err != nil {
			return err
		}
		form.Questions = questions
	}
	form.Anonymous = nil
	if *anonymous {
		form.Anonymous = anonymous
	}
	encoded, err := json.Marshal(form)
	value := map[string]any{}
	if err == nil {
		err = json.Unmarshal(encoded, &value)
	}
	values["leafenForm"] = value
	return err
}
