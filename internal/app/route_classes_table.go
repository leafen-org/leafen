package app

// routeClasses is every native route's class (route_classes.go), one table
// of the lists in route_classes_*.go; routeClassesGivenTwice names a route
// two lists classify.
var routeClasses, routeClassesGivenTwice = routeClassTable(
	routeClassesPublic, routeClassesOwnCredential, routeClassesSignedIn, routeClassesOrganization,
	routeClassesWorkspace, routeClassesPages, routeClassesAdministrator, routeClassesSSOAdministrator,
	routeClassesSSOConnection,
	routeClassesTakePublic, routeClassesTakeOwnCredential, routeClassesBringIn, routeClassesSharedListAdministrator,
)
