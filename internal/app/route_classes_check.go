package app

import (
	"fmt"
	"log"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// checkRouteClasses names, as the server starts, each native route it
// registered — and each a packaged client's own server adds, which only the
// desktop app's server registers (localOwnerRoutesChecked) — without its
// class (routeClasses), with two, or with one a key
// can't meet — a route keys reach without a person (userKeyPlacePublic)
// whose class asks for one — and then each without its key rule
// (user_key_*_routes.go), each leafen_operations lists that its groups' data
// puts in no group (checkNativeOperationGroupRoutes) and each a key asks its
// person about with no words to ask in (checkAskedActionNames). A development build stops there, so a route is
// classified before it is merged, not found later; a release build starts,
// refusing a route with no class (admitRouteClass) and leaving one with no
// key rule to the person's own permission (userKeyUnclassifiedRule).
func checkRouteClasses(app core.App, group any) error {
	routes := localOwnerRoutesChecked(nativeRoutes(group))
	unclassified, keyless := []string{}, []string{}
	for _, route := range routes {
		class := routeClassOf(route.Method, route.Path)
		if class == routeUnclassified {
			unclassified = append(unclassified, route.Method+" "+route.Path)
			continue
		}
		rule, named := userKeyRuleOfRoute(route.Method, route.Path)
		if named && rule.place == userKeyPlacePublic && class != routePublic && class != routeOwnCredential {
			keyless = append(keyless, route.Method+" "+route.Path)
		}
	}
	problems := []string{}
	if len(unclassified) > 0 {
		problems = append(problems, fmt.Sprintf("%d native routes have no class: %s", len(unclassified), strings.Join(unclassified, ", ")))
	}
	if twice := slices.Sorted(slices.Values(routeClassesGivenTwice)); len(twice) > 0 {
		problems = append(problems, fmt.Sprintf("%d native routes have two classes: %s", len(twice), strings.Join(twice, ", ")))
	}
	if len(keyless) > 0 {
		problems = append(problems, fmt.Sprintf("%d native routes keys reach without a person ask for one by their class: %s",
			len(keyless), strings.Join(keyless, ", ")))
	}
	if len(problems) > 0 {
		if unclassifiedRoutesStopStart {
			return fmt.Errorf("give each native route one class in route_classes_*.go: %s", strings.Join(problems, "; "))
		}
		log.Printf("leafen: give each native route one class in route_classes_*.go; a route with no class is refused: %s",
			strings.Join(problems, "; "))
		app.Logger().Error("leafen native routes not classified", "problems", problems)
	}
	if err := checkUnclassifiedKeyRoutes(app, routes); err != nil {
		return err
	}
	if err := checkNativeOperationGroupRoutes(app, routes); err != nil {
		return err
	}
	return checkAskedActionNames(app, routes)
}
