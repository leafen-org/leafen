package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a link or a site shows is its graph, which every public read goes by,
// so a page left there that has no place in it stays open to anyone. Until
// 1.0.1 a page unlinked, moved or put in the trash while a large site's pages
// were still being taken in could leave the rest of the pages under it there,
// and nothing came by them again. Each start therefore asks once of every page
// in a live graph whether it belongs there, as the upkeep asks of one page
// (publicShareGraphBelongsSQL), and takes out those that don't, and those that
// don't without them, in one step. It writes only where it finds some, and a
// data folder brought back from an old backup is put right by it alike.

// dropPublicShareGraphStrays takes the pages that don't belong in them out of
// the live graphs.
func dropPublicShareGraphStrays(ctx context.Context, app core.App) error {
	links := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_public_share_links}} WHERE [[enabled]] = 1 ORDER BY [[id]]`).
		WithContext(ctx).Column(&links); err != nil {
		return err
	}
	for _, linkID := range links {
		strays, err := publicShareGraphStrays(ctx, app, linkID)
		if err == nil && len(strays) > 0 {
			err = runGuardedTransaction(app, "public share strays", func(txApp core.App) error {
				for {
					strays, err := publicShareGraphStrays(ctx, txApp, linkID)
					if err != nil || len(strays) == 0 {
						return err
					}
					encoded, err := json.Marshal(strays)
					if err != nil {
						return err
					}
					if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_public_share_graph_memberships}}
						WHERE [[share_link_id]] = {:linkId} AND [[page_id]] IN (SELECT [[value]] FROM json_each({:strays}))`).
						WithContext(ctx).Bind(dbx.Params{"linkId": linkID, "strays": string(encoded)}).Execute(); err != nil {
						return err
					}
				}
			})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// publicShareGraphStrays are the pages in a live link's graph that don't belong
// in it as it stands.
func publicShareGraphStrays(ctx context.Context, app core.App, linkID string) ([]string, error) {
	link, found, err := loadPublicShareGraphLink(ctx, app, linkID)
	if err != nil || !found || !link.Enabled {
		return nil, err
	}
	strays := []string{}
	err = app.DB().NewQuery(`
		SELECT [[page]].[[id]] FROM {{leafen_public_share_graph_memberships}} [[member]]
		CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[member]].[[page_id]]
		WHERE [[member]].[[share_link_id]] = {:linkId} AND [[member]].[[source_revision]] = {:revision}
			AND [[member]].[[page_id]] != {:rootPageId} AND NOT ` + publicShareGraphBelongsSQL("[[page]]") + `
	`).WithContext(ctx).Bind(dbx.Params{
		"linkId": linkID, "revision": link.SourceRevision, "rootPageId": link.RootPageID, "rootContainerId": link.RootContainerID,
		"workspaceId": link.WorkspaceID, "ownerId": link.OwnerID,
	}).Column(&strays)
	return strays, err
}
