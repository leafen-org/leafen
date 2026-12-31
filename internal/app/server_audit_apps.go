package app

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// What an administrator does to the installed apps, and the server by itself,
// is in the server audit log a line for each (account.Administered), an app
// on the app platform's and a page plugin's in the same words: which app and
// version, what of it changed from what to what, and which of its parts were
// opened or left shut. A line of any setting names the agent it came through.

// serverAuditDetails is what a line says beside before and after, as the
// log's details column keeps it.
type serverAuditDetails struct {
	// Through is the name of the agent, or the app, the change came through,
	// as it was called then; "" for the administrator's own press.
	Through string `json:"through,omitempty"`
	// CommandLine says the change was made from the server's command line,
	// where Leafen knows no one to name.
	CommandLine bool `json:"commandLine,omitempty"`
	// FirstSetup says the change was made in the server's first setup, before
	// it had anyone to name: "screen", or "agent" for an agent with the
	// screen's restore code.
	FirstSetup string          `json:"firstSetup,omitempty"`
	App        *serverAuditApp `json:"app,omitempty"`
	// Unsent is how much of each kind waited to go outside in the backup a
	// restore brought back, and stays unsent (settleUnsent).
	Unsent map[string]int `json:"unsent,omitempty"`
	// HandedOn is what a deleted account owned and who took each over.
	HandedOn []serverAuditHandedOn `json:"handedOn,omitempty"`
}

// serverAuditHandedOn is a workspace or an organization by the name it had,
// and the account that took it over, named as the line is read.
type serverAuditHandedOn struct {
	Name string `json:"name"`
	ToID string `json:"toId"`
}

type serverAuditApp struct {
	ID      string            `json:"id"`
	Names   map[string]string `json:"names,omitempty"`
	Version string            `json:"version,omitempty"`
	Plugin  bool              `json:"plugin,omitempty"`
	// Of are the things the line is about, each by language.
	Of []map[string]string `json:"of,omitempty"`
	// Organization is an organization's ID, named as it is called when the line is read.
	Organization string   `json:"organization,omitempty"`
	Who          string   `json:"who,omitempty"`
	Opened       []string `json:"opened,omitempty"`
	Shut         []string `json:"shut,omitempty"`
}

const (
	// What an app's maker wrote is kept no longer than this in a line, a name
	// in as many languages as take serverAuditNamesBytes, and as many parts.
	serverAuditNameRunes  = 100
	serverAuditNamesBytes = 2048
	serverAuditPartsMost  = 60
	serverAuditThingsMost = 20
)

// serverAuditNames are an app's names as a line keeps them: each on one line
// and cut short, in English and Korean first where not all of them fit.
func serverAuditNames(names map[string]string) map[string]string {
	kept, left := map[string]string{}, serverAuditNamesBytes
	languages := slices.SortedFunc(maps.Keys(names), func(one, other string) int {
		first := func(language string) int { return slices.Index([]string{"ko", "en"}, language) }
		return cmp.Or(first(other)-first(one), strings.Compare(one, other))
	})
	for _, language := range languages {
		name := serverAuditName(names[language])
		if left -= len(language) + len(name) + len(`"":"",`); name == "" || left < 0 {
			continue
		}
		kept[language] = name
	}
	return kept
}

func serverAuditName(name string) string {
	runes := []rune(strings.Join(strings.Fields(name), " "))
	if len(runes) > serverAuditNameRunes {
		return string(runes[:serverAuditNameRunes-1]) + "…"
	}
	return string(runes)
}

func serverAuditParts(parts []string) []string {
	kept := []string{}
	for _, part := range parts[:min(len(parts), serverAuditPartsMost)] {
		kept = append(kept, serverAuditName(part))
	}
	return kept
}

// serverAuditThings are the names of the things a line is about.
func serverAuditThings(things []map[string]string) []map[string]string {
	kept := []map[string]string{}
	for _, names := range things[:min(len(things), serverAuditThingsMost)] {
		if names = serverAuditNames(names); len(names) > 0 {
			kept = append(kept, names)
		}
	}
	return kept
}

// kept is the details as the column has them, "" for a line that has none.
func (details serverAuditDetails) kept() string {
	if details.Through == "" && details.App == nil && !details.CommandLine && details.FirstSetup == "" && len(details.Unsent) == 0 && len(details.HandedOn) == 0 {
		return ""
	}
	raw, _ := json.Marshal(details)
	return string(raw)
}

// serverAuditThrough is the details of a line about anything but an app: the
// agent the change came through, read of the call the app writes for
// (pageHistoryConnectionOf), as an organization's audit line names it.
func serverAuditThrough(app core.App) string {
	return serverAuditDetails{Through: serverAuditAgent(app)}.kept()
}

func serverAuditAgent(app core.App) string {
	connection := pageHistoryConnectionOf(app)
	if pageHistoryConnectionKind(connection.ID) == "" {
		return ""
	}
	return connection.Name
}

// recordAdministered keeps the line of what was done to an app, through the
// agent named.
func recordAdministered(app core.App, line account.Administered, through string) error {
	details := serverAuditDetails{Through: through, App: serverAuditAppOf(line)}
	return insertServerAuditDetails(app, line.By, string(line.What), line.From, line.To, details.kept())
}

// serverAuditAppOf is the app a line is of as its details keep it, nil for a line of none.
func serverAuditAppOf(line account.Administered) *serverAuditApp {
	if line.App.ID == "" {
		return nil
	}
	return &serverAuditApp{ID: serverAuditName(line.App.ID), Names: serverAuditNames(line.App.Names), Version: serverAuditName(line.App.Version), Plugin: line.App.Plugin,
		Of: serverAuditThings(line.Of), Organization: line.Organization, Who: line.Who, Opened: serverAuditParts(line.Opened), Shut: serverAuditParts(line.Shut)}
}

// noteServiceAdministered is what a service beside the documents keeps its
// lines by (account.Checks.NoteAdministered): the change came through the
// connection whose key the request of ctx carried, where it is one of the
// person's who did it.
func noteServiceAdministered(ctx context.Context, app core.App, line account.Administered) error {
	return recordAdministered(app, line, administeredThrough(ctx, app, line.By))
}

// administeredThrough is the name of the agent a service's request does
// something for an administrator through, "" for their own.
func administeredThrough(ctx context.Context, app core.App, by string) string {
	if identity, known := account.FromContext(ctx); known && by == identity.UserID {
		return serverAuditAgentOf(app, identity)
	}
	return ""
}

// serverAuditAgentOf is the name of the agent whose key a service's request
// carried, "" for a person's own.
func serverAuditAgentOf(app core.App, identity account.Identity) (name string) {
	if !identity.Key() {
		return ""
	}
	// dropped read: the agent's name alone; unread, the line says an agent did it all the same
	_ = app.DB().NewQuery(`SELECT [[client_name]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": identity.ConnectionID}).Row(&name)
	return pageHistoryConnectionLabel(name, "MCP")
}

// insertServerAuditDetails keeps one line of the server audit log's changes,
// its revision its own moment (each such line is one change): the next
// one where another of its kind has that very moment.
func insertServerAuditDetails(app core.App, actorID, field, from, to, details string) (err error) {
	now := time.Now().UTC()
	for after := range int64(3) {
		if _, err = app.DB().Insert(serverAuditEventsTable, dbx.Params{
			"id": core.GenerateDefaultRandomId(), "actor_id": actorID, "revision": now.UnixMicro() + after, "field": field,
			"from_value": from, "to_value": to, "details": details, "created_at": now.UnixMilli(),
		}).Execute(); err == nil {
			return nil
		}
	}
	return err
}

// readAdministered puts what a line says beside before and after in the
// answer, an app's name in the reader's language.
func readAdministered(app core.App, item *administratorAuditEvent, kept, language string) {
	details := serverAuditDetails{}
	if kept == "" || json.Unmarshal([]byte(kept), &details) != nil {
		return
	}
	item.Through, item.CommandLine, item.FirstSetup, item.Unsent = details.Through, details.CommandLine, details.FirstSetup, details.Unsent
	for _, each := range details.HandedOn {
		item.HandedOn = append(item.HandedOn, administratorAuditHandedOn{Name: each.Name, ToID: each.ToID, ToName: userDisplayName(app, each.ToID, true)})
	}
	if details.App == nil {
		return
	}
	about := details.App
	of := []string{}
	for _, names := range about.Of {
		of = append(of, serverAuditNameIn(names, language))
	}
	if about.Organization != "" {
		name := ""
		// dropped read: the name alone; unread, or the organization gone, the line says the rest
		_ = app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_organizations}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": about.Organization}).Row(&name)
		if name != "" {
			of = append(of, name)
		}
	}
	item.App = &administratorAuditApp{ID: about.ID, Name: cmp.Or(serverAuditNameIn(about.Names, language), about.ID), Version: about.Version,
		Plugin: about.Plugin, Of: of, Who: about.Who, From: item.FromValue, To: item.ToValue, Opened: about.Opened, Shut: about.Shut}
	// A window from before these lines shows what it doesn't know by before
	// and after alone, and an agent may read no further: they name the app.
	said := append([]string{item.App.Name}, of...)
	if item.ToValue != "" {
		said = append(said, item.ToValue)
	}
	item.ToValue = strings.Join(said, " · ")
}

// serverAuditNameIn is a name in a language, else in its primary language,
// in English, or in the first it has.
func serverAuditNameIn(names map[string]string, language string) string {
	primary, _, _ := strings.Cut(language, "-")
	for _, each := range append([]string{language, primary, accountLanguageEn}, slices.Sorted(maps.Keys(names))...) {
		if name := names[each]; name != "" {
			return name
		}
	}
	return ""
}
