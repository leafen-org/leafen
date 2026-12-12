package organization

import (
	"strconv"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A content search's file holds, after the pages as they stand now, each
// page's earlier words: every minute of its history that changed its words
// or its name, with when and by whom (leafen.PageWordsVersions), but the
// words it holds now. Without
// them, words written over — while a legal hold kept the page — were gone
// from the evidence though the page's version history still showed them.
// They are "page_version" items, matched by their words, their makers and
// their time as the other items are.

const organizationDiscoveryEntityVersions = "versions"

// organizationDiscoveryVersionPagesPerTurn bounds how many pages one turn
// reads the history of, each a replay of its own.
const organizationDiscoveryVersionPagesPerTurn = 8

// readOrganizationDiscoveryVersions reads the histories of the workspace's
// pages after the cursor, "page|version": the page it is in and the last
// version of it read, or "page|" once that page is through. Its count is
// ItemsPerTurn while pages are left, else 0, as the window reads them.
func readOrganizationDiscoveryVersions(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace,
) ([]discoveryItem, int, string, error) {
	pageID, version, through := parseOrganizationDiscoveryVersionCursor(payload.EntityCursor)
	items := []discoveryItem{}
	for turn := 0; turn < organizationDiscoveryVersionPagesPerTurn; turn++ {
		if pageID == "" || through {
			next, found, err := nextOrganizationDiscoveryVersionPage(app, workspace.ID, pageID, payload.Filter.IncludeTrashed)
			if err != nil {
				return nil, 0, "", err
			}
			if !found {
				return items, 0, "", nil
			}
			pageID, version, through = next, -1, false
		}
		room := leafen.OrganizationDiscoveryItemsPerTurn - len(items)
		if room < leafen.OrganizationDiscoveryItemsPerTurn/4 {
			break
		}
		versions, last, done, err := leafen.PageWordsVersions(app, pageID, version, room)
		if err != nil {
			return nil, 0, "", err
		}
		for _, words := range versions {
			// The words it holds now are the page's and its blocks' items already.
			if words.Current {
				continue
			}
			item := discoveryItem{
				Type: "page_version", ID: words.VersionID, OrganizationID: payload.OrganizationID,
				WorkspaceID: workspace.ID, WorkspaceName: workspace.Name, PageID: pageID,
				CustodianUserIDs: discoveryCustodians(words.ActorIDs...),
				CreatedAt:        discoveryMillis(words.CreatedAt), UpdatedAt: discoveryMillis(words.CreatedAt),
				Content: map[string]any{
					"title": words.Title, "text": words.Text, "versionCursor": words.VersionCursor,
					"through": append([]string{}, words.Connections...),
				},
			}
			if organizationDiscoveryMatches(item, payload.Filter) {
				items = append(items, item)
			}
		}
		version, through = last, done
	}
	return items, leafen.OrganizationDiscoveryItemsPerTurn, organizationDiscoveryVersionCursor(pageID, version, through), nil
}

func nextOrganizationDiscoveryVersionPage(app core.App, workspaceID, after string, includeTrashed bool) (string, bool, error) {
	ids := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]] FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[workspace]]={:workspaceId} AND [[page]].[[id]]>{:after}
			AND ({:includeTrashed}=1 OR NOT ` + leafen.PageInTrashPathSQL("[[page]].[[id]]") + `)
		ORDER BY [[page]].[[id]] LIMIT 1
	`).Bind(dbx.Params{"workspaceId": workspaceID, "after": after, "includeTrashed": includeTrashed}).Column(&ids); err != nil {
		return "", false, err
	}
	if len(ids) == 0 {
		return "", false, nil
	}
	return ids[0], true, nil
}

func organizationDiscoveryVersionCursor(pageID string, version int, through bool) string {
	if through {
		return pageID + "|"
	}
	return pageID + "|" + strconv.Itoa(version)
}

func parseOrganizationDiscoveryVersionCursor(cursor string) (string, int, bool) {
	pageID, version, found := strings.Cut(cursor, "|")
	if !found || pageID == "" {
		return "", -1, false
	}
	if version == "" {
		return pageID, -1, true
	}
	parsed, err := strconv.Atoi(version)
	if err != nil {
		return pageID, -1, true
	}
	return pageID, parsed, false
}
