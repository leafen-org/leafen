package app

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// servicesEnvironment, when set, names the services on at the server's
// start, the pages with or without being named: "pages,messenger".
//
// A name in it that turns nothing on — one no service here has, or a service
// named without the one it runs on — never stops the start: the server comes
// up with the services the rest of it names, and says what it passed over
// and the names it takes, in its log as it starts
// (warnServicesSettingMistakes) and to its administrators where the services
// are listed (administratorServiceList), for as long as the setting says so.
const servicesEnvironment = "LEAFEN_SERVICES"

// servicesSetting is what servicesEnvironment says: whether it is set, and
// then the services it leaves off and what in it turned nothing on.
type servicesSetting struct {
	set      bool
	off      map[string]bool
	mistakes []administratorServicesMistake
}

// servicesFromEnvironment reads servicesEnvironment.
func servicesFromEnvironment() servicesSetting {
	value := strings.TrimSpace(os.Getenv(servicesEnvironment))
	if value == "" {
		return servicesSetting{}
	}
	written := []string{}
	for _, name := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if !slices.Contains(written, name) {
			written = append(written, name)
		}
	}
	setting := servicesSetting{set: true, off: map[string]bool{}}
	for _, service := range switchedServices() {
		if !slices.Contains(written, service.Name) {
			setting.off[service.Name] = true
		}
	}
	names := servicesSettingNames()
	for _, name := range written {
		index := slices.IndexFunc(mountedServices, func(service Service) bool { return service.Name == name })
		switch {
		case name == account.AppPages:
		case index < 0:
			setting.mistakes = append(setting.mistakes, administratorServicesMistake{Name: name, Meant: databaseSQLNearestName(name, names, true)})
		case setting.off[mountedServices[index].Needs]:
			setting.mistakes = append(setting.mistakes, administratorServicesMistake{Name: name, Needs: mountedServices[index].Needs})
		}
	}
	return setting
}

// servicesSettingNames are the names servicesEnvironment takes: the pages'
// and every service's that turns on and off.
func servicesSettingNames() []string {
	return append([]string{account.AppPages}, serviceNamesOf(switchedServices())...)
}

// warnServicesSettingMistakes says, as the server starts, which names in
// servicesEnvironment turned nothing on, for whoever runs it and reads its
// output: a service left off by a slip of a letter looks no different from
// one left off on purpose.
func warnServicesSettingMistakes(app core.App) {
	for _, mistake := range servicesFromEnvironment().mistakes {
		message := servicesMistakeWords(mistake)
		app.Logger().Warn(message)
		fmt.Println("Warning: " + message)
	}
}

func servicesMistakeWords(mistake administratorServicesMistake) string {
	if mistake.Needs != "" {
		return fmt.Sprintf("%s names %q without %q, which it runs on, so %q is off. To turn it on, name both and start the server again.",
			servicesEnvironment, mistake.Name, mistake.Needs, mistake.Name)
	}
	meant := ""
	if mistake.Meant != "" {
		meant = fmt.Sprintf(" Did you mean %q?", mistake.Meant)
	}
	return fmt.Sprintf("%s names %q, which is no service of this server, so it turned nothing on.%s The names it takes are %s; correct it and start the server again.",
		servicesEnvironment, mistake.Name, meant, strings.Join(servicesSettingNames(), ", "))
}
