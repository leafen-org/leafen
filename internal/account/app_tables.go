package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// An installed app of the platform has a place of its own in each
// organization of the pages it is used in, as a page plugin has: its
// workspace, owned by the app's own account — an account that never signs
// in, named as the app — with the tables the app declares, and the people of
// that organization who use the app as its members. A locked table is the
// app's to write and its people's only to read; a hidden one is the app's
// alone. The app reads and writes there as its account, never as anyone
// else and nowhere else, and hears the changes it asked for of the pages
// and rows there. The pages keep that place: the platform reaches it only
// through AppTables.

// AppRef names an app as the pages name its place and account: its id, as
// App.ID ("app:com.example.leave"), and its names by language code, the
// one its organization reads taken, else English, else any.
type AppRef struct {
	ID   string
	Name map[string]string
}

// AppTable is a table an app declares.
type AppTable struct {
	// Key names it among the app's tables, as a page plugin's data entry
	// does: a lowercase letter, then letters, digits, - and _, 48 at most.
	Key string
	// Template is the setup file that makes it, as a page plugin's data
	// file is written: steps of Leafen's own creation calls, one of them
	// keyed Key making the table, the others its views and pages, with the
	// table's names in other languages. A later version may add columns,
	// steps and tables, locked and hidden ones too; what it no longer has
	// stays as it was made.
	Template json.RawMessage
	// Locked keeps the organization's people to reading it, Hidden keeps it
	// from them as the app's own; any other they edit as the app does.
	Locked, Hidden bool
	// PerPerson makes it for each person of the organization who uses the
	// app and let it use the pages, as their own: a private page of theirs
	// in the app's workspace holds it, named in their language, and nobody
	// else sees it — not the organization's other people, not the app's
	// account. The app reaches it only as that person (AppRequest.Person).
	// Such a table is neither locked nor hidden.
	PerPerson bool
}

// AppSpace is an app's place in one organization: its workspace, and the
// data source each of its tables was made as, by the table's key.
type AppSpace struct {
	WorkspaceID string
	Tables      map[string]string
}

// AppRequest is a request an app makes of the pages' API as its own account
// in an organization: Target is the API's address on the server
// ("/api/leafen/v1/…"), its path as it stands (PlainPath). For is the
// person's request it is made for, where there is one: its answer names the
// server by the address that request came to.
type AppRequest struct {
	Method, Target string
	Header         http.Header
	Body           []byte
	For            *http.Request
	// Person, where given, makes it as that person through the app instead,
	// in the app's place alone: its tables as the person may use them, and
	// their own tables (AppTable.PerPerson), which GET
	// /api/leafen/v1/app-data then answers too. It goes as the app's other
	// requests as a person go — what they let it do, what asks them first
	// (AppAnswer.Asks), their organization's key policy — and only for one
	// of the place's people who let the app use the pages, else
	// ErrAppNotAllowed. Yes is the question the person said yes to
	// (AppQuestion.Key), as an app's other requests as them carry it.
	Person, Yes string
}

// AppEventRule is a change an app asks to hear of in its places, as a page
// plugin's event is declared.
type AppEventRule struct {
	// Key names it among the app's rules.
	Key string
	// Types are the changes it is for, as the pages' webhooks name them:
	// "page.created", "page.properties_updated", "comment.created" …
	Types []string
	// Table narrows it to rows of one of the app's tables, by its key;
	// Properties then to changes of those properties, and Where to rows
	// whose values match, as the table's columns are named in its
	// template. Properties and Where need a Table, and a Table only page
	// changes.
	Table      string
	Properties []string
	Where      []AppEventCondition
	// PerPerson is a rule for the databases each person's run named instead
	// (AppFollow), wherever in the pages they are: the rest is left empty.
	PerPerson bool
}

// AppFollow is a database an app hears change for one of its people: the key
// of the PerPerson rule it is heard by, the person, and its data source.
type AppFollow struct {
	Rule, Person, Source string
}

// AppEventCondition holds when a row's property is, isn't, or is (not)
// empty — by its value as it reads: an option's name, true or false, the
// text, the number, a date's start. One of the three is given.
type AppEventCondition struct {
	Property  string
	Equals    *string
	NotEquals *string
	Empty     *bool
}

// AppEvent is a change an app heard of.
type AppEvent struct {
	// Rule is the key of the rule it matched, OrganizationID the
	// organization whose place of the app's it happened in.
	Rule, OrganizationID string
	// Change is what happened, as a page plugin's worker is told it: its
	// type, entityId, entityType, pageId, actor, workspaceId and data.
	Change json.RawMessage
	// At is when the pages heard of it.
	At time.Time
	// Person and Source are, for a PerPerson rule, whom it is for and the data
	// source whose rows changed: OrganizationID and Change are empty, and
	// nothing says which rows did, or by whom.
	Person, Source string
	// Last says the pages hand it for the last time: failed once more, it goes.
	Last bool
}

// AppOrganization is an organization a person is one of the own people of —
// an active member, an owner or an admin, never a guest —, by its name, with
// whether its owner or IT admin turned the app off in its pages.
type AppOrganization struct {
	ID, Name string
	Off      bool
}

// ErrAppNoSpace is a request of an app's in an organization it has no place
// in yet (AppTables.Ensure makes it).
var ErrAppNoSpace = errors.New("the app has no place in this organization")

// ErrAppNotRun is Watch's deliver saying the app couldn't run for an event
// now — its places or the server's all taken, or the app stopped as the event
// waited for one —: nothing of it ran.
var ErrAppNotRun = errors.New("the app couldn't run now")

// AppTables are an app's places in the pages, which the pages keep.
type AppTables struct {
	// Problems are what is wrong with the tables and rules an app declares,
	// as a page plugin's are checked when its package is read; none means
	// they may be made.
	Problems func(tables []AppTable, rules []AppEventRule) []string
	// Ensure makes, the first time, the app's account and its workspace in
	// the organization with the tables declared, and a version that
	// declares more adds them; the people of members who are among the
	// organization's own people are let in as the workspace's members, with
	// its teamspaces, and those of them who let the app use the pages get
	// their own tables (AppTable.PerPerson) made, or a later version's added.
	// A person of members who isn't is left out. It answers where each of the
	// organization's tables was made; a person's own are answered to a Call
	// as them.
	Ensure func(ctx context.Context, app AppRef, organizationID string, tables []AppTable, members []string) (AppSpace, error)
	// Members keeps each of an app's places to the people who may use it:
	// those mayUse says may no longer are taken out, as one who leaves the
	// organization is. A person let use it again is let back in at the
	// next Ensure that names them.
	Members func(ctx context.Context, appID string, mayUse func(userID string) (bool, error)) error
	// Call asks the pages' API as the app's account in the organization:
	// its own workspace and tables, nothing of anyone else's, under the
	// rules a page plugin's own account meets — what only a person may do,
	// and what asks a person first, it can't. GET /api/leafen/v1/app-data
	// answers where each table is and its columns by the names its template
	// wrote, and the app reads and writes them by those names, as a page
	// plugin's worker does. With AppRequest.Person it asks as that person
	// instead. A refusal is its answer; ErrAppNoSpace where Ensure never
	// made its place, ErrAppNoService for a path outside the pages' API or
	// one of the page plugins' own.
	Call func(ctx context.Context, appID, organizationID string, request AppRequest) (AppAnswer, error)
	// Watch hears, while it isn't stopped, the changes to the app's places
	// its rules ask for and hands each to deliver once the change is saved,
	// a few apps' events at once: the app's own changes don't call it back,
	// nor do those in a person's own pages there (a PerPerson table's among
	// them), a page changed again while its event waits stays one event, and an
	// event deliver fails is handed again later, longer apart each time,
	// five times in all (AppEvent.Last is the fifth); one the app couldn't run for (ErrAppNotRun) waits a
	// minute and is no try of it. A change made while the app doesn't watch
	// isn't heard; what waited when it stopped watching — the server
	// stopped, or the app was — is handed once it watches again. Watching
	// again replaces the rules and deliver.
	Watch func(appID string, rules []AppEventRule, deliver func(ctx context.Context, event AppEvent) error) (stop func())
	// Follow has an app hear, while it watches, that rows of the databases
	// its people named were added, changed or taken out, in place of those it
	// followed before; what waited for one no longer named goes. What the app
	// changed itself, for whomever, isn't told, nor is a change of rows or
	// values the person doesn't see. Changes a few seconds apart are one
	// event, and one person hears of one database once a minute at most.
	// Whether the app still reads it as them is Reads' to say, as it is told.
	Follow func(ctx context.Context, appID string, follows []AppFollow) error
	// Reads says whether an app reads a data source's database now as a
	// person who let it: false where it isn't there, where they or the app as
	// them can't open it, and where its organization turned the app off.
	Reads func(ctx context.Context, appID, userID, source string) (bool, error)
	// End takes everyone out of the app's places and drops the events that
	// wait for it, as the app is removed: with keep its account, workspaces
	// and tables stay, for the app installed again; without, its
	// workspaces go for good — deleted behind, a large one over a while, its
	// account ending with each — and Ensure refuses meanwhile. One a legal
	// hold keeps stays, and End says so.
	End func(ctx context.Context, appID string, keep bool) error
	// Organizations are the organizations an app has a place in for a
	// person: those they are one of the own people of, each with whether it
	// turned the app off, where the platform makes it no place and hands it
	// no event.
	Organizations func(ctx context.Context, appID, userID string) ([]AppOrganization, error)
	// Off says an organization turned the app off in its pages.
	Off func(ctx context.Context, appID, organizationID string) (bool, error)
}
