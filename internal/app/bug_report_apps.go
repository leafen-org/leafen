package app

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bugreport"
)

// A problem in an installed app is reported to the app's own makers, not to
// Leafen: in its repository, which this server names as the catalog or the
// release it was installed from has it — an agent that looked for one would
// find a fork, or another app of the name —, and where that isn't known
// nowhere public, but to the administrator who installed it. An app or a page
// plugin is told of only to those who may use it, over a connection that
// reaches it, and to an administrator's connection of the administration's.

// bugReportBy is whose agent drafts a report, connected to the server at
// address: over Leafen's own endpoint with authority, nil on a service's own.
type bugReportBy struct {
	userID, address string
	authority       *mcpAuthority
}

// administers says whether the connection may do what administers the server.
func (by bugReportBy) administers(app core.App) bool {
	if by.authority == nil || by.authority.Scope < userKeyScopeAdmin || !serviceAgentToolsReached(app, *by.authority) {
		return false
	}
	administrator, err := isAdministrator(app, by.userID)
	return err == nil && administrator // dropped read: whose standing can't be read is told of what anyone is
}

// bugReportAppsMost is how many apps a draft lists to choose from.
const bugReportAppsMost = 40

// bugReportApps are the installed apps and page plugins the report may be of.
func bugReportApps(ctx context.Context, app core.App, by bugReportBy) []bugreport.InstalledApp {
	if by.userID == "" {
		return nil
	}
	all := by.administers(app)
	apps, err := bugReportPlugins(app, by, all)
	if err != nil {
		app.Logger().Warn("the page plugins a report may be of couldn't be read", "error", err)
	}
	if by.authority == nil || serviceAgentToolsReached(app, *by.authority) {
		for _, service := range servicesOn() {
			if service.AppsReported != nil && serviceAnswers(ctx, service) {
				apps = append(apps, service.AppsReported(ctx, by.userID, all)...)
			}
		}
	}
	return apps
}

// bugReportAppNamed are the apps a report's app names: by its name in an
// address or its id, else by what it is called in any language.
func bugReportAppNamed(apps []bugreport.InstalledApp, named string) []bugreport.InstalledApp {
	named = strings.Join(strings.Fields(named), " ")
	if named == "" {
		return nil
	}
	is := func(name string) bool { return strings.EqualFold(strings.Join(strings.Fields(name), " "), named) }
	if found := bugReportAppsWhere(apps, func(each bugreport.InstalledApp) bool { return is(each.Slug) || is(each.ID) }); len(found) > 0 {
		return found
	}
	return bugReportAppsWhere(apps, func(each bugreport.InstalledApp) bool { return slices.ContainsFunc(each.Names, is) })
}

func bugReportAppsWhere(apps []bugreport.InstalledApp, is func(bugreport.InstalledApp) bool) []bugreport.InstalledApp {
	found := []bugreport.InstalledApp{}
	for _, each := range apps {
		if is(each) {
			found = append(found, each)
		}
	}
	return found
}

// bugReportAppsListed are apps as a draft names them, by the name in an
// address, or the id where two share it.
func bugReportAppsListed(apps []bugreport.InstalledApp) []bugreport.ReportedApp {
	listed := []bugreport.ReportedApp{}
	for _, each := range apps[:min(len(apps), bugReportAppsMost)] {
		same := bugReportAppsWhere(apps, func(other bugreport.InstalledApp) bool { return strings.EqualFold(other.Slug, each.Slug) })
		listed = append(listed, bugReportAppSaid(each, len(same) > 1))
	}
	return listed
}

const bugReportAppNameMost = 80

// bugReportAppSaid is an app as a draft names it, byID for one whose name in an address is another's too.
func bugReportAppSaid(each bugreport.InstalledApp, byID bool) bugreport.ReportedApp {
	said := bugreport.ReportedApp{App: each.Slug, Name: appOneLine(each.Name, bugReportAppNameMost), Version: each.Version,
		Maker: appOneLine(each.Maker, bugReportAppNameMost), MakerURL: each.MakerURL}
	if byID {
		said.App = each.ID
	}
	return said
}

// bugReportSubject is what a report is of: Leafen itself, where of is nil,
// or an installed app.
type bugReportSubject struct {
	service string
	of      *bugreport.ReportedApp
	// known says the app is one the person's connection reaches, and
	// several that more than one is called so.
	known, several bool
	// choose are the apps it may be of, where which isn't said.
	choose []bugreport.ReportedApp
	place  bugReportPlace
	// apps are all the person's connection reaches, whichever it is of.
	apps []bugreport.InstalledApp
	// security is where a weakness in it goes instead, "" for the administrator.
	security string
}

// bugReportSubjectOf reads what a report is of from the app and the part of
// Leafen the agent names. A part of Leafen given as the app is that part, and
// an app given as the part is the app: neither sends the report elsewhere.
func bugReportSubjectOf(ctx context.Context, app core.App, by bugReportBy, input bugreport.Input) bugReportSubject {
	apps := bugReportApps(ctx, app, by)
	named, part := strings.TrimSpace(input.App), bugReportPart(input.Service)
	if named == "" && part == bugReportPartOther && len(bugReportAppNamed(apps, input.Service)) > 0 {
		named = strings.TrimSpace(input.Service)
	}
	found := bugReportAppNamed(apps, named)
	if named != "" && len(found) == 0 {
		if given := bugReportPart(named); given != bugReportPartOther {
			named, part = "", given
		}
	}
	subject := bugReportSubject{service: part, place: bugReportLeafens, apps: apps, security: bugReportLeafens.security()}
	if named == "" {
		// A service's own endpoint is that service's: it lists no apps.
		if by.authority != nil && (part == "" || part == bugReportPartApps || part == bugReportPartOther) {
			subject.choose = bugReportAppsListed(apps)
		}
		return subject
	}
	subject.service, subject.place, subject.security = "", "", ""
	switch len(found) {
	case 0:
		subject.of = &bugreport.ReportedApp{App: appOneLine(named, bugReportAppNameMost)}
		if by.authority != nil {
			subject.choose = bugReportAppsListed(apps)
		}
	case 1:
		said := bugReportAppSaid(found[0], false)
		subject.of, subject.known = &said, true
		subject.place = bugReportPlaceOf(found[0].Repository)
		switch {
		case found[0].Reviewed:
			subject.security = bugReportLeafens.security()
		case subject.place != "":
			subject.security = subject.place.security()
		}
		if subject.place == bugReportLeafens {
			subject.service = bugReportPartApps
		}
	default:
		subject.of, subject.several = &bugreport.ReportedApp{App: appOneLine(named, bugReportAppNameMost)}, true
		subject.choose = bugReportAppsListed(found)
	}
	return subject
}

// line names the app in a report's body, with its version.
func (subject bugReportSubject) line() string {
	if subject.of == nil {
		return ""
	}
	if subject.of.Name == "" {
		return subject.of.App
	}
	return strings.TrimSpace(subject.of.Name+" "+subject.of.Version) + " (" + subject.of.App + ")"
}

// unsaid are the apps a report's words name whose repository isn't known,
// where the report goes somewhere public: a company's own, perhaps, whose name
// GitHub isn't asked about and the person is told of before anything is posted.
func (subject bugReportSubject) unsaid(words ...string) []string {
	if subject.place == "" {
		return nil
	}
	text, unsaid := bugReportPlainWords(strings.Join(words, "\n")), []string{}
	for _, each := range subject.apps {
		names := append([]string{each.Slug}, each.Names...)
		if bugReportPlaceOf(each.Repository) == "" && slices.ContainsFunc(names, func(name string) bool { return bugReportNames(text, name) }) {
			unsaid = append(unsaid, appOneLine(each.Name, bugReportAppNameMost))
		}
	}
	return unsaid
}

func bugReportPlainWords(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// bugReportNames says whether plain words name an app so called: not as a part
// of a longer word, though what a language writes onto a name may follow it.
// One called as a part of Leafen is can't be told from that part.
func bugReportNames(text, name string) bool {
	name = bugReportPlainWords(name)
	if len([]rune(name)) < 2 || bugReportPart(name) != bugReportPartOther {
		return false
	}
	return regexp.MustCompile(`(?:^|[^a-z0-9])` + regexp.QuoteMeta(name) + `(?:[^a-z0-9]|$)`).MatchString(text)
}
