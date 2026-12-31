package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

func init() { pagesBringIn.Stands = pagesStand }

// How what is shared stands is told by the counts the server keeps of its
// changes, without reading any of it: the workspace's own
// (leafen_workspace_content_revisions), which move with every page, block,
// item, view and word in it, and beside them each table a part is made from
// whose changes move neither — who sees a property, what an automation does,
// a site and what it shows. A table read for a part has to be in one of the
// two.
//
// So a change anywhere in the workspace has the part made again, which then is
// the same if it wasn't of what goes; a mark of the pages' own alone would miss
// what no one thought of. What a link gave is given on until less of it may be
// had, which is looked over once a count moved (pages_bring_in_reach.go).

// takenStamps are those tables' changes, each a query of one line: how many
// there are, and what of them changes with each change.
type takenStamps []string

var takenMark = takenStamps{
	`SELECT json_array([[revision]], [[page_list_revision]]) FROM {{leafen_workspace_content_revisions}} WHERE [[workspace_id]] = {:workspace}`,
	// Every page's place and shares, whoever is in what, on the whole server.
	`SELECT [[revision]] FROM {{leafen_access_revision}} WHERE [[singleton]] = 'access'`,
	`SELECT json_array(COUNT(*), MAX([[updated_at]])) FROM {{leafen_database_page_rules}} WHERE [[workspace_id]] = {:workspace}`,
	`SELECT json_group_array(json_array([[id]], [[disable_publishing]], [[disable_export]], [[deleted_at]])) FROM
		(SELECT * FROM {{leafen_teamspaces}} WHERE [[workspace_id]] = {:workspace} ORDER BY [[id]])`,
	// A property's rule, and whom it lets by.
	`SELECT json_group_array(json_array([[data_source_id]], [[property_id]], [[default_level]])) FROM
		(SELECT * FROM {{leafen_database_property_access}} WHERE [[workspace_id]] = {:workspace} ORDER BY [[data_source_id]], [[property_id]])`,
	`SELECT json_group_array(json_array([[data_source_id]], [[property_id]], [[principal_type]], [[principal_id]], [[level]])) FROM
		(SELECT * FROM {{leafen_database_property_access_exceptions}} WHERE [[workspace_id]] = {:workspace}
			ORDER BY [[data_source_id]], [[property_id]], [[principal_type]], [[principal_id]])`,
	// What is in the trash, or waits there to go for good.
	`SELECT json_array(COUNT(*), MAX([[trashed_at]])) FROM {{leafen_database_row_trash}} WHERE [[workspace_id]] = {:workspace}`,
	`SELECT json_array(COUNT(*), MAX([[deleted_at]])) FROM {{leafen_database_property_trash}} WHERE [[workspace_id]] = {:workspace}`,
	`SELECT json_array(COUNT(*), MAX([[deleted_at]])) FROM {{leafen_deleted_databases}} WHERE [[workspace_id]] = {:workspace}`,
	`SELECT json_array(COUNT(*), MAX([[unlinked_at]])) FROM {{leafen_page_share_unlinks}} WHERE [[workspace_id]] = {:workspace}`,
	// A site whose visitors see it, and what it shows them.
	`SELECT json_array([[link]].[[enabled]], [[link]].[[source_revision]], [[link]].[[root_page_id]], [[link]].[[root_container_id]], [[site]].[[published]])
		FROM {{leafen_public_share_links}} AS [[link]] JOIN {{leafen_public_sites}} AS [[site]] ON [[site]].[[share_link_id]] = [[link]].[[id]] WHERE [[link]].[[id]] = {:link}`,
	`SELECT json_array(COUNT(*), MAX([[updated_at]])) FROM {{leafen_public_share_graph_memberships}} WHERE [[share_link_id]] = {:link} AND [[state]] = 'complete'`,
	`SELECT json_group_array(json_array([[id]], [[revision]], [[status]], [[updated]])) FROM
		(SELECT * FROM {{leafen_database_automation_definitions}} WHERE [[workspace_id]] = {:workspace} ORDER BY [[id]])`,
	`SELECT json_group_array(json_array([[data_source_id]], [[revision]], [[updated]])) FROM
		(SELECT * FROM {{leafen_database_dependency_bindings}} WHERE [[workspace_id]] = {:workspace} ORDER BY [[data_source_id]])`,
	`SELECT json_group_array(json_array([[data_source_id]], [[revision]], [[updated_at]])) FROM
		(SELECT * FROM {{leafen_database_sprints}} WHERE [[workspace_id]] = {:workspace} ORDER BY [[data_source_id]])`,
	`SELECT json_array(COUNT(*), MAX([[updated_at]])) FROM {{leafen_custom_emojis}} WHERE [[workspace_id]] = {:workspace}`,
	// How an item's page is set, and a template's: its font, its width, its
	// archive. An item's icon moves the workspace's count, these don't.
	`SELECT json_array(COUNT(*), TOTAL([[authority_revision]])) FROM {{leafen_database_row_pages}} WHERE [[workspace_id]] = {:workspace}`,
	`SELECT json_group_array(json_array([[page]].[[id]], [[page]].[[font]], [[page]].[[small_text]], [[page]].[[full_width]], [[page]].[[cover]], [[page]].[[cover_position]],
			[[page]].[[table_of_contents_display]], [[page]].[[inline_comments_display]], [[page]].[[updated]]))
		FROM (SELECT * FROM {{leafen_database_templates}} WHERE [[workspace_id]] = {:workspace} ORDER BY [[id]]) AS [[template]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[template]].[[id]]`,
	// A file that has arrived since, and one a page names that is gone.
	`SELECT json_array(COUNT(*), MAX([[created]])) FROM {{leafen_files}} WHERE [[workspace]] = {:workspace}`,
	`SELECT COUNT(*) FROM {{leafen_file_uploads}} WHERE [[workspace_id]] = {:workspace} AND [[status]] != 'completed' AND [[file_id]] != ''`,
	`SELECT COUNT(*) FROM {{leafen_file_references}} AS [[named]] WHERE [[named]].[[workspace_id]] = {:workspace}
		AND NOT EXISTS (SELECT 1 FROM {{leafen_files}} WHERE [[id]] = [[named]].[[file_id]])`,
	// Whose account a text's ID is.
	`SELECT json_array(COUNT(*), MAX([[created]])) FROM {{users}}`,
}

// stamp is what the tables say now.
func (stamps takenStamps) stamp(app core.App, params dbx.Params, into []string) ([]string, error) {
	for _, query := range stamps {
		said := []string{}
		if err := queryColumn(app.DB().NewQuery(query).Bind(params), &said); err != nil {
			return nil, err
		}
		into = append(into, strings.Join(said, "\x00"))
	}
	return into, nil
}

func takenDigest(parts []string) string {
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x01")))
	return hex.EncodeToString(digest[:16])
}

// pagesStand says how a page, a database or a workspace stands now.
func pagesStand(ctx context.Context, by account.Identity, thing bringin.Thing) (bringin.Standing, error) {
	running, workspaceID, scope, err := sharedPages(thing)
	if err != nil {
		return bringin.Standing{}, err
	}
	// What is being typed on its open pages counts once it is stored, and is
	// packed so.
	storeWorkspaceRoomsTyping(ctx, running, workspaceID)
	stands := bringin.Standing{}
	err = runReadSnapshot(ctx, running, func(app core.App) error {
		taken := newTakenPages(ctx, running, app, by, workspaceID, scope)
		if err := taken.allowed(by.UserID); err != nil {
			return err
		}
		site, shown, err := taken.siteShown()
		if err != nil {
			return err
		}
		stands.Public = shown
		mark, err := takenMark.stamp(app, dbx.Params{"workspace": workspaceID, "link": site.SourcePublicLinkID}, []string{site.SourcePublicLinkID})
		if err != nil {
			return err
		}
		language, err := serverTextLanguageIn(context.Background(), app, by.UserID)
		if err != nil {
			return err
		}
		mark = append(append(mark, language, ReleaseVersion()), slices.Sorted(maps.Keys(serverOwnAddresses(running)))...)
		stands.Mark = takenDigest(mark)
		return nil
	})
	if err != nil {
		return bringin.Standing{}, err
	}
	if stands.Reach, err = takenReachOf(ctx, running, by, thing, stands.Mark); err != nil {
		return bringin.Standing{}, err
	}
	stands.Mark = takenDigest([]string{stands.Mark, stands.Reach})
	return stands, nil
}

// pagesShownOnSite is whether a site shows the web a page or a database now,
// as Standing's Public says it, whoever shares it: read by app, which may be a
// change under way. Nothing else that is shared is on a site.
func pagesShownOnSite(app core.App, thing bringin.Thing) (bool, error) {
	if thing.Kind != bringin.KindPage {
		return false, nil
	}
	workspaceID, scope, err := takenPagesScope(app, thing)
	if refusal := (*bringin.Refusal)(nil); errors.As(err, &refusal) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	pageID := scope.TargetID
	if scope.Kind == workspaceExportScopeDatabase {
		if err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": scope.TargetID}).Row(&pageID); err != nil {
			return false, err
		}
	}
	taken := newTakenPages(context.Background(), app, app, account.Identity{}, workspaceID, scope)
	taken.scope = workspaceExportScopeAuthorization{Workspace: workspaceAuthorization{WorkspaceID: workspaceID}, PageID: pageID}
	_, shown, err := taken.siteShown()
	return shown, err
}
