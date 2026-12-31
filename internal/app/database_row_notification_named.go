package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person put in a database item's property is told they were named, and the
// notice holds to it: taken out of the property — put there by mistake, or
// the task given to someone else — they have it no more, read or not, in the
// inbox, its counts, the archive or a mail still to be sent, as a mention
// deleted from a page's text (notification_inbox.go notificationShownSQL).
// What was sent already isn't called back. It stayed before, its line naming
// nobody, or whoever has the task now.

// personPropertyShownSQL holds a person property's notice to the property
// still naming the person, by the value's primary key. One whose property or
// item is gone keeps its words (databasePersonLinesNow).
func personPropertyShownSQL(notification string) string {
	outer := notification
	if outer == "" {
		outer = "{{leafen_notifications}}."
	}
	return "(" + outer + "[[activity_key]] NOT LIKE '" + databasePersonActivityPrefix + "%' OR EXISTS (" +
		"SELECT 1 FROM {{leafen_database_row_values}} [[shown_value]] " +
		"WHERE [[shown_value]].[[row_id]] = " + outer + "[[block_id]] " +
		"AND instr(" + outer + "[[activity_key]], ':' || [[shown_value]].[[property_id]] || ':') > 0 " +
		"AND instr([[shown_value]].[[value]], '\"' || " + outer + "[[user_id]] || '\"') > 0) OR NOT EXISTS (" +
		"SELECT 1 FROM {{leafen_database_rows}} [[shown_row]] JOIN {{leafen_database_properties}} [[shown_property]] " +
		"ON [[shown_property]].[[data_source_id]] = [[shown_row]].[[data_source_id]] " +
		"WHERE [[shown_row]].[[id]] = " + outer + "[[block_id]] " +
		"AND instr(" + outer + "[[activity_key]], ':' || [[shown_property]].[[id]] || ':') > 0))"
}

// noteUnnamedPeople has the open inboxes of the people a change took out of a
// person property read again.
func noteUnnamedPeople(app core.App, plan databaseRowNotificationPlan) {
	people := make([]string, 0, len(plan.Unnamed))
	for _, userID := range plan.Unnamed {
		if userID != plan.ActorID && !notionBotUserIDShape(userID) && !peopleValueInviteeIDShape(userID) {
			people = append(people, userID)
		}
	}
	noteInboxesOf(app, plan.WorkspaceID, people)
}

// takeEarlierPersonNotices takes away the notices of the same people in the
// same properties of the same items from before they were taken out of them:
// put there again, each is told of it once, not by every time before too.
func takeEarlierPersonNotices(app core.App, workspaceID string, projections []productNotificationProjection) error {
	type named struct {
		User string `json:"user"`
		Key  string `json:"key"`
		From string `json:"from"`
		To   string `json:"to"`
	}
	again := []named{}
	for _, projection := range projections {
		rest, found := strings.CutPrefix(projection.ActivityKey, databasePersonActivityPrefix)
		parts := strings.SplitN(rest, ":", 3)
		if !found || len(parts) < 3 {
			continue
		}
		// "database-person:<item>:<property>:", and the first key past those it begins.
		of := databasePersonActivityPrefix + parts[0] + ":" + parts[1]
		again = append(again, named{User: projection.UserID, Key: projection.ActivityKey, From: of + ":", To: of + ";"})
	}
	if len(again) == 0 {
		return nil
	}
	encoded, err := json.Marshal(again)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		DELETE FROM {{leafen_notifications}} WHERE [[id]] IN (
			SELECT [[earlier]].[[id]] FROM json_each({:again}) AS [[named]]
			JOIN {{leafen_notifications}} [[earlier]] ON [[earlier]].[[workspace_id]] = {:workspaceId}
				AND [[earlier]].[[user_id]] = json_extract([[named]].[[value]], '$.user')
				AND [[earlier]].[[activity_key]] >= json_extract([[named]].[[value]], '$.from')
				AND [[earlier]].[[activity_key]] < json_extract([[named]].[[value]], '$.to')
			WHERE [[earlier]].[[activity_key]] != json_extract([[named]].[[value]], '$.key')
		)
	`).Bind(dbx.Params{"again": string(encoded), "workspaceId": workspaceID}).Execute()
	return err
}
