package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a form never set up asks, as the screen starts it (FormView's
// formForView) and as fetch and a switch an agent turns on before anyone
// set the form up read it. A form an agent or the API makes opens on its
// builder with its title's question alone, named "Title" whatever the
// property is called, as Notion's (seen 2026-11-12 for one its API made;
// its MCP's fetch names a new form's one question "Title", seen
// 2026-11-05): the view keeps leafenFormStart "title" until the form is set
// up. One made on the screen first asks whether each property after the
// title that a form offers becomes a question; its first answer asks the
// title, then each of them in the order the API lists them.

const (
	formStartConfigKey  = "leafenFormStart"
	formStartTitleAlone = "title"
)

// markFormStartTitleAlone marks a new form view an agent or the API makes to
// open with its title's question alone.
func markFormStartTitleAlone(viewType string, config map[string]any) {
	if viewType != graphViewTypeForm {
		return
	}
	if _, configured := config["leafenForm"]; !configured {
		config[formStartConfigKey] = formStartTitleAlone
	}
}

// formStartQuestions are the questions a form never set up starts with, its
// source's properties given in the order the API lists them
// (notionPublicOrderedProperties): the title's first, then — unless it starts
// with the title alone — each property a form offers, which a status isn't
// (Notion's form neither asks nor lists one, seen 2026-11-02).
func formStartQuestions(config map[string]any, ordered []notionMCPDataSourceProperty) []formQuestion {
	titleAlone := config[formStartConfigKey] == formStartTitleAlone
	ordered = slices.Clone(ordered)
	slices.SortStableFunc(ordered, func(left, right notionMCPDataSourceProperty) int {
		return boolInt(right.Type == graphValueTypeTitle) - boolInt(left.Type == graphValueTypeTitle)
	})
	questions := []formQuestion{}
	for _, property := range ordered {
		title := property.Type == graphValueTypeTitle
		if !formWritablePropertyTypes[property.Type] || property.Type == graphValueTypeStatus || titleAlone && !title {
			continue
		}
		question := mcpNewFormQuestion(notionViewProperty{ID: property.ID, Name: property.Name, NativeType: property.Type})
		if title && titleAlone {
			own := true
			question.Label, question.OwnLabel = "Title", &own
		}
		question.Position = len(questions)
		questions = append(questions, question)
	}
	return questions
}

// loadFormStartQuestions are formStartQuestions of a data source's properties.
func loadFormStartQuestions(app core.App, dataSourceID string, config map[string]any) ([]formQuestion, error) {
	properties := []notionMCPDataSourceProperty{}
	rows := []struct {
		ID   string `db:"id"`
		Type string `db:"type"`
		Name string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[type]], [[name]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:dataSource} AND ` + databasePropertyNotTrashedSQL("[[id]]") + `
		ORDER BY [[position]], [[id]]`).Bind(dbx.Params{"dataSource": dataSourceID}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		properties = append(properties, notionMCPDataSourceProperty{ID: row.ID, Type: row.Type, Name: row.Name})
	}
	ordered, err := notionPublicOrderedProperties(app, dataSourceID, properties)
	if err != nil {
		return nil, err
	}
	return formStartQuestions(config, ordered), nil
}
