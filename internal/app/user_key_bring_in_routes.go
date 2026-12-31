package app

import (
	"cmp"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"leafen.org/leafen/internal/meant"
)

// What goes from one Leafen to another by a link, as a person's key does it
// (route_classes_bring_in.go). A link holds things of any of the person's
// workspaces, and what is brought in is theirs before it is in one, so only a
// key for all of them does it. No installed app does: a link's address opens
// what it holds by itself, and bringing in has the server reach outside.
//
// A link made, or its file made again of what is there now, gives things to
// whoever has its address, and undoing takes away what came in: its person is
// asked as their token's switch says, once the handler checked what it was
// sent. Bringing in what was chosen and opening what came in shut are asked
// every time, with no hour: an agent may have read in someone else's words to
// do it. Reading what a link holds first (POST /bring-ins) brings nothing in;
// a read-only key reads what a link would give, and no more of this than a GET.
var userKeyBringInRules = userKeyNeverApps(slices.Concat(
	[]userKeyRule{
		userKeyRoute(userKeyReads, "/public/take/{token}", userKeyScopeRead, userKeyPlacePublic, ""),
		userKeyRoute(userKeyReads, "/public/take/{token}/file", userKeyScopeRead, userKeyPlacePublic, ""),
		userKeyRoute(userKeyReads, "/public/take-at", userKeyScopeRead, userKeyPlacePublic, ""),
		userKeyRoute("GET", "/shared-list/revoked", userKeyScopeAdmin, userKeyPlacePerson, "").crossing(),
		userKeyRoute("GET", "/shared-list", userKeyScopeRead, userKeyPlacePerson, ""),
		userKeyRoute("GET", "/shared-list/{entryId}", userKeyScopeRead, userKeyPlacePerson, ""),
		userKeyRoute("GET", "/shared-list/{entryId}/pictures/{n}", userKeyScopeRead, userKeyPlacePerson, ""),
	},
	userKeyEach(func(methods, path string) userKeyRule {
		return userKeyRoute(methods, path, userKeyScopeRead, userKeyPlacePerson, "").crossing()
	},
		"GET /bring-ins", "GET /bring-ins/{bringInId}", "GET /bring-ins/{bringInId}/held", "GET /bring-ins/{bringInId}/places",
		"GET /take-links", "GET /take-links/{linkId}", "GET /take-links/{linkId}/file",
		"POST /take-links/offer",
	),
	userKeyEach(func(methods, path string) userKeyRule {
		return userKeyRoute(methods, path, userKeyScopeAdmin, userKeyPlacePerson, "").crossing()
	},
		"POST /bring-ins", "POST /bring-ins/{bringInId}/ask-administrator", "POST /take-links/{linkId}/submission", "POST /bring-ins/{bringInId}/held/close",
		"DELETE /bring-ins/{bringInId}", "DELETE /take-links/{linkId}",
	),
	userKeyEach(func(methods, path string) userKeyRule {
		return userKeyRoute(methods, path, userKeyScopeAdmin, userKeyPlacePerson, "").crossing().askedWhereItActs()
	},
		"POST /take-links", "POST /take-links/{linkId}/renew", "POST /bring-ins/{bringInId}/undo",
	),
	userKeyEach(func(methods, path string) userKeyRule {
		return userKeyRoute(methods, path, userKeyScopeAdmin, userKeyPlacePerson, "").crossing().askedEveryTime().askedWhereItActs()
	},
		"POST /bring-ins/{bringInId}/start", "POST /bring-ins/{bringInId}/held/open",
	),
	[]userKeyRule{
		userKeyRoute(userKeyReads, "/pages/{pageId}/held-things", userKeyScopeRead, userKeyPlacePageParam, "pageId"),
		userKeyRoute("POST", "/pages/{pageId}/held-things/open", userKeyScopeContent, userKeyPlacePageParam, "pageId").askedEveryTime().askedWhereItActs(),
	},
))

// mcpTakeLinkHeld is a link the person made, by the title its takers see.
func mcpTakeLinkHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	return namer.kept(id, mcpHeldKept{table: takeLinksTable, name: "title", made: "created",
		shown: `[[held]].[[owner]] = {:person}`, among: `[[twin]].[[owner]] = {:person}`}, nil)
}

// mcpBringInHeld is what the person brought in, by what it calls itself, or
// where it is from.
func mcpBringInHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	row := struct {
		Title  string `db:"title"`
		Origin string `db:"from_origin"`
	}{}
	// dropped read: fails closed, as the namer's reads do.
	if err := namer.app.DB().NewQuery(`SELECT CASE WHEN json_valid([[about_json]]) THEN COALESCE(json_extract([[about_json]], '$.title'), '') ELSE '' END AS [[title]],
			[[from_origin]] FROM {{leafen_bring_ins}} WHERE [[id]] = {:id} AND [[owner]] = {:person}`).
		Bind(dbx.Params{"id": id, "person": namer.personID}).One(&row); err != nil {
		return "", false
	}
	name := meant.OneLine(cmp.Or(row.Title, row.Origin), mcpHeldNameMost)
	return name, name != ""
}
