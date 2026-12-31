package app

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form's builder saves the form whole, as it shows it. What it shows may be
// hours behind the form the server has: two people have its builder open, or
// one changed it away from the server and the save waited on their device. So
// a save comes with the form its changes were made on (its base), and only
// what changed between the two is written, over the form as it is now: each
// setting and each field of a question on its own, the questions added, taken
// out and moved, who may answer and what they see after. What two people
// changed both is the later save's, but for words: a title, a description or
// a question two wrote at once is refused to a builder that puts both's words
// together (its base's joinsWords, web/src/lib/formWordsOver.ts), and nothing
// of the save is written until it has. Saved whole, the later took every
// question, setting and audience the other had changed back to what it was.
// A save without a base, as an app from before sends it, is written whole.

// errFormWordsChanged refuses a save whose words were typed on others than
// the form holds by now.
var errFormWordsChanged = errors.New(errorCodeFormWordsChanged)

// formWordsFields are the fields of a form, a question and what it says once
// answered that hold what someone wrote.
var formWordsFields = map[string]bool{
	"title": true, "description": true, "label": true, "checkboxLabel": true,
	"buttonLabel": true, "confirmationTitle": true, "confirmationBody": true,
}

// formSaveOverCurrent is a save with a base made one of the whole form: the
// form as it is now with what the save changed.
func formSaveOverCurrent(app core.App, owner string, input formConfigureRequest) (formConfigureRequest, error) {
	if input.Base == nil {
		return input, nil
	}
	view, config, err := loadStoredFormView(app, owner, input.PageID, input.DataSourceID, input.ViewID)
	if err != nil {
		return input, err
	}
	link, linked, err := loadStoredFormLinkByView(app, owner, input.PageID, view.ID)
	if err != nil {
		return input, err
	}
	if linked {
		if input.Audience == input.Base.Audience {
			input.Audience = link.Audience
		}
		if input.SubmitterAccess == input.Base.SubmitterAccess {
			input.SubmitterAccess = ""
		}
	}
	// A form not set up yet, or kept unreadable, takes the one saved.
	current := formViewConfiguration{}
	raw, configured := config["leafenForm"]
	encoded, err := json.Marshal(raw)
	if !configured || err != nil || json.Unmarshal(encoded, &current) != nil || current.Version != 1 {
		return input, nil
	}
	properties, err := loadDatabasePropertyRecords(app, input.PageID)
	if err != nil {
		return input, err
	}
	input.Form, err = mergeForm(input.Base.Form, input.Form, current, properties, input.Base.JoinsWords)
	return input, err
}

// formFieldsTaken are the fields that go with one a save changed: a cover
// with its place, what a question is called with whose name that is.
var formFieldsTaken = map[string][]string{
	"cover":                {"coverPosition"},
	"label":                {"syncWithPropertyName", "ownLabel"},
	"syncWithPropertyName": {"label", "ownLabel"},
	"ownLabel":             {"label", "syncWithPropertyName"},
	"required":             {"hidden"},
	"hidden":               {"required"},
}

// mergeFormFields is a form's part as it is now with each of its fields that
// differs between base and next as next has it; words the form holds others
// of by now are refused where the save joins them (joins).
func mergeFormFields[T any](base, next, current T, joins bool) (T, error) {
	var merged T
	values := [3]map[string]any{}
	for index, part := range [3]T{base, next, current} {
		encoded, err := json.Marshal(part)
		if err == nil {
			err = json.Unmarshal(encoded, &values[index])
		}
		if err != nil {
			return merged, err
		}
	}
	stored := maps.Clone(values[2])
	take := func(key string) {
		if value, has := values[1][key]; has {
			values[2][key] = value
		} else {
			delete(values[2], key)
		}
	}
	for _, side := range values[:2] {
		for key := range side {
			before, wanted, held := graphViewMergeValue(values[0], key), graphViewMergeValue(values[1], key), graphViewMergeValue(stored, key)
			if graphViewValuesEqual(before, wanted) {
				continue
			}
			if joins && formWordsFields[key] && !graphViewValuesEqual(held, before) && !graphViewValuesEqual(held, wanted) {
				return merged, errFormWordsChanged
			}
			take(key)
			for _, other := range formFieldsTaken[key] {
				take(other)
			}
		}
	}
	encoded, err := json.Marshal(values[2])
	if err == nil {
		err = json.Unmarshal(encoded, &merged)
	}
	return merged, err
}

// mergeForm is the form as it is now with what differs between base and
// next.
func mergeForm(
	base, next, current formViewConfiguration, properties map[string]databasePropertyAuthority, joins bool,
) (formViewConfiguration, error) {
	alone := func(form formViewConfiguration) formViewConfiguration {
		form.Questions, form.ConditionGroups, form.Submit = nil, nil, formSubmitConfiguration{}
		return form
	}
	merged, err := mergeFormFields(alone(base), alone(next), alone(current), joins)
	if err != nil {
		return current, err
	}
	if merged.Submit, err = mergeFormFields(base.Submit, next.Submit, current.Submit, joins); err != nil {
		return current, err
	}
	for _, questions := range []*[]formQuestion{&next.Questions, &current.Questions} {
		*questions = slices.Clone(*questions)
		slices.SortStableFunc(*questions, func(left, right formQuestion) int { return left.Position - right.Position })
	}
	questions, err := mergeFormQuestions(base.Questions, next.Questions, current.Questions, properties, joins)
	if err != nil {
		return current, err
	}
	groups, err := mergeFormConditionGroups(base.ConditionGroups, next.ConditionGroups, current.ConditionGroups, questions, properties)
	if err != nil {
		return current, err
	}
	merged.Questions, merged.ConditionGroups = layFormQuestions(base.Questions, next.Questions, questions, groups)
	return merged, nil
}

func formQuestionAt(questions []formQuestion, id string) int {
	return slices.IndexFunc(questions, func(question formQuestion) bool { return question.ID == id })
}

// mergeFormQuestions is each question now with what the save changed in it,
// without those it took out, and with those it added, last. One taken out
// meanwhile stays out, changed here or not.
func mergeFormQuestions(
	base, next, current []formQuestion, properties map[string]databasePropertyAuthority, joins bool,
) ([]formQuestion, error) {
	merged, asksHere := []formQuestion{}, map[string]string{}
	for _, question := range current {
		was, is := formQuestionAt(base, question.ID), formQuestionAt(next, question.ID)
		if is < 0 && was >= 0 {
			continue
		}
		if is >= 0 {
			// One both added changes what it differs in from one just added.
			before := newFormQuestionLike(next[is], properties)
			if was >= 0 {
				before = base[was]
			}
			var err error
			if question, err = mergeFormFields(before, next[is], question, joins && was >= 0); err != nil {
				return nil, err
			}
		}
		// One whose property was deleted for good asks nothing any more.
		if _, known := properties[question.PropertyID]; known {
			merged = append(merged, question)
		}
	}
	for _, question := range next {
		was := formQuestionAt(base, question.ID)
		if was < 0 || base[was].PropertyID != question.PropertyID {
			asksHere[question.PropertyID] = question.ID
		}
		if was < 0 && formQuestionAt(current, question.ID) < 0 {
			merged = append(merged, question)
		}
	}
	// A property is asked once: by the question that asks it since this save.
	merged = slices.DeleteFunc(merged, func(question formQuestion) bool {
		id, here := asksHere[question.PropertyID]
		return here && id != question.ID
	})
	for index := range merged {
		fitFormQuestion(&merged[index], properties[merged[index].PropertyID].Type)
	}
	return merged, nil
}

// newFormQuestionLike is the question as the builder adds it to a form, in
// step with its property's name or not as this one is.
func newFormQuestionLike(question formQuestion, properties map[string]databasePropertyAuthority) formQuestion {
	property := properties[question.PropertyID]
	added := mcpNewFormQuestion(notionViewProperty{ID: question.PropertyID, Name: property.Name, NativeType: property.Type})
	added.ID, added.SyncWithPropertyName, added.Position = question.ID, question.SyncWithPropertyName, question.Position
	added.Description, _ = property.Config["description"].(string)
	added.ConditionGroupID = ""
	return added
}

// fitFormQuestion lets go of what only a question of another kind of property
// sets: one gave the question a setting while another changed its kind.
func fitFormQuestion(question *formQuestion, kind string) {
	choice := kind == graphValueTypeSelect || kind == graphValueTypeMultiSelect || kind == graphValueTypeStatus
	if kind != graphValueTypeRichText && kind != graphValueTypeTitle {
		question.LongAnswer = nil
	}
	if kind != graphValueTypeDate {
		question.IncludeEndDate, question.IncludeTime = nil, nil
	}
	if !choice {
		question.OptionsDisplay = ""
	}
	if kind != graphValueTypeMultiSelect && kind != graphValueTypePerson && kind != graphValueTypeRelation {
		question.MaxSelections = nil
	}
	if kind != graphValueTypeCheckbox {
		question.CheckboxLabel = ""
	}
}

// mergeFormConditionGroups is each condition group now with what the save
// changed in it, without those it took out, and with those it added, while a
// question it can read is there; its choices are the ones such a question
// has.
func mergeFormConditionGroups(
	base, next, current []formConditionGroup, questions []formQuestion, properties map[string]databasePropertyAuthority,
) ([]formConditionGroup, error) {
	at := func(groups []formConditionGroup, id string) int {
		return slices.IndexFunc(groups, func(group formConditionGroup) bool { return group.ID == id })
	}
	merged := []formConditionGroup{}
	for _, group := range current {
		was, is := at(base, group.ID), at(next, group.ID)
		if is < 0 && was >= 0 {
			continue
		}
		if is >= 0 && was >= 0 {
			var err error
			if group, err = mergeFormFields(base[was], next[is], group, false); err != nil {
				return nil, err
			}
		}
		merged = append(merged, group)
	}
	for _, group := range next {
		if at(base, group.ID) < 0 && at(current, group.ID) < 0 {
			merged = append(merged, group)
		}
	}
	kept := merged[:0]
	for _, group := range merged {
		source := formQuestionAt(questions, group.SourceQuestionID)
		if source < 0 {
			continue
		}
		switch properties[questions[source].PropertyID].Type {
		case graphValueTypeSelect, graphValueTypeMultiSelect, graphValueTypeStatus:
			group.Checked = nil
		case graphValueTypeCheckbox:
			group.OptionIDs, group.MatchAll = nil, nil
		default:
			continue
		}
		kept = append(kept, group)
	}
	return kept, nil
}

// layFormQuestions puts the merged questions in order, each under the
// condition group it is in, or among the form's own where that group is gone,
// and numbers them: those the save neither added nor moved stay as they are
// now, and each it did comes after the question it was put after, where that
// one is now. A question ending up under itself, two having put each other's
// under their own, comes out of its group.
func layFormQuestions(base, next, merged []formQuestion, groups []formConditionGroup) ([]formQuestion, []formConditionGroup) {
	groupNow, groupWas, orderNow, placeWas := map[string]string{}, map[string]string{}, map[string][]string{}, map[string]int{}
	for index, question := range base {
		groupWas[question.ID], placeWas[question.ID] = question.ConditionGroupID, index
	}
	for _, question := range next {
		if _, had := placeWas[question.ID]; had {
			groupNow[question.ID] = question.ConditionGroupID
			orderNow[question.ConditionGroupID] = append(orderNow[question.ConditionGroupID], question.ID)
		}
	}
	moved := notionMigrationMoved(groupNow, groupWas, orderNow, placeWas)
	for index := range merged {
		id := merged[index].ConditionGroupID
		if !slices.ContainsFunc(groups, func(group formConditionGroup) bool { return group.ID == id }) {
			merged[index].ConditionGroupID = ""
		}
	}
	// The questions of each group in order, "" for the form's own.
	laid := map[string][]formQuestion{}
	placed := func(question formQuestion) bool {
		at := formQuestionAt(next, question.ID)
		if at < 0 {
			return false
		}
		_, had := placeWas[question.ID]
		_, isMoved := moved[question.ID]
		// Put under another group since by someone else, it stays there.
		return !had || isMoved && next[at].ConditionGroupID == question.ConditionGroupID
	}
	for _, question := range merged {
		if !placed(question) {
			laid[question.ConditionGroupID] = append(laid[question.ConditionGroupID], question)
		}
	}
	for index, asked := range next {
		at := formQuestionAt(merged, asked.ID)
		if at < 0 || !placed(merged[at]) {
			continue
		}
		beside := laid[merged[at].ConditionGroupID]
		after := -1
		for before := index - 1; before >= 0 && after < 0; before-- {
			after = formQuestionAt(beside, next[before].ID)
		}
		laid[merged[at].ConditionGroupID] = slices.Insert(beside, after+1, merged[at])
	}
	questions, conditions, done := []formQuestion{}, []formConditionGroup{}, map[string]bool{}
	var lay func(question formQuestion)
	lay = func(question formQuestion) {
		if done[question.ID] {
			return
		}
		done[question.ID] = true
		question.Position = len(questions)
		questions = append(questions, question)
		for _, group := range groups {
			if group.SourceQuestionID != question.ID {
				continue
			}
			conditions = append(conditions, group)
			for _, asked := range laid[group.ID] {
				lay(asked)
			}
		}
	}
	for _, question := range laid[""] {
		lay(question)
	}
	for _, question := range merged {
		if !done[question.ID] {
			question.ConditionGroupID = ""
			lay(question)
		}
	}
	return questions, conditions
}
