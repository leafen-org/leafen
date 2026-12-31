package app

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's own share window has a "게시" tab, with the same rows as a
// page's — address, site style, indexing, duplicating as a template, "게시
// 취소" and "사이트 보기" — and the blue dot beside the tab while it is
// published. It
// publishes the database alone (public_database_root.go) through a page's
// publishing (public_site_state.go): its site and the link serving it are
// made, changed and taken down as a page's are, with the page holding it as
// their root, named by the database. Its site lists no page shortcuts: a
// database has no pages under it to list but its rows.

// loadPublicDatabaseSite reads the site a database published alone has, or
// had, on its page.
func loadPublicDatabaseSite(app core.App, pageID, containerID string) (storedPublicMutationSite, bool, error) {
	site := storedPublicMutationSite{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[root_page_id]],[[share_link_id]],[[slug]],[[title]],[[description]],
			[[theme]],[[show_breadcrumbs]],[[show_search]],[[show_branding]],[[navigation_page_ids]],[[published]]
		FROM {{leafen_public_sites}} WHERE [[root_page_id]] = {:pageId} AND [[root_container_id]] = {:containerId}
		ORDER BY [[id]] LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "containerId": containerID}), &site)
	return site, found, err
}

// publicDatabaseSiteState puts the database's site in its share window, the
// words its head gives it while it has none of its own: Leafen's sentence
// for a page without words, a database's among them.
func publicDatabaseSiteState(app core.App, pageID, containerID string, state *publicMutationState) error {
	site, found, err := loadPublicDatabaseSite(app, pageID, containerID)
	if err != nil || !found {
		return err
	}
	if state.Site, err = projectPublicMutationSite(app, site); err == nil && site.Published {
		state.Site.DefaultDescription = publicHeadDefaultDescription
		state.Published, state.SitePath = state.PublishingAllowed, pagesAddress("/site/"+url.PathEscape(site.Slug))
	}
	return err
}

// applyDatabasePublish publishes the database alone, changes its site or
// takes it down, for someone with full access to it, under the rules a
// page's publishing keeps: the organization's and the teamspace's.
func applyDatabasePublish(ctx context.Context, app core.App, authorization pageAuthorization, containerID string, input publicMutationInput, now time.Time) error {
	pageID := authorization.Page.Id
	site, found, err := loadPublicDatabaseSite(app, pageID, containerID)
	if err != nil {
		return err
	}
	state := storedPublicMutationState{
		WorkspaceID: authorization.Workspace.WorkspaceID, PageID: pageID, UpdatedBy: authorization.Workspace.PrincipalID,
		UpdatedAt: now.UnixMilli(), SiteID: site.ID, ShareLinkID: site.ShareLinkID,
	}
	revision := 1
	if state.ShareLinkID != "" {
		link, err := loadPublicMutationShareLink(app, state.ShareLinkID, state.WorkspaceID, pageID)
		if err != nil {
			return err
		}
		revision = link.SourceRevision + 1
	}
	if input.Action == publicMutationActionUnpublishSite {
		if !found {
			return publicMutationRefused("the database has no published site to unpublish")
		}
		err = unpublishPublicMutationSite(app, state, revision, now)
	} else if input, err = keepPublicSiteLeftOut(ctx, app, site, input); err == nil {
		err = publishDatabaseSite(app, authorization, containerID, state, input, revision, now)
	}
	if err != nil {
		return err
	}
	metadata := databaseAuditMetadata(app, authorization, containerID)
	metadata["requestId"] = input.RequestID
	return insertOrganizationAuditEvent(app, organizationAuditEvent{
		ID: securityRandomID(), OrganizationID: authorization.Workspace.Organization.OrganizationID,
		WorkspaceID: state.WorkspaceID, ActorID: state.UpdatedBy, Action: "public_mutation." + input.Action,
		TargetType: "page", TargetID: pageID, OccurredAt: now.UnixMilli(), Metadata: metadata,
	})
}

// publishDatabaseSite publishes the database's site, its graph started anew
// from its page, which takes in its rows alone (public_share_graph_upkeep.go).
func publishDatabaseSite(
	app core.App, authorization pageAuthorization, containerID string, state storedPublicMutationState,
	input publicMutationInput, revision int, now time.Time,
) error {
	if err := enforcePublicMutationPolicies(app, authorization, input); err != nil {
		return err
	}
	if live, err := publicDatabaseRootLive(app, state.PageID, containerID); err != nil {
		return err
	} else if !live {
		return publicMutationRefused("a database in the trash, or on a database's page, isn't published on its own")
	}
	if trashed, err := pageInTrashPath(app, state.PageID); err != nil {
		return err
	} else if trashed {
		return errPublicMutationInTrash
	}
	input.NavigationPageIDs = []string{}
	published, _, err := publishPublicMutationSite(app, state, input, revision, now)
	if err != nil {
		return err
	}
	if err := applyPublicSitePreview(app, published, input); err != nil {
		return err
	}
	params := dbx.Params{
		"linkId": published.ShareLinkID, "siteId": published.SiteID, "containerId": containerID, "pageId": state.PageID,
		"revision": revision, "now": now.UTC().Format(time.RFC3339Nano),
	}
	for _, statement := range []string{
		`UPDATE {{leafen_public_share_links}} SET [[root_container_id]] = {:containerId} WHERE [[id]] = {:linkId}`,
		`UPDATE {{leafen_public_sites}} SET [[root_container_id]] = {:containerId} WHERE [[id]] = {:siteId}`,
		`DELETE FROM {{leafen_public_share_graph_memberships}} WHERE [[share_link_id]] = {:linkId} AND [[source_revision]] != {:revision}`,
		`INSERT INTO {{leafen_public_share_graph_memberships}}
			([[share_link_id]],[[root_page_id]],[[page_id]],[[source_revision]],[[state]],[[updated_at]],[[position]])
		VALUES ({:linkId},{:pageId},{:pageId},{:revision},'building',{:now},'')
		ON CONFLICT ([[share_link_id]],[[page_id]]) DO NOTHING`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// databaseSiteRevision is the revision its site adds to a database's share
// window's (databaseShareRevision): when it last changed, in milliseconds.
func databaseSiteRevision(app core.App, containerID string) (int, error) {
	var revision sql.NullInt64
	err := app.DB().NewQuery(`SELECT MAX(CAST(unixepoch([[updated_at]], 'subsec') * 1000 AS INTEGER))
		FROM {{leafen_public_sites}} WHERE [[root_container_id]] = {:containerId}`).
		Bind(dbx.Params{"containerId": containerID}).Row(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return int(revision.Int64), err
}

// authorizePublicContentItemReader admits a reader to a public item listed:
// its page, or for a database's site, the database (authorizeInlineDatabase),
// at read, or at edit for a page in the trash.
func authorizePublicContentItemReader(app core.App, readerID string, item storedPublicContentItem, requirement permissionRequirement) error {
	if item.DatabaseID == "" {
		_, err := authorizePage(app, readerID, item.PageID, requirement)
		return err
	}
	_, err := authorizeInlineDatabase(app, readerID, item.PageID, item.DatabaseID, pageAccessRoleForWorkspaceRequirement(requirement))
	return err
}

// publicDatabaseItemsNamed names each database's site listed by the
// database's name, as its reader reads it, none of its page's.
func publicDatabaseItemsNamed(app core.App, readerID string, items []publicContentItem) error {
	containers := []string{}
	for _, item := range items {
		if item.DatabaseID != "" {
			containers = append(containers, item.DatabaseID)
		}
	}
	if len(containers) == 0 {
		return nil
	}
	var closer func() searchMentionCloser
	if readerID != "" {
		closer = readerCloser(app, readerID)
	}
	names, err := databaseContainerNamesFor(app, closer, containers)
	if err != nil {
		return err
	}
	for index, item := range items {
		if name, named := names[item.DatabaseID]; named && item.DatabaseID != "" {
			items[index].Title, items[index].TitleSpans = name.Title, nil
			if closer != nil {
				items[index].Title = databaseNameAsRead(closer, name.Title, name.Spans)
			}
		}
	}
	return nil
}

// unpublishDatabaseAsOwner takes a database's site down as the workspace's
// owner would in its own share window, for the server acting for them — a
// workspace moved to another server, its site taken down here — who decided
// already that they may.
func unpublishDatabaseAsOwner(app core.App, ownerID, pageID, containerID string) error {
	return app.RunInTransaction(func(txApp core.App) error {
		page, err := txApp.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return err
		}
		workspace, err := txApp.FindRecordById(workspacesCollection, page.GetString("workspace"))
		if err != nil {
			return err
		}
		authorization := pageAuthorization{Page: page, Workspace: workspaceAuthorization{
			Workspace: workspace, WorkspaceID: workspace.Id, PrincipalID: ownerID, OwnerID: workspace.GetString("owner"),
			Organization: organizationAuthorization{OrganizationID: workspace.GetString("organization"), OwnerID: workspace.GetString("owner")},
		}}
		return applyDatabasePublish(context.Background(), txApp, authorization, containerID, publicMutationInput{
			RequestID: "server-admin-public:" + newDiagnosticReference(), Action: publicMutationActionUnpublishSite,
		}, time.Now().UTC())
	})
}
