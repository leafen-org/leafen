package app

// What goes from one Leafen to another by a link (contracts/bring-in-wire.json):
// each person's own links and what they brought in, whatever workspace it came
// to, whose handlers find what is theirs; a link's own token in its address;
// what a published page's address says to anyone; and what the reviewed list
// took back, for the server's administrator (route_classes.go).
var (
	routeClassesTakePublic = routeClassesOf(routePublic, "GET /public/take-at")

	routeClassesTakeOwnCredential = routeClassesOf(routeOwnCredential,
		"GET /public/take/{token}",
		"GET /public/take/{token}/file",
	)

	routeClassesBringIn = routeClassesOf(routeSignedIn,
		"GET POST /bring-ins",
		"GET DELETE /bring-ins/{bringInId}",
		"POST /bring-ins/{bringInId}/ask-administrator",
		"GET /bring-ins/{bringInId}/held",
		"POST /bring-ins/{bringInId}/held/close",
		"POST /bring-ins/{bringInId}/held/open",
		"GET /bring-ins/{bringInId}/places",
		"POST /bring-ins/{bringInId}/start",
		"POST /bring-ins/{bringInId}/undo",
		"GET /pages/{pageId}/held-things",
		"POST /pages/{pageId}/held-things/open",
		"GET /shared-list",
		"GET /shared-list/{entryId}",
		"GET /shared-list/{entryId}/pictures/{n}",
		"GET POST /take-links",
		"POST /take-links/offer",
		"GET DELETE /take-links/{linkId}",
		"GET /take-links/{linkId}/file",
		"POST /take-links/{linkId}/renew",
		"POST /take-links/{linkId}/submission",
	)

	routeClassesSharedListAdministrator = routeClassesOf(routeAdministrator, "GET /shared-list/revoked")
)
