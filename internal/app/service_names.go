package app

import (
	"context"
	"maps"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A service is called one thing wherever the server names it to a person —
// what a page's file opens in (service_file_openers.go), the line of a
// page's history saved through it (page_file_service_save.go), its line among
// the server's services (administrator_services.go) — and that thing is what
// the service chooser calls it on their screen: the web's words for it in
// every language it speaks (serviceScreenNames, generated from its catalogs
// by scripts/generate-mcp-screen-names.mjs). A registration's own Names win
// where it gives one; a language with neither takes its Title.

// serviceNamesFilled are a service's Names with the screens' words for it in
// each language its registration names it in none, as RegisterService keeps
// them.
func serviceNamesFilled(service Service) map[string]string {
	screens := serviceScreenNames[service.Name]
	if len(screens) == 0 {
		return service.Names
	}
	names := maps.Clone(screens)
	for language, name := range service.Names {
		if name != "" {
			names[language] = name
		}
	}
	return names
}

// serviceNameIn is what a service is called in a language ("pt-BR", "ko"):
// its name in that language, any case, else in the language without its
// region, else its Title, else its Name.
func serviceNameIn(service Service, code string) string {
	code = strings.TrimSpace(code)
	primary, _, _ := strings.Cut(code, "-")
	for _, wanted := range []string{code, primary} {
		if wanted == "" {
			continue
		}
		if named := service.Names[wanted]; named != "" {
			return named
		}
		for language, named := range service.Names {
			if named != "" && strings.EqualFold(language, wanted) {
				return named
			}
		}
	}
	return serviceCalled(service)
}

// serviceNameFor is what a person calls a service in the language they read
// Leafen in, on or off (service_switches.go); a name no service has is said
// as it is.
func serviceNameFor(ctx context.Context, app core.App, name, userID string) string {
	for _, service := range mountedServices {
		if service.Name != name {
			continue
		}
		// dropped read: names only; unread, the service's own title is used
		if code, err := accountLanguageCodeIn(ctx, app, userID); err == nil {
			return serviceNameIn(service, code)
		}
		return serviceCalled(service)
	}
	return name
}

// serviceNamesByLanguage are a service's names for a screen to pick its
// reader's language from, English among them (its Title where it has no
// English name), as an app's manifest names it.
func serviceNamesByLanguage(service Service) map[string]string {
	names := maps.Clone(service.Names)
	if names == nil {
		names = map[string]string{}
	}
	if names["en"] == "" {
		names["en"] = serviceCalled(service)
	}
	return names
}
