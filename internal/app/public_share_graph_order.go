package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A published site's pages stand in its tree's order — each page right
// after the page it sits under, a page's sub-pages in their sidebar order,
// then the pages of its databases and wikis, each database's in its own
// order — and the site's page list and its search read them so, by one index
// (position, page ID). A member's position says it: its parent's position, a
// space, and its own place under that parent, ending in its ID, so every page
// under a page follows it before the next page beside it, however deep. The
// root's is empty. A space sorts before every character a place holds, so a
// page's own pages come before a page beside it whose place starts the same.
// Before, the position was the page's ID, and the site's search listed its
// pages in ID order.
//
// A page's place follows it: the upkeep works out a page's position each
// time it settles or expands the page, and a page or a database item put
// elsewhere among its neighbours is queued for that (migration 952's
// triggers); the pages under a page whose position changed take the new
// one in front of theirs (rekeyPublicShareGraphSubtree).

// publicShareGraphPlaceSQL is the place under its parent of the page the
// alias names: a sub-page by its sidebar position (a number, written to a
// fixed width so the text sorts as the number does), after them a
// database's or a wiki's page by its data source and its place there.
func publicShareGraphPlaceSQL(page string) string {
	return `(CASE WHEN ` + page + `.[[data_source_id]] = ''
			THEN '0' || printf('%024.6f', ` + page + `.[[position]] + 1000000000000.0)
			ELSE '1' || COALESCE((SELECT [[place_row]].[[data_source_id]] || ' ' || [[place_row]].[[position]]
				FROM {{leafen_database_rows}} [[place_row]] WHERE [[place_row]].[[id]] = ` + page + `.[[id]]), '')
		END || ' ' || ` + page + `.[[id]])`
}

// publicShareGraphPositionSQL is the position in the link {:linkId} of the
// page the alias names, under the page parent names.
func publicShareGraphPositionSQL(page, parent string) string {
	return `COALESCE((SELECT [[place_parent]].[[position]] FROM {{leafen_public_share_graph_memberships}} [[place_parent]]
			WHERE [[place_parent]].[[share_link_id]] = {:linkId} AND [[place_parent]].[[page_id]] = ` + parent + `), '')
		|| ' ' || ` + publicShareGraphPlaceSQL(page)
}

// publicShareGraphMemberSQL puts the page {:pageId} in the link {:linkId}'s
// graph at {:revision}, under the page it sits under, or gives a page there
// already its position as it is now.
func publicShareGraphMemberSQL() string {
	return `INSERT INTO {{leafen_public_share_graph_memberships}}
			([[share_link_id]], [[root_page_id]], [[page_id]], [[source_revision]], [[state]], [[updated_at]], [[position]])
		SELECT {:linkId}, {:rootPageId}, [[page]].[[id]], {:revision}, 'building', {:now},
			` + publicShareGraphPositionSQL("[[page]]", pageAncestryParentSQL("[[page]]")) + `
		FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:pageId}
		ON CONFLICT ([[share_link_id]], [[page_id]]) DO UPDATE SET [[position]] = excluded.[[position]]
			WHERE [[position]] != excluded.[[position]]`
}

// publicShareGraphMemberPosition is a page's position in a link's graph, ""
// when it isn't there.
func publicShareGraphMemberPosition(ctx context.Context, app core.App, linkID, pageID string) (string, error) {
	position := ""
	err := app.DB().NewQuery(`SELECT [[position]] FROM {{leafen_public_share_graph_memberships}}
		WHERE [[share_link_id]] = {:linkId} AND [[page_id]] = {:pageId}`).WithContext(ctx).
		Bind(dbx.Params{"linkId": linkID, "pageId": pageID}).Row(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return position, err
}

// rekeyPublicShareGraphSubtree gives the pages under a page whose position
// went from before to after the new one in front of theirs, by the order
// index, building and complete alike.
func rekeyPublicShareGraphSubtree(ctx context.Context, app core.App, linkID string, revision int, before, after string) error {
	if before == "" || before == after {
		return nil
	}
	for _, state := range []string{"building", "complete"} {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_public_share_graph_memberships}}
			SET [[position]] = {:after} || substr([[position]], {:cut})
			WHERE [[share_link_id]] = {:linkId} AND [[source_revision]] = {:revision} AND [[state]] = {:state}
				AND [[position]] >= {:from} AND [[position]] < {:to}
		`).WithContext(ctx).Bind(dbx.Params{
			"after": after, "cut": len([]rune(before)) + 1, "linkId": linkID, "revision": revision, "state": state,
			"from": before + " ", "to": before + "!",
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// dropPublicShareGraphSubtree takes a page out of a link's graph with every
// page under it at once: the pages under it follow it in the graph's order,
// so whoever has the link opens none of them from the moment it left, however
// many there are. A page put elsewhere in the graph a moment ago whose
// position is not worked out yet goes too where it stood under this one; it
// is queued already, and joins again as it is settled. One put under this
// page a moment ago is queued as well, and leaves as it is settled.
//
// A page put elsewhere or in the trash has left the graph already, by its
// table's own trigger, and its place is read from a page still under it.
func dropPublicShareGraphSubtree(ctx context.Context, app core.App, linkID, pageID string) error {
	member := struct {
		Position string `db:"position"`
		Revision int    `db:"source_revision"`
	}{}
	params, under := dbx.Params{"linkId": linkID, "pageId": pageID}, " "+pageID+" "
	found, err := queryOne(app.DB().NewQuery(`SELECT [[position]], [[source_revision]] FROM {{leafen_public_share_graph_memberships}}
		WHERE [[share_link_id]] = {:linkId} AND [[page_id]] = {:pageId}`).WithContext(ctx).Bind(params), &member)
	if err == nil && !found {
		found, err = queryOne(app.DB().NewQuery(`SELECT [[position]], [[source_revision]] FROM {{leafen_public_share_graph_memberships}}
			WHERE [[share_link_id]] = {:linkId} AND [[page_id]] IN (`+publicShareGraphChildrenSQL("{:pageId}")+`) AND instr([[position]], {:under}) > 0
			LIMIT 1`).WithContext(ctx).Bind(dbx.Params{"linkId": linkID, "pageId": pageID, "under": under}), &member)
		member.Position = member.Position[:strings.Index(member.Position+under, under)] + strings.TrimRight(under, " ")
	}
	if err != nil || !found {
		return err
	}
	// The root's position is empty, and every page follows it.
	if member.Position != "" {
		for _, state := range []string{"building", "complete"} {
			if _, err := app.DB().NewQuery(`
				DELETE FROM {{leafen_public_share_graph_memberships}}
				WHERE [[share_link_id]] = {:linkId} AND [[source_revision]] = {:revision} AND [[state]] = {:state}
					AND [[position]] >= {:from} AND [[position]] < {:to}
			`).WithContext(ctx).Bind(dbx.Params{
				"linkId": linkID, "revision": member.Revision, "state": state, "from": member.Position + " ", "to": member.Position + "!",
			}).Execute(); err != nil {
				return err
			}
		}
	}
	_, err = app.DB().NewQuery(`DELETE FROM {{leafen_public_share_graph_memberships}}
		WHERE [[share_link_id]] = {:linkId} AND [[page_id]] = {:pageId}`).WithContext(ctx).Bind(params).Execute()
	return err
}
