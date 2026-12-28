package app

import (
	"context"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whom a person finds among everyone with an account on this server is the
// server's directory's to say (internal/directory's Visible), by one rule for
// every service: a guest of the server finds no one, one an administrator hid
// or an organization that keeps its people from finding each other is found by
// none, and an address shows as the administrator shares it. The pages ask it
// for the people a page may be shared with and a workspace's members are added
// from, beside those they knew already — the workspace's own people and those
// of the person's other workspaces (account_colleagues.go), whom they see
// there whatever the directory says. Known to those alone, someone in no
// workspace of the sharer's was found by neither name nor address, and a page
// shared with an address of theirs nobody had proven opened to no one, while
// the drive's share dialog offered them by both.

// ServerPerson is someone of the server as the person who finds them sees
// them: their account, their name, and the address shown, "" for one none of
// whose addresses is shared.
type ServerPerson struct{ ID, Name, Email string }

// ServerPeople is the server's directory as the pages ask it. Both answer no
// one while no service is on whose people find each other: a server of the
// pages alone shows no one the rest of its accounts, as nobody there was asked
// whether it may.
type ServerPeople struct {
	// Find is those viewer finds by the beginning of a word of their name or
	// of an address, at most most of them.
	Find func(ctx context.Context, viewer, text string, most int) ([]ServerPerson, error)
	// ByID is the account of an ID where viewer finds it, and whether they do.
	ByID func(ctx context.Context, viewer, userID string) (ServerPerson, bool, error)
}

// peopleOnServer is that directory, set by the program before its server starts.
var peopleOnServer ServerPeople

// UseServerPeople hands the pages the server's directory. Without it they know
// of no one beyond the workspaces' own people.
func UseServerPeople(people ServerPeople) { peopleOnServer = people }

// serverPeopleMost is how many of the server's people one look offers.
const serverPeopleMost = 50

// serverPeopleFound are the server's people whom the person of a request finds
// by what they typed. An installed app acting as its person is told of none:
// what an app hears of people goes by the platform's own rule
// (internal/platform's finds.go). It is asked before a change's transaction or
// a read's snapshot begins, since the directory reads the accounts by itself.
func serverPeopleFound(event *core.RequestEvent, text string) ([]ServerPerson, error) {
	user, ok := authenticatedUser(event)
	if !ok || text == "" || peopleOnServer.Find == nil || appTokenCall(event) {
		return nil, nil
	}
	return peopleOnServer.Find(event.Request.Context(), user.Id, text, serverPeopleMost)
}

// withServerPersonFound marks a share given to an account the person sharing
// finds among the server's people, as one they were offered by name
// (withSharedAccount): it brings the person in as a guest where the workspace
// doesn't hold them. Anyone else goes by the pages' own rule alone
// (admitAccountShareGuest), and so does everyone while the directory can't be
// read, which keeps no page from being shared with the workspace's own.
func withServerPersonFound(ctx context.Context, app core.App, sharerID, principalType, principalID string) context.Context {
	if principalType != publicMutationPrincipalUser || principalID == "" || peopleOnServer.ByID == nil {
		return ctx
	}
	_, finds, err := peopleOnServer.ByID(ctx, sharerID, principalID)
	if err != nil {
		app.Logger().Warn("leafen: whether someone shared with is found on the server couldn't be read", "error", err)
	}
	if err != nil || !finds {
		return ctx
	}
	return withSharedAccount(ctx, principalID)
}

// serverPersonNamed is what the person sharing finds an account by among the
// server's people, as a share window calls them: their name, or the address
// they show. It words the question an agent's share waits on, so its person
// reads whom it is given to; "" for one they don't find.
func serverPersonNamed(ctx context.Context, sharerID, userID string) string {
	if userID == "" || peopleOnServer.ByID == nil {
		return ""
	}
	person, _, err := peopleOnServer.ByID(ctx, sharerID, userID)
	if err != nil { // dropped read: names in the question's words only; unread, the person goes unnamed
		return ""
	}
	return firstNonempty(person.Name, person.Email)
}

// withServerPersonShared is withServerPersonFound of a sharing change a
// request makes.
func withServerPersonShared(event *core.RequestEvent, sharerID string, input publicMutationInput) context.Context {
	ctx := event.Request.Context()
	if input.Action != publicMutationActionGrantPermission || appTokenCall(event) {
		return ctx
	}
	return withServerPersonFound(ctx, event.App, sharerID, input.PrincipalType, input.PrincipalID)
}

// withServerPersonAsked is withServerPersonFound of the guest an approved
// request asks for, whom the person who asked shares with (grantAccessRequest).
func withServerPersonAsked(ctx context.Context, app core.App, requestID string, approve bool) context.Context {
	if !approve {
		return ctx
	}
	request, err := loadAccessRequest(app, requestID)
	if err != nil { // dropped read: the decision reads it again, and says what is wrong with it.
		return ctx
	}
	if request.Kind != accessRequestKindGuest {
		return ctx
	}
	return withServerPersonFound(ctx, app, request.RequesterID, request.PrincipalType, request.PrincipalID)
}

// offeredServerPerson is one of the server's people a share window offers:
// guest where the workspace's organization doesn't hold them.
type offeredServerPerson struct {
	ID    string `db:"id"`
	Guest bool   `db:"guest"`
}

// serverPeopleOffered are those found among the server's people whom a share
// window of the workspace offers its reader beside those it lists itself: not
// the reader, nor whom the workspace has — its owner, members and guests, whom
// it finds by its own words (searchWorkspacePrincipals) — but for a guest of
// the workspace, who is offered them as the directory has them, without a word
// of who is its member. An app's account and one that can't sign in aren't
// offered. They come as the reader's colleagues of other workspaces do
// (workspaceColleaguesSQL): once typed, and as guests unless the organization
// holds them.
func serverPeopleOffered(
	ctx context.Context, app core.App, workspaceID, readerID string, readerGuest bool, found []ServerPerson,
) ([]storedWorkspacePrincipalOption, error) {
	if len(found) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(found))
	for _, person := range found {
		ids = append(ids, person.ID)
	}
	named, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	offered := colleagueOfferedSQL("")
	if readerGuest {
		offered = accountOfferedSQL("")
	}
	rows := []offeredServerPerson{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]], ` + outsideWorkspaceOrganizationSQL + ` AS [[guest]]
		FROM {{users}} [[user]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]]={:workspaceId}
		WHERE [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:found}))
			AND ` + accountTakesNewPlacesSQL("[[user]].[[id]]") + ` AND ` + offered).Bind(dbx.Params{
		"workspaceId": workspaceID, "readerId": readerID, "found": string(named), "activeAccount": administratorAccountStatusActive,
	}).WithContext(ctx).All(&rows); err != nil {
		return nil, err
	}
	options := make([]storedWorkspacePrincipalOption, 0, len(rows))
	for _, person := range found {
		at := slices.IndexFunc(rows, func(row offeredServerPerson) bool { return row.ID == person.ID })
		label := firstNonempty(person.Name, person.Email)
		if at < 0 || label == "" {
			continue
		}
		options = append(options, storedWorkspacePrincipalOption{
			PrincipalType: publicMutationPrincipalUser, PrincipalID: person.ID, Label: label, Email: person.Email,
			Guest: rows[at].Guest && !readerGuest, Colleague: true,
		})
	}
	return options, nil
}

// withServerPeopleOffered are the options a share window found by its own
// words, and after them those of the server's people found besides, each once.
func withServerPeopleOffered(
	ctx context.Context, app core.App, workspaceID, readerID string, readerGuest bool,
	options []storedWorkspacePrincipalOption, found []ServerPerson,
) ([]storedWorkspacePrincipalOption, error) {
	left := slices.DeleteFunc(slices.Clone(found), func(person ServerPerson) bool {
		return slices.ContainsFunc(options, func(option storedWorkspacePrincipalOption) bool {
			return option.PrincipalType == publicMutationPrincipalUser && option.PrincipalID == person.ID
		})
	})
	offered, err := serverPeopleOffered(ctx, app, workspaceID, readerID, readerGuest, left)
	if err != nil {
		return nil, err
	}
	options = append(options, offered...)
	return options[:min(len(options), publicMutationPrincipalWindow)], nil
}
