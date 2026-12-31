package app

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// Who elsewhere reads what is in a workspace is answered here alone. Each kind
// of record that has someone elsewhere read something is a door, and is a line
// of outsideDoors; whatever asks — of words on a page or in a database, a file a
// page shows, the names a workspace goes by, where a page moves — asks readsAt
// or doorsSQL, so a door made later is counted everywhere once it is a line
// there. One that isn't is written in with nobody asked. The drive's and the
// messenger's records are theirs, each with one such place of its own
// (outside_doors.go of the one, outside_readers.go of the other's store).

// The kinds of doors, by how whoever comes by one is told of.
const (
	doorWeb        = "web"        // anyone on the web
	doorTaken      = "taken"      // whoever has a link that gives it as it is now
	doorInvites    = "invites"    // whoever has a link that brings guests in
	doorPerson     = "person"     // a guest, or someone invited to be one
	doorConnection = "connection" // a connection of the workspace that reaches it
)

// What a door opens: a page with those under it, a database with its items, by
// its own ID or its block's, or what is in a workspace's teamspaces.
const (
	doorOnPage      = "page"
	doorOnDatabase  = "database"
	doorOnWorkspace = "workspace"
)

// outsideDoor is one kind of record that opens something to someone elsewhere:
// the table it is kept in, and all of a scope it opens now.
type outsideDoor struct {
	record, kind string
	opens        func(doorScope) []doorLine
}

// doorLine is a query of a door's, in parts: what each of its lines opens (a
// kind of thing and its ID), the place whoever comes by it is told apart by, what
// that is called, and when it ends, nothing for never.
type doorLine struct{ what, thing, place, name, ends, from string }

// doorScope is what is asked about, in SQL: a workspace, and of it the pages and
// databases these queries give the IDs of, "" for all. shared are those whose
// sharing holds there; under are all it is under, one kept apart from the
// sharing above it too.
type doorScope struct{ workspace, shared, under string }

func (in doorScope) has(thing string) string   { return oneOfSQL(thing, in.shared) }
func (in doorScope) holds(thing string) string { return oneOfSQL(thing, in.under) }

func oneOfSQL(column, ids string) string {
	if ids == "" {
		return ""
	}
	return ` AND ` + column + ` IN (` + ids + `)`
}

var outsideDoors = []outsideDoor{
	// A page's web link, or a database's of its own.
	{"leafen_public_share_links", doorWeb, func(in doorScope) []doorLine {
		line := publicRootLine("[[link]]", `{{leafen_public_share_links}} [[link]] WHERE [[link]].[[web_enabled]] = 1`, in)
		line.ends = `[[link]].[[expires_at]]`
		return []doorLine{line}
	}},
	// Either published as a site, which is turned on and off apart from the web
	// link and doesn't end as that does (public_site_state.go).
	{"leafen_public_sites", doorWeb, func(in doorScope) []doorLine {
		return []doorLine{publicRootLine("[[site]]", `{{leafen_public_sites}} [[site]] WHERE [[site]].[[published]] = 1`, in)}
	}},
	// A link other Leafens take things by that gives them as they are now
	// (take_links_gift.go); one that gives what they were as it was made gives
	// nothing written since.
	{"leafen_take_links", doorTaken, func(in doorScope) []doorLine {
		const id, kind = `json_extract([[taken]].[[value]], '$.id')`, `json_extract([[taken]].[[value]], '$.kind')`
		of := func(what, thing string) doorLine {
			return doorLine{what: what, thing: id, place: `[[link]].[[id]]`, name: `[[link]].[[title]]`,
				from: `{{leafen_take_links}} [[link]], json_each([[link]].[[things_json]]) [[taken]]
					WHERE [[link]].[[follows]] = '` + string(takeLinkFollowing) + `' AND [[link]].[[state]] != 'off' AND ` + kind + ` = '` + thing + `'`}
		}
		one, whole := of(pageOrDatabaseSQL(id), bringin.KindPage), of(`'`+doorOnWorkspace+`'`, bringin.KindWorkspace)
		// It gives all its maker reads there, what no one else is shared too.
		one.from += in.holds(id) + ` AND COALESCE((SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = ` + id + `),
			(SELECT [[workspace_id]] FROM {{leafen_data_sources}} WHERE [[id]] = ` + id + `),
			(SELECT [[workspace_id]] FROM {{leafen_database_containers}} WHERE [[id]] = ` + id + `)) = ` + in.workspace
		whole.from += ` AND ` + id + ` = ` + in.workspace
		return []doorLine{one, whole}
	}},
	// A link that brings guests in to pages, while it still does: whom it is for
	// reads them once they come, as someone invited by address does.
	{"leafen_page_guest_links", doorInvites, func(in doorScope) []doorLine {
		return []doorLine{{what: `'` + doorOnPage + `'`, thing: `[[named]].[[value]]`, place: `[[link]].[[id]]`, name: pageTitleSQL("[[named]].[[value]]"),
			from: `{{leafen_page_guest_links}} [[link]], json_each([[link]].[[page_ids]]) [[named]]
				WHERE [[link]].[[workspace_id]] = ` + in.workspace + ` AND ` + pageGuestLinkUsable + in.has("[[named]].[[value]]")}}
	}},
	{"leafen_page_permissions", doorPerson, func(in doorScope) []doorLine {
		return []doorLine{sharedLine("{{leafen_page_permissions}}", doorOnPage, "[[permission]].[[page_id]]", in)}
	}},
	// A database shared by itself, apart from its page (database_share_access.go).
	{"leafen_database_shares", doorPerson, func(in doorScope) []doorLine {
		return []doorLine{sharedLine("{{leafen_database_shares}}", doorOnDatabase, "[[permission]].[[container_id]]", in)}
	}},
	// What a connection reaches is a list of its own, of pages and databases
	// (page_notion_connections.go).
	{"leafen_notion_oauth_grant_resources", doorConnection, func(in doorScope) []doorLine {
		const id = `[[listed]].[[resource_id]]`
		return []doorLine{{what: pageOrDatabaseSQL(id), thing: id, place: `[[grant]].[[id]]`, name: `[[grant]].[[client_name]]`,
			from: `{{leafen_notion_oauth_grants}} [[grant]] JOIN {{leafen_notion_oauth_grant_resources}} [[listed]] ON [[listed]].[[grant_id]] = [[grant]].[[id]]
				WHERE [[grant]].[[workspace_id]] = ` + in.workspace + ` AND [[grant]].[[status]] = 'active'` + in.has(id)}}
	}},
}

// publicRootLine is what a public record bound so opens: its page, or the one
// database of it that it is of.
func publicRootLine(record, from string, in doorScope) doorLine {
	root := `CASE ` + record + `.[[root_container_id]] WHEN '' THEN ` + record + `.[[root_page_id]] ELSE ` + record + `.[[root_container_id]] END`
	return doorLine{what: `CASE ` + record + `.[[root_container_id]] WHEN '' THEN '` + doorOnPage + `' ELSE '` + doorOnDatabase + `' END`, thing: root, place: root,
		name: pageTitleSQL(record + ".[[root_page_id]]"), from: from + ` AND ` + record + `.[[workspace_id]] = ` + in.workspace + in.has(root)}
}

// sharedLine is whom a table of shares names who are no members of its
// workspace, as the share window names them and tells them apart.
func sharedLine(table, what, thing string, in doorScope) doorLine {
	return doorLine{what: `'` + what + `'`, thing: thing, place: `COALESCE(NULLIF(` + publicMutationPrincipalEmailSQL + `,''), [[permission]].[[principal_id]])`, name: publicMutationPrincipalLabelSQL,
		from: table + ` [[permission]] ` + publicMutationPrincipalJoinsSQL + `
			WHERE [[permission]].[[workspace_id]] = ` + in.workspace + ` AND [[permission]].[[principal_type]] IN ('user','email')` + in.has(thing) + ` AND ` + publicMutationPrincipalGuestSQL}
}

func pageOrDatabaseSQL(id string) string {
	return `CASE WHEN EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = ` + id + `) THEN '` + doorOnPage + `' ELSE '` + doorOnDatabase + `' END`
}

func pageTitleSQL(id string) string {
	return `COALESCE((SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = ` + id + `), '')`
}

// doorsSQL is a query of all that doors of some kinds open of a scope, a line
// for each thing. It is bound to now, in milliseconds.
func doorsSQL(in doorScope, kinds ...string) string {
	queries := []string{}
	for _, door := range outsideDoors {
		if !slices.Contains(kinds, door.kind) {
			continue
		}
		for _, line := range door.opens(in) {
			ends := line.ends
			if ends == "" {
				ends = `''`
			}
			queries = append(queries, `SELECT '`+door.kind+`' AS [[door]], `+line.what+` AS [[what]], `+line.thing+` AS [[thing]],
				`+line.place+` AS [[place]], `+line.name+` AS [[name]], `+ends+` AS [[ends]] FROM `+line.from)
		}
	}
	return strings.Join(queries, ` UNION ALL `)
}

var allDoors = []string{doorWeb, doorTaken, doorInvites, doorPerson, doorConnection}

// outsideReader is one door something is read by elsewhere.
type outsideReader struct {
	Door  string `db:"door"`
	What  string `db:"what"`
	Thing string `db:"thing"`
	Place string `db:"place"`
	Name  string `db:"name"`
	Ends  string `db:"ends"`
}

// writtenAt is where something is written: a page and those above it whose
// sharing it takes, the nearest first (loadPageAccessAncestorIDs); databases, by
// their own IDs or their blocks'; and whether it is at the top of a teamspace,
// with no page above it.
type writtenAt struct {
	pages, databases []string
	inTeamspace      bool
}

// databasesHoldingSQL are the databases some pages are items of and some given
// ones, each by its own ID and by its block's.
func databasesHoldingSQL(pages, given string) string {
	sources := `SELECT [[value]] FROM json_each(` + given + `) UNION SELECT [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]] IN (` + pages + `)
		UNION SELECT [[data_source_id]] FROM {{leafen_database_container_sources}} WHERE [[container_id]] IN (SELECT [[value]] FROM json_each(` + given + `))`
	return sources + ` UNION SELECT [[container_id]] FROM {{leafen_database_container_sources}} WHERE [[data_source_id]] IN (` + sources + `)`
}

// readsAt are the doors it is read by elsewhere: the page's own and those of the
// pages above it, those of the databases it is in, and of the workspace where it
// goes with its teamspaces.
func readsAt(app core.App, workspaceID string, at writtenAt, kinds ...string) ([]outsideReader, error) {
	if len(at.pages)+len(at.databases) == 0 && !at.inTeamspace {
		return nil, nil
	}
	if len(kinds) == 0 {
		kinds = allDoors
	}
	const pages, above = `SELECT [[value]] FROM json_each({:pages})`, `SELECT [[id]] FROM [[above]]`
	found := []outsideReader{}
	if err := app.DB().NewQuery(`WITH RECURSIVE [[above]]([[id]]) AS (` + pages + `
				UNION SELECT ` + pageAncestryParentSQL("[[page]]") + ` FROM [[above]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[above]].[[id]]),
			[[shared]]([[id]]) AS (` + pages + ` UNION ` + databasesHoldingSQL(pages, "{:databases}") + `),
			[[under]]([[id]]) AS (` + above + ` UNION ` + databasesHoldingSQL(above, "{:databases}") + `)
		SELECT DISTINCT * FROM (` + doorsSQL(doorScope{workspace: "{:workspace}", shared: `SELECT [[id]] FROM [[shared]]`, under: `SELECT [[id]] FROM [[under]]`}, kinds...) + `)
		WHERE [[what]] != '` + doorOnWorkspace + `' OR {:teamspace} OR EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[teamspace_id]] != '' AND [[id]] IN (` + above + `))
		ORDER BY [[door]], [[name]], [[place]]`).
		Bind(dbx.Params{"workspace": workspaceID, "pages": listedIDs(at.pages), "databases": listedIDs(at.databases), "teamspace": at.inTeamspace, "now": time.Now().UnixMilli()}).
		All(&found); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	return slices.DeleteFunc(found, func(reader outsideReader) bool { return publicVisibilityExpired(reader.Ends, now) }), nil
}

// listedIDs is IDs as a query reads them (json_each), none for none.
func listedIDs(ids []string) string {
	// dropped error: a list of strings always encodes
	list, _ := json.Marshal(append([]string{}, ids...))
	return string(list)
}

// readersGained are those of next who read nothing by now.
func readersGained(now, next []outsideReader) []outsideReader {
	return slices.DeleteFunc(slices.Clone(next), func(reader outsideReader) bool {
		return slices.ContainsFunc(now, func(had outsideReader) bool {
			return had.Door == reader.Door && (had.Place == reader.Place || had.Door == doorWeb)
		})
	})
}

// linksGivingNow are the links that give one of a service's things, of a kind it
// shares, as it is now (account.Checks.GivenNow).
func linksGivingNow(app core.App, kind string, ids []string) ([]account.OutsidePlace, error) {
	links := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	err := app.DB().NewQuery(`SELECT DISTINCT [[link]].[[id]], [[link]].[[title]] FROM {{leafen_take_links}} [[link]], json_each([[link]].[[things_json]]) [[taken]]
		WHERE [[link]].[[follows]] = {:now} AND [[link]].[[state]] != 'off' AND json_extract([[taken]].[[value]], '$.kind') = {:kind}
			AND json_extract([[taken]].[[value]], '$.id') IN (SELECT [[value]] FROM json_each({:ids})) ORDER BY [[link]].[[id]]`).
		Bind(dbx.Params{"now": string(takeLinkFollowing), "kind": kind, "ids": listedIDs(ids)}).All(&links)
	places := make([]account.OutsidePlace, 0, len(links))
	for _, link := range links {
		places = append(places, account.OutsidePlace{ID: link.ID, Name: link.Title, Taken: true})
	}
	return places, err
}
