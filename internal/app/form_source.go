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

// loadAskedFormSource is a link's form as its respondents have it: its
// questions as their properties' types are now, without those whose property
// is deleted or a form doesn't fill in, nor those only an answer to one of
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
	live := []storedFormProperty{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[type]] FROM {{leafen_database_properties}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[data_source_id]] = {:sourceId}
			AND ` + databasePropertyNotTrashedSQL("[[id]]")).Bind(dbx.Params{
		"owner": link.Owner, "pageId": link.PageID, "sourceId": link.DataSourceID,
	}).All(&live); err != nil {
		return formSource{}, err
	}
	types := make(map[string]string, len(live))
	for _, property := range live {
		if formAsksType(property.Type, link.Audience) {
			types[property.ID] = property.Type
		}
	}
	return formSourceOf(app, link.Owner, link.PageID, view, config, formAskedOf(form, types), link.Audience)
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

// formAskedOf is the form with only the questions whose property is among
// types, by its ID, each without what is set for another type, and of those
// only the ones a condition can still bring up. A property may change type
// with a question on it: read as it was set, the form opened for no one.
func formAskedOf(form formViewConfiguration, types map[string]string) formViewConfiguration {
	typeOf := func(question formQuestion) string { return types[strings.TrimSpace(question.PropertyID)] }
	questions := make([]formQuestion, 0, len(form.Questions))
	for _, question := range form.Questions {
		if propertyType := typeOf(question); propertyType != "" {
			fitFormQuestion(&question, propertyType)
			questions = append(questions, question)
		}
	}
	groups := slices.Clone(form.ConditionGroups)
	for left := -1; left != len(questions)+len(groups); {
		left = len(questions) + len(groups)
		groups = slices.DeleteFunc(groups, func(group formConditionGroup) bool {
			at := formQuestionAt(questions, group.SourceQuestionID)
			return at < 0 || !formGroupReads(group, typeOf(questions[at]))
		})
		questions = slices.DeleteFunc(questions, func(question formQuestion) bool {
			return question.ConditionGroupID != "" && !slices.ContainsFunc(groups, func(group formConditionGroup) bool {
				return group.ID == question.ConditionGroupID
			})
		})
	}
	if len(questions) < len(form.Questions) {
		slices.SortStableFunc(questions, func(left, right formQuestion) int { return left.Position - right.Position })
		for index := range questions {
			questions[index].Position = index
		}
	}
	form.Questions, form.ConditionGroups = questions, groups
	return form
}

// formAsksType is whether a form open to the audience asks a property of the
// type: the web is asked for no one and no page of the workspace.
func formAsksType(propertyType, audience string) bool {
	return formWritablePropertyTypes[propertyType] &&
		(audience != formAudienceWeb || propertyType != graphValueTypePerson && propertyType != graphValueTypeRelation)
}

// formGroupReads is whether a condition group reads the answers of a question
// of the type: a choice's options, or a checkbox's state. One set for the
// other comes true of nothing.
func formGroupReads(group formConditionGroup, propertyType string) bool {
	switch propertyType {
	case graphValueTypeSelect, graphValueTypeMultiSelect, graphValueTypeStatus:
		return group.Checked == nil
	case graphValueTypeCheckbox:
		return len(group.OptionIDs) == 0 && group.MatchAll == nil
	}
	return false
}
