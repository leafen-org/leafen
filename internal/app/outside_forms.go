package app

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form open to the web is a page anyone with its link reads: its title, its
// questions, what they offer to choose. So an agent that read what came from
// outside has its person asked before it opens one there (setFormAudience),
// and before it changes what one open there shows.

var outsideSaysForm = mcpWords{"웹에 연 폼에 씁니다. 링크를 아는 사람은 누구나 봅니다: %s", "Writes on a form open to the web, where anyone with its link sees it: %s"}

type openForm struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

func goesToFormVisitors(form openForm) outsideGoing {
	ko, en := outsideSaysUntitled[0], outsideSaysUntitled[1]
	if name := saidWhole(form.Name); name != "" {
		ko, en = name, name
	}
	return outsideGoing{Kind: outsideWeb, Tool: "form", Places: []string{form.ID},
		Says: mcpWords{fmt.Sprintf(outsideSaysForm[0], ko), fmt.Sprintf(outsideSaysForm[1], en)}}
}

// refuseOpeningForm is an agent's opening a form to the web.
func refuseOpeningForm(app core.App, link storedFormLink) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	view := struct {
		Name string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": link.ViewID}).One(&view); err != nil {
		return err
	}
	return goesOutside(app, goesToFormVisitors(openForm{ID: link.ID, Name: view.Name}))
}

// formsShown are the forms open to the web that an agent's changes of a
// database show on: a form's own view, and its database's name and properties,
// on whichever page the form is.
func formsShown(app core.App, operations []graphOperation) ([]outsideGoing, error) {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return nil, err
	}
	views, sources := []any{}, []any{}
	for _, operation := range operations {
		switch {
		case operation.View != nil:
			views = append(views, operation.View.ID)
		case operation.ViewUpdate != nil:
			views = append(views, operation.ViewUpdate.View.ID)
		case operation.Property != nil:
			sources = append(sources, operation.Property.DataSourceID)
		case operation.DataSource != nil:
			sources = append(sources, operation.DataSource.ID)
		}
	}
	if len(views)+len(sources) == 0 {
		return nil, nil
	}
	forms := []openForm{}
	if err := app.DB().Select("form.id", "view.name").From("leafen_form_links form").
		InnerJoin("leafen_database_views view", dbx.NewExp("[[view.id]] = [[form.view_id]]")).
		Where(dbx.And(dbx.HashExp{"form.audience": formAudienceWeb, "form.enabled": 1},
			dbx.Or(dbx.In("form.view_id", views...), dbx.In("form.data_source_id", sources...)))).
		OrderBy("form.id").All(&forms); err != nil {
		return nil, err
	}
	goings := make([]outsideGoing, len(forms))
	for index, form := range forms {
		goings[index] = goesToFormVisitors(form)
	}
	return goings, nil
}
