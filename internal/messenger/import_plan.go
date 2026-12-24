package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// What an import would bring, looked over before it is begun: who of the
// export is who here, and where each of its conversations goes.

// importPlan is what an import brings and how far it has come, kept as its
// progress.
type importPlan struct {
	Name     string          `json:"name"`
	People   []importPerson  `json:"people"`
	Channels []importChannel `json:"channels"`
	// Workspace is the one it comes into, the one whose administrator
	// opened it ("" for one opened before imports were a workspace's: the
	// organization's first).
	Workspace string `json:"workspace,omitempty"`
	// Files says whether the files come too, from where Slack keeps them.
	Files    bool   `json:"files"`
	Messages int    `json:"messages"`
	Brought  int    `json:"files_brought"`
	Left     int    `json:"files_left"`
	Error    string `json:"error,omitempty"`
	// Traced says what it brings notes it brought it, so it can be taken
	// back (one opened before it could can't be). Removing is who is
	// taking that back (import_reverse.go), by number, while it goes on;
	// Removed is when it was taken back.
	Traced   bool  `json:"traced,omitempty"`
	Removing int64 `json:"removing,omitempty"`
	Removed  int64 `json:"removed,omitempty"`
}

// importPerson is someone of the export: who they are here ("" for a name
// alone, or for whoever they were before who is no longer here).
type importPerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Bot   bool   `json:"bot,omitempty"`
	Gone  bool   `json:"gone,omitempty"`
	As    string `json:"as,omitempty"`
	// Either are those here they may be, where it isn't sure which: they
	// come as a name alone unless an administrator says.
	Either []string `json:"either,omitempty"`
	// Said is that an administrator said who they are for this import, As
	// or nobody; Apart, that they are none of those here, whoever they were
	// before.
	Said  bool `json:"said,omitempty"`
	Apart bool `json:"apart,omitempty"`
}

// importChannel is a conversation of the export, and where it goes: a new
// one ("new"), nowhere ("skip"), or a channel here by its ID.
type importChannel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived,omitempty"`
	Members  int    `json:"members"`
	Days     int    `json:"days"`
	Into     string `json:"into"`
	Done     bool   `json:"done,omitempty"`
	Messages int    `json:"messages"`
}

// placedIn says a channel is one of a workspace's: placed in it, shared with
// the whole organization, or placed nowhere.
func placedIn(channel store.Channel, workspace string) bool {
	return channel.OrgWide || len(channel.Workspaces) == 0 || slices.Contains(channel.Workspaces, workspace)
}

// importInto is where a conversation of an export goes unless an
// administrator chooses: where it went before, then — a public channel —
// the general channel into the general channel and any other into the one
// of its name; else a new one.
func importInto(ours []store.Channel, conversation slackexport.Conversation, before string) string {
	for _, same := range []func(store.Channel) bool{
		func(channel store.Channel) bool { return before != "" && channel.ID == before },
		func(channel store.Channel) bool { return conversation.General && channel.General },
		func(channel store.Channel) bool { return channel.Name == conversation.Name },
	} {
		for _, channel := range ours {
			if same(channel) && (channel.ID == before || conversation.Kind == "public" && channel.Kind == "public") {
				return channel.ID
			}
		}
	}
	return "new"
}

// importTargets are the channels an import's conversations may go into:
// only the workspace's own, as Slack brings an export into the workspace it
// is given to — its public channels, joined or not, and the private ones the
// administrator is in.
func importTargets(ctx context.Context, me caller) ([]store.Channel, error) {
	channels, err := me.data.Conversations(ctx, me.user.PK, me.workspace)
	ours := []store.Channel{}
	for _, channel := range channels {
		if (channel.Kind == "public" || channel.Kind == "private") && placedIn(channel, me.workspace.ID) {
			ours = append(ours, channel)
		}
	}
	return ours, err
}

// importOf says an import is a workspace's: opened by its administrator, or
// opened before imports were a workspace's.
func importOf(plan importPlan, workspace string) bool {
	return plan.Workspace == "" || plan.Workspace == workspace
}

// whoTheyAre says who someone of an export is here. Who they were found to
// be before goes by their ID on Slack: what an administrator said stands; in
// this workspace's own export everyone is who they are. Anyone else is whoever
// here has their address. Where the two say another, or several here have
// that address, it isn't sure: nobody is chosen, for what someone wrote is
// never put under another's name by a guess.
func whoTheyAre(ctx context.Context, me caller, export *slackexport.Export, members []store.Person) (func(*importPerson), error) {
	byMail, here := map[string][]string{}, map[string]bool{}
	for _, person := range members {
		here[person.ID] = true
		if mail := strings.ToLower(person.Profile.Email); mail != "" && !person.Deactivated {
			byMail[mail] = append(byMail[mail], person.ID)
		}
	}
	brought, err := me.data.BroughtPeople(ctx, export.Team)
	return func(one *importPerson) {
		before := brought[one.ID]
		if export.Team == me.workspace.ID && !before.Decided {
			before = store.BroughtPerson{ID: one.ID, Decided: true, Account: here[one.ID]}
		}
		switch mails := byMail[strings.ToLower(one.Email)]; {
		case here[before.ID] && (before.Decided || len(mails) == 0 || slices.Equal(mails, []string{before.ID})):
			one.As = before.ID
		case before.Decided:
			// A name alone, as an administrator said, or who has left since.
			one.Apart = !before.Account
		case here[before.ID] || len(mails) > 1:
			if one.Either, one.Apart = mails, true; here[before.ID] && !slices.Contains(mails, before.ID) {
				one.Either = append([]string{before.ID}, mails...)
			}
		case len(mails) == 1:
			one.As = mails[0]
		}
	}, err
}

func (w *web) planOf(ctx context.Context, me caller, export *slackexport.Export) (importPlan, error) {
	plan := importPlan{Workspace: me.workspace.ID, Files: true, People: []importPerson{}, Channels: []importChannel{}, Traced: true}
	members, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return plan, err
	}
	who, err := whoTheyAre(ctx, me, export, members)
	if err != nil {
		return plan, err
	}
	for _, user := range export.Users {
		one := importPerson{ID: user.ID, Name: user.Called(), Email: user.Profile.Email, Bot: user.Bot || user.ID == slackbotID, Gone: user.Deleted}
		who(&one)
		plan.People = append(plan.People, one)
	}
	slices.SortFunc(plan.People, func(a, b importPerson) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	ours, err := importTargets(ctx, me)
	if err != nil {
		return plan, err
	}
	came, err := me.data.BroughtAs(ctx, export.Team, "conversation")
	if err != nil {
		return plan, err
	}
	for _, conversation := range export.Conversations {
		one := importChannel{ID: conversation.ID, Name: conversation.Name, Kind: conversation.Kind, Archived: conversation.Archived,
			Members: len(conversation.Members), Days: len(export.Days(conversation)), Into: "new"}
		// This workspace's own export has its channels by the IDs they have.
		before := came[conversation.ID]
		if before == "" && export.Team == me.workspace.ID {
			before = conversation.ID
		}
		one.Into = importInto(ours, conversation, before)
		plan.Channels = append(plan.Channels, one)
	}
	return plan, nil
}
