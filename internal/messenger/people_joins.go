package messenger

import (
	"context"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// How a person of the server comes into a workspace, and what they may do
// while they are in none.

// errOutside is a person of the server in none of its workspaces: they come
// into one by an invitation, or join one their email address or its
// openness lets them into (workspaces.go).
var errOutside = errors.New("messenger: in no workspace")

// joins says whether someone comes into the first workspace by themselves.
func (p *people) joins(ctx context.Context, userID string) (bool, error) {
	if p.joinsByItself == nil {
		return false, nil
	}
	return p.joinsByItself(ctx, userID)
}

// came says whether someone of the server came to the messenger before:
// whether its file has a user of theirs, which their first call makes
// (caller).
func (p *people) came(ctx context.Context, userID string) (bool, error) {
	data := p.service.Data()
	if data == nil {
		return false, nil
	}
	p.mu.Lock()
	known, ok := p.known[userID]
	p.mu.Unlock()
	if ok && known.data == data {
		return true, nil
	}
	_, err := data.UserOfAccount(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// joiner is member for looking for a workspace to join: someone in none yet
// may look and join too (workspaces.go).
func (p *people) joiner(ctx context.Context, call *slackapi.Call) (caller, error) {
	if call.As == nil && call.Token == nil {
		if found, err := p.caller(ctx, call); errors.Is(err, errOutside) {
			return found, nil
		}
	}
	return p.member(ctx, call)
}

// accountName is an account's name and address as the server has them now,
// "" for one it can't read: whoever comes by an invitation is named in the
// organization with them before anyone hears they came, as everyone else is.
func (w *web) accountName(ctx context.Context, userID string) (name, email string) {
	if w.checks.Accounts == nil {
		return "", ""
	}
	found, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err != nil || len(found) == 0 {
		return "", ""
	}
	return found[0].Name, found[0].Email
}

// sayJoined posts a newcomer's line in each channel they came into that says
// so (store.JoinLineSaid; shown while their workspace shows every one), read
// by them already, and says when (joined, by channel).
func sayJoined(writer *store.Writer, channels []int64, user int64, at time.Time, joined map[int64]int64, shown bool) error {
	for _, channel := range channels {
		if said, err := writer.JoinLineSaid(channel, true, shown); err != nil {
			return err
		} else if !said {
			// In, with no line: 0 for its line's time.
			joined[channel] = 0
			continue
		}
		ts, err := writer.Post(store.Message{Conversation: channel, User: user, Subtype: "channel_join", At: at})
		if err != nil {
			return err
		}
		if err := writer.ReadUpTo([]store.ReadPosition{{Conversation: channel, User: user, TS: ts}}); err != nil {
			return err
		}
		joined[channel] = ts
	}
	return nil
}

// announceJoins puts a newcomer's join lines on the live line of the
// channels they came into.
func (p *people) announceJoins(ctx context.Context, data *store.Store, user store.User, workspace store.Workspace, joined map[int64]int64) {
	if p.live == nil {
		return
	}
	for pk, ts := range joined {
		channel, err := data.ChannelByPK(ctx, user.PK, pk)
		if err != nil {
			continue
		}
		accounts, err := data.MemberAccounts(ctx, pk)
		if err != nil {
			continue
		}
		if ts > 0 {
			at := store.TS(ts)
			p.live.Send(accounts, realtime.Event{
				"type": "message", "subtype": "channel_join", "user": user.ID, "text": "", "ts": at, "event_ts": at,
				"channel": channel.ID, "channel_type": channelType(channel.Kind), "team": workspace.ID,
			})
		}
		p.live.Send(accounts, realtime.Event{"type": "member_joined_channel", "user": user.ID, "channel": channel.ID,
			"channel_type": memberChannelType(channel.Kind), "team": workspace.ID})
		if p.joined != nil {
			p.joined(ctx, caller{data: data, user: user, workspace: workspace}, channel)
		}
	}
}

// tellCame tells that someone came into a workspace, as Slack's team_join:
// its people's screens hear it — but a guest who doesn't see them — and the
// apps installed there.
func (p *people) tellCame(ctx context.Context, data *store.Store, user store.User, workspace store.Workspace) {
	if person, accounts, ok := p.seenBy(ctx, data, user, workspace); ok {
		event := userEvent(userEventWire{Type: teamJoinEvent, User: userRecord(workspace, person)})
		event[placesKey] = []string{workspace.ID}
		p.live.Send(accounts, event)
	}
}

// seenBy is someone as a workspace shows them, and the accounts of its
// people who see them: all but the guests who don't.
func (p *people) seenBy(ctx context.Context, data *store.Store, user store.User, workspace store.Workspace) (store.Person, []string, bool) {
	if p.live == nil {
		return store.Person{}, nil, false
	}
	people, err := data.PeopleByPK(ctx, workspace, []int64{user.PK})
	if err != nil {
		return store.Person{}, nil, false
	}
	person, ok := people[user.PK]
	if !ok {
		return person, nil, false
	}
	accounts, err := data.WorkspaceAccounts(ctx, workspace.ID)
	if err != nil {
		return person, nil, false
	}
	blind, err := data.GuestsNotSeeing(ctx, workspace.Org, user.PK)
	if err != nil {
		return person, nil, false
	}
	return person, slices.DeleteFunc(accounts, func(account string) bool { return slices.Contains(blind, account) }), true
}
