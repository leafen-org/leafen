package app

import (
	"encoding/json"
	"maps"
	"slices"
)

// A form as someone sets it up under the properties' access rules: it goes on
// asking whoever answers it of a property closed to who sets it up, who reads
// it without that question and without the conditions that go by its answer
// (settings_as_shown.go), and whose saves leave them as they are
// (settings_as_written.go).

// form is formShown for a form as it is read.
func (sight *settingsSight) form(form formViewConfiguration) (formViewConfiguration, error) {
	if sight == nil {
		return form, nil
	}
	whole, err := settingObject(form)
	if err != nil {
		return form, err
	}
	questions, _ := whole.(map[string]any)
	shown, omitted, err := formShown(questions, func(question any) (bool, error) { return sight.closed(question, "", unnamed) })
	if err != nil || !omitted {
		return form, err
	}
	encoded, err := json.Marshal(shown)
	if err != nil {
		return form, err
	}
	read := formViewConfiguration{}
	return read, json.Unmarshal(encoded, &read)
}

// formShown is a form without the questions of a closed property, those left
// numbered in their order as a form's are, and without the condition groups
// that go by an answer to one, their own questions asked as they stand.
func formShown(form map[string]any, closed func(any) (bool, error)) (map[string]any, bool, error) {
	questions, gone := []any{}, map[string]bool{}
	for _, question := range formQuestionsInOrder(form) {
		if is, err := closed(question); err != nil {
			return form, false, err
		} else if is {
			gone[formPart(question, "id")] = true
		} else {
			questions = append(questions, question)
		}
	}
	if len(gone) == 0 {
		return form, false, nil
	}
	shown := maps.Clone(form)
	groups, _ := form["conditionGroups"].([]any)
	left := slices.DeleteFunc(slices.Clone(groups), func(group any) bool { return gone[formPart(group, "sourceQuestionId")] })
	if shown["conditionGroups"] = left; len(left) == 0 {
		delete(shown, "conditionGroups")
	}
	for index, raw := range questions {
		question, _ := raw.(map[string]any)
		question = maps.Clone(question)
		question["position"] = float64(index)
		if group := formPart(raw, "conditionGroupId"); group != "" && !slices.ContainsFunc(left, isFormPart(group)) {
			delete(question, "conditionGroupId")
		}
		questions[index] = question
	}
	shown["questions"] = questions
	return shown, true, nil
}

// formKept is a form as written with the questions closed to the writer put
// back, each at its place, and the condition groups that go by them, but not
// those of a group they took out.
func formKept(form, stored map[string]any, closed func(any) bool) map[string]any {
	kept, gone := formQuestionsInOrder(stored), map[string]bool{}
	for _, question := range kept {
		if closed(question) {
			gone[formPart(question, "id")] = true
		}
	}
	questions, groups := formQuestionsInOrder(form), []any{}
	written, _ := form["conditionGroups"].([]any)
	groups = append(groups, written...)
	storedGroups, _ := stored["conditionGroups"].([]any)
	back := map[string]bool{}
	for _, group := range storedGroups {
		if id := formPart(group, "id"); gone[formPart(group, "sourceQuestionId")] && !slices.ContainsFunc(groups, isFormPart(id)) {
			groups, back[id] = append(groups, group), true
		}
	}
	for _, question := range kept {
		id, group := formPart(question, "id"), formPart(question, "conditionGroupId")
		at := slices.IndexFunc(questions, isFormPart(id))
		if at >= 0 && back[group] && formPart(questions[at], "conditionGroupId") == "" {
			grouped := maps.Clone(questions[at].(map[string]any))
			grouped["conditionGroupId"], questions[at] = group, grouped
		}
		if at >= 0 || !gone[id] || group != "" && !slices.ContainsFunc(groups, isFormPart(group)) {
			continue
		}
		questions = slices.Insert(questions, min(formQuestionPlace(question), len(questions)), question)
	}
	for index, raw := range questions {
		question, _ := raw.(map[string]any)
		question = maps.Clone(question)
		question["position"], questions[index] = float64(index), question
	}
	next := maps.Clone(form)
	next["questions"] = questions
	if len(groups) > 0 {
		next["conditionGroups"] = groups
	}
	return next
}

// formPart is a field of a form's question or condition group.
func formPart(part any, field string) string {
	object, _ := part.(map[string]any)
	return mapString(object, field)
}

func isFormPart(id string) func(any) bool {
	return func(part any) bool { return formPart(part, "id") == id }
}

func formQuestionPlace(question any) int {
	object, _ := question.(map[string]any)
	position, _ := object["position"].(float64)
	return int(position)
}

// formQuestionsInOrder are a form's questions by their places.
func formQuestionsInOrder(form map[string]any) []any {
	questions := []any{}
	listed, _ := form["questions"].([]any)
	for _, question := range listed {
		if _, ok := question.(map[string]any); ok {
			questions = append(questions, question)
		}
	}
	slices.SortStableFunc(questions, func(left, right any) int { return formQuestionPlace(left) - formQuestionPlace(right) })
	return questions
}
