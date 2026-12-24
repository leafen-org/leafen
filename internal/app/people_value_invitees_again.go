package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An invitee whose account came in can be named by the invitation again: a
// version of a page from before they did is restored, a deletion made before
// is undone, or someone's window that hadn't heard of their coming writes
// it. Their register is open again then, and the runner goes over the
// workspace for them once more (people_value_invitee_turning.go).

// peopleValueInviteeIDWithin is an ID of an invitee's form anywhere in
// stored text (peopleValueInviteeIDShape).
var peopleValueInviteeIDWithin = regexp.MustCompile(`4[0-9a-f]{7}-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}`)

// peopleValueInviteeWithinSQL is, in a query, whether a column's text holds
// an ID of an invitee's form.
func peopleValueInviteeWithinSQL(column string) string {
	return `(` + column + ` GLOB '*4???????-????-8???-[89ab]???-????????????*')`
}

// inviteeNamed is an invitee a write names by the invitation, and where: the
// database whose person value names them, or a text that isn't words, such as
// a button's; neither where it mentions them.
type inviteeNamed struct{ id, dataSourceID, text string }

// turnInviteesNamedAgain has those of the workspace's invitees who came in
// turned again whom a write's words mention by the invitation.
func turnInviteesNamedAgain(app core.App, workspaceID string, ids ...string) error {
	named := []inviteeNamed{}
	for _, id := range ids {
		named = append(named, inviteeNamed{id: id})
	}
	return turnInviteesAgain(app, workspaceID, named)
}

// turnInviteesAgain has whom a write names by the invitation they came in by
// turned again, but where they wait for the workspace's owner, as what the
// runner turns does (people_rule_waits.go).
func turnInviteesAgain(app core.App, workspaceID string, named []inviteeNamed) error {
	if len(named) == 0 {
		return nil
	}
	waiting, err := loadPeopleRuleWaiting(app, workspaceID)
	if err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, one := range named {
		if waiting != nil && (one.dataSourceID != "" || one.text != "") {
			account := ""
			if err := app.DB().NewQuery(`SELECT COALESCE(MAX([[joined_user_id]]), '') FROM {{leafen_people_value_invitees}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": one.id}).Row(&account); err != nil {
				return err
			}
			person := peopleNamedHere{one.id: account}
			if len(waiting.inText(waiting.inDatabase(person, one.dataSourceID), one.text)) == 0 {
				continue
			}
		}
		ids[one.id] = true
	}
	if len(ids) == 0 {
		return nil
	}
	encoded, err := json.Marshal(slices.Sorted(maps.Keys(ids)))
	if err != nil {
		return err
	}
	written, err := app.DB().NewQuery(`UPDATE {{leafen_people_value_invitees}} SET [[converted_at]] = 0
		WHERE [[workspace_id]] = {:workspaceId} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[converted_at]] > 0`).
		Bind(dbx.Params{"workspaceId": workspaceID, "ids": string(encoded)}).Execute()
	if err != nil {
		return err
	}
	if again, err := written.RowsAffected(); err != nil || again == 0 {
		return err
	}
	notifyPeopleValueInviteeRunner(app)
	return nil
}

// turnInviteesOperationsName is turnInviteesAgain for a change's operations:
// what an undo, a revert, a copy or a paste brings with them. Whom a page's
// text mentions is told as the server reads the text
// (projectPagePersonMentions).
func turnInviteesOperationsName(app core.App, workspaceID string, operations []graphOperation) error {
	named := []inviteeNamed{}
	look := func(dataSourceID string, text []byte) {
		for _, id := range peopleValueInviteeIDWithin.FindAll(text, -1) {
			one := inviteeNamed{id: string(id), dataSourceID: dataSourceID}
			if dataSourceID == "" {
				one.text = string(text)
			}
			named = append(named, one)
		}
	}
	mentions := func(spans []graphTextSpan) {
		for _, span := range spans {
			if peopleValueInviteeIDShape(span.UserID) {
				named = append(named, inviteeNamed{id: span.UserID})
			}
		}
	}
	for _, operation := range operations {
		if operation.Block != nil {
			look("", operation.Block.Content)
		}
		if operation.Property != nil {
			look("", operation.Property.Config)
		}
		if operation.View != nil {
			look("", operation.View.Config)
		}
		if operation.DataSource != nil {
			mentions(operation.DataSource.TitleSpans)
			mentions(operation.DataSource.DescriptionSpans)
		}
		if operation.Row != nil {
			for _, value := range operation.Row.Values {
				if value.Type == graphValueTypePerson {
					look(operation.Row.DataSourceID, value.Value)
				}
				mentions(value.Spans)
			}
		}
	}
	return turnInviteesAgain(app, workspaceID, named)
}

// turnInviteesPageNames is turnInviteesAgain for what a page's restored
// version put back in its title and its blocks.
func turnInviteesPageNames(app core.App, workspaceID, pageID string) error {
	texts := []string{}
	if err := app.DB().NewQuery(`SELECT [[title_spans]] FROM {{leafen_pages}} WHERE [[id]] = {:pageId} AND ` + peopleValueInviteeWithinSQL("[[title_spans]]") + `
		UNION ALL SELECT [[content]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId} AND ` + peopleValueInviteeWithinSQL("[[content]]")).
		Bind(dbx.Params{"pageId": pageID}).Column(&texts); err != nil {
		return err
	}
	named := []inviteeNamed{}
	for _, text := range texts {
		for _, id := range peopleValueInviteeIDWithin.FindAllString(text, -1) {
			named = append(named, inviteeNamed{id: id, text: text})
		}
	}
	return turnInviteesAgain(app, workspaceID, named)
}

// goOverJoinedInviteesAgain is migration 1038's content: before it only
// person values and views' filters came to name an invitee's account, and
// the rest — mentions, to-dos, buttons, automations, formulas, boards'
// orders, templates, comments — kept the invitation, so a button told no one.
// Each invitee whose account is still here is turned once more, by the
// runner once the server is up.
func goOverJoinedInviteesAgain(app core.App) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_people_value_invitees}} SET [[converted_at]] = 0, [[scan_after]] = ''
		WHERE [[converted_at]] > 0 AND [[joined_user_id]] IN (SELECT [[id]] FROM {{users}})`).Execute()
	return err
}

func validateJoinedInviteesGoneOver(app core.App) error {
	if !app.HasTable("leafen_people_value_invitees") {
		return fmt.Errorf("joined invitees: the table leafen_people_value_invitees is missing")
	}
	return nil
}
