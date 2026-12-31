package app

import (
	"context"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

func init() { pagesBringIn.Offer = offerPages }

// offerPages says what of a page, a database or a workspace would go and what
// stays behind, read through as it is packed: what is told before a
// link is made is what goes in it.
func offerPages(ctx context.Context, by account.Identity, thing bringin.Thing, shapeOnly, public bool) (bringin.Offer, error) {
	offer := bringin.Offer{Shape: true}
	err := readTakenPages(ctx, by, thing, shapeOnly, public, func(taken *takenPages) error {
		given := map[string]string{}
		whole, err := taken.readThrough(func(userID string) string {
			if given[userID] == "" && len(given) < bringin.RolesMost {
				given[userID] = "r" + strconv.Itoa(len(given)+1)
			}
			return given[userID]
		})
		if err != nil {
			return err
		}
		defer whole.files.files.Close()
		offer.Title, offer.Goes = taken.title, whole.goes()
		if taken.payload.Scope.Kind == workspaceExportScopeWorkspace {
			// Its name is for its sharer to call the link by, and goes no other way.
			if err := taken.app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": taken.workspaceID()}).Row(&offer.Title); err != nil {
				return err
			}
			if whole.held.stays["privatePages"], err = taken.ownPrivatePages(); err != nil {
				return err
			}
		}
		offer.Stays = takenCounts([]string{"privatePages", "rows", "people", "comments", "suggestions", "webhooks", "appSteps", "appBlocks", "relations", "automations", "closed"}, whole.held.stays)
		for _, id := range whole.people.met {
			if role := given[id]; role != "" {
				offer.Roles = append(offer.Roles, bringin.OfferedRole{Role: bringin.Role{ID: role, Name: whole.people.names[id]}, UserID: id})
			}
		}
		// Without its rows it is the same where no database is in it.
		offer.Shape = shapeOnly || whole.counts[workspaceExportItemDataSource] > 0
		return nil
	})
	return offer, takenRefusal(err)
}

// ownPrivatePages is how many private pages of its sharer's stay as their
// workspace goes, which takes its teamspaces' pages alone. That anyone else has
// some isn't said.
func (taken *takenPages) ownPrivatePages() (count int, err error) {
	err = taken.app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_pages}} AS [[page]]
		WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[teamspace_id]] = '' AND [[page]].[[data_source_id]] = ''
			AND [[page]].[[notion_import_staging]] = FALSE AND ` + workspaceExportOwnPageSQL("[[page]]") + `
			AND ` + pageOutOfTrashPathSQL("[[page]].[[id]]")).
		Bind(dbx.Params{"workspaceId": taken.workspaceID(), "actorId": taken.job.Owner}).Row(&count)
	return count, err
}
