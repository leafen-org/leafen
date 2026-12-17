package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form is read whole for the people who make it, and as it is asked for its
// respondents. It keeps a question whose property went to Deleted properties,
// or was deleted for good, until someone takes the question out: its builder
// shows it as one with no property, and a property restored is asked for
// again. Its respondents aren't asked it meanwhile: the answer would go into
// a column nobody sees, and a property deleted for good left the form opening
// for nobody. So all a respondent meets — the form's page, its choices, its
// files, its answer and the copy of it — reads the form by
// loadAskedFormSource.

// loadFormSource is the form a view keeps, or the one asked to be kept there
// (requested), with the properties its questions ask for.
func loadFormSource(
	app core.App,
	owner, pageID, dataSourceID, viewID, audience string,
	requested *formViewConfiguration,
) (formSource, error) {
	view, config, err := loadStoredFormView(app, owner, pageID, dataSourceID, viewID)
	if err != nil {
		return formSource{}, err
	}
	if requested != nil {
		source, err := formSourceOf(app, owner, pageID, view, config, *requested, audience)
		if reason := refusalReason(err); reason != "" {
			return formSource{}, formInvalid("%s", reason)
		}
		return source, err
	}
	form, err := storedFormOf(config)
	if err != nil {
		return formSource{}, err
	}
	return formSourceOf(app, owner, pageID, view, config, form, audience)
}

// loadAskedFormSource is a link's form as its respondents have it: without
// the questions whose property is deleted, nor those only an answer to one of
// them would bring up.
func loadAskedFormSource(app core.App, link storedFormLink) (formSource, error) {
	view, config, err := loadStoredFormView(app, link.Owner, link.PageID, link.DataSourceID, link.ViewID)
	if err != nil {
		return formSource{}, err
	}
	form, err := storedFormOf(config)
	if err != nil {
		return formSource{}, err
	}
	live := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_properties}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[data_source_id]] = {:sourceId}
			AND ` + databasePropertyNotTrashedSQL("[[id]]")).Bind(dbx.Params{
		"owner": link.Owner, "pageId": link.PageID, "sourceId": link.DataSourceID,
	}).Column(&live); err != nil {
		return formSource{}, err
	}
	return formSourceOf(app, link.Owner, link.PageID, view, config, formAskedOf(form, live), link.Audience)
}

func formSourceOf(
	app core.App,
	owner, pageID string,
	view storedFormView,
	config map[string]any,
	form formViewConfiguration,
	audience string,
) (formSource, error) {
	propertyIDs := make([]string, len(form.Questions))
	for index, question := range form.Questions {
		propertyIDs[index] = strings.TrimSpace(question.PropertyID)
	}
	properties, err := loadStoredFormProperties(app, owner, pageID, view.DataSourceID, propertyIDs)
	if err != nil {
		return formSource{}, err
	}
	normalized, err := validateAndNormalizeForm(form, properties, audience)
	if err != nil {
		return formSource{}, err
	}
	return formSource{View: view, ViewConfig: config, Form: normalized, Properties: properties}, nil
}

// storedFormOf is the form a view keeps.
func storedFormOf(config map[string]any) (formViewConfiguration, error) {
	form := formViewConfiguration{}
	raw, exists := config["leafenForm"]
	encoded, err := json.Marshal(raw)
	if !exists || err != nil || json.Unmarshal(encoded, &form) != nil {
		return form, errFormNotFound
	}
	return form, nil
}

// formAskedOf is the form with only the questions whose property is live, and
// of those only the ones a condition can still bring up.
func formAskedOf(form formViewConfiguration, live []string) formViewConfiguration {
	noProperty := func(question formQuestion) bool {
		return !slices.Contains(live, strings.TrimSpace(question.PropertyID))
	}
	if !slices.ContainsFunc(form.Questions, noProperty) {
		return form
	}
	questions, groups := slices.DeleteFunc(slices.Clone(form.Questions), noProperty), slices.Clone(form.ConditionGroups)
	for left := -1; left != len(questions)+len(groups); {
		left = len(questions) + len(groups)
		groups = slices.DeleteFunc(groups, func(group formConditionGroup) bool {
			return formQuestionAt(questions, group.SourceQuestionID) < 0
		})
		questions = slices.DeleteFunc(questions, func(question formQuestion) bool {
			return question.ConditionGroupID != "" && !slices.ContainsFunc(groups, func(group formConditionGroup) bool {
				return group.ID == question.ConditionGroupID
			})
		})
	}
	slices.SortStableFunc(questions, func(left, right formQuestion) int { return left.Position - right.Position })
	for index := range questions {
		questions[index].Position = index
	}
	form.Questions, form.ConditionGroups = questions, groups
	return form
}
