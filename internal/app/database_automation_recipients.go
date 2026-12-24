package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// automationRecipientsHere are the people a notification names who have an
// inbox here, each once. A connection's bot (notion_people_value_bots.go) has
// none, nor someone brought and not paired yet
// (imported_people_mapping_settings.go), nor someone invited who hasn't come
// in (people_value_invitees.go): the others are sent to, and they are too
// once they are here. One who has come in is their account at once, before
// what names them is turned (people_value_invitee_turning.go).
func automationRecipientsHere(app core.App, workspaceID string, ids []string) ([]string, error) {
	invitees, err := loadPeopleValueInvitees(app, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	here := make([]string, 0, len(ids))
	for _, id := range ids {
		if peopleValueInviteeIDShape(id) {
			id = invitees[id].AccountID
		}
		if id != "" && !notionBotUserIDShape(id) && !validImportedPeopleSourceID(id) && !slices.Contains(here, id) {
			here = append(here, id)
		}
	}
	return here, nil
}

// automationNoticeRecipients is whom of these an automation's or a button's
// notice about the page reaches. A guest hears of a page they may open, as of
// a mention there, and otherwise nothing; with no page given, a guest is one
// of those it may reach. Whoever isn't in the workspace hears nothing either —
// they left, their account was deleted, or their invitation was taken back
// and they came to the server for something else —, as someone invited who
// hasn't come in. Naming any of them stops no one else's notice and not the
// run, which goes on as with no one named where no one is left; the step's
// own editor says who of those it names isn't notified.
func automationNoticeRecipients(app core.App, workspaceID, pageID string, ids []string) ([]string, error) {
	told := []string{}
	members, err := databaseAutomationNotificationRecipients(app, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, member := members[id]; member {
			told = append(told, id)
			continue
		}
		guest := false
		if err := app.DB().NewQuery(`SELECT ` + workspaceGuestAccountSQL("{:account}")).
			Bind(dbx.Params{"workspaceId": workspaceID, "account": id}).Row(&guest); err != nil {
			return nil, err
		}
		if !guest {
			continue
		}
		if pageID != "" {
			if _, err := authorizeCommentNotificationTarget(app, id, pageID); isPermissionDenied(err) {
				continue
			} else if err != nil {
				return nil, err
			}
		}
		told = append(told, id)
	}
	return told, nil
}
