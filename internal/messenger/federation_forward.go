package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A copy's people write through its host: a message, its change or
// deletion, a reaction, sent to the server keeping the channel, signed, as
// the person they are there (the ID they have here). The host takes it as
// its own and sends it back to every copy with the rest; the copy writes it
// at once too, by the host's time, so its writer sees it as they would here.

// hostElsewhere is the server keeping a channel, false for one kept here.
// One whose keeper can't be read now is elsewhere all the same, at no
// address: nothing said in it stands here alone.
func (w *web) hostElsewhere(ctx context.Context, data *store.Store, channel store.Channel) (store.RemoteServer, bool) {
	host, err := data.HostOf(ctx, channel.PK)
	if err == nil && host == "" {
		return store.RemoteServer{}, false
	}
	server, _ := data.RemoteServerByID(ctx, host)
	return server, true
}

// forward asks a channel's host to do something as the caller. Someone who
// came into the copy without its host's knowing is let in there first.
func (w *web) forward(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, op string, job map[string]any) (map[string]any, error) {
	return w.forwardAs(ctx, me, host, channel, speaker{pk: me.user.PK, id: me.user.ID, name: w.callerName(ctx, me), bot: me.bot != ""}, op, job)
}

// speaker is who does something in a channel kept elsewhere, as its host is
// told: a person with what their workspace lets them run of other
// organizations' workflows (connect_workflows.go).
type speaker struct {
	pk       int64
	id, name string
	bot      bool
	runs     string
}

func (who speaker) told() map[string]any {
	told := map[string]any{"id": who.id, "name": who.name, "bot": who.bot}
	if who.runs != "" && !who.bot {
		told["workflows"] = who.runs
	}
	return told
}

// callerName is the name the caller goes by.
func (w *web) callerName(ctx context.Context, me caller) string {
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK}); err == nil {
		return people[me.user.PK].Name()
	}
	return me.account.Name
}

func (w *web) forwardAs(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, who speaker, op string, job map[string]any) (map[string]any, error) {
	if who.runs == "" && !who.bot {
		who.runs = outsiderRuns(ctx, me.data, me.workspace.ID)
	}
	job["channel"], job["user"] = channel.ID, who.told()
	w.noteSent(channel, who.pk, op, job)
	answer, err := w.askHost(ctx, me.data, host, op, job)
	var refusal *slackapi.Error
	if asRefusal(err, &refusal) && refusal.Code == "not_in_channel" {
		if _, err := w.askHost(ctx, me.data, host, "member.joined", map[string]any{"channel": channel.ID, "user": who.told()}); err != nil {
			return nil, err
		}
		return w.askHost(ctx, me.data, host, op, job)
	}
	return answer, err
}

// askHost asks a server something for someone here, who is told why not as
// that server says it, or that it can't be reached.
func (w *web) askHost(ctx context.Context, data *store.Store, host store.RemoteServer, op string, job map[string]any) (map[string]any, error) {
	answer, err := w.federate(ctx, data, host.Address, op, job)
	var refusal *slackapi.Error
	if err != nil && !asRefusal(err, &refusal) {
		return nil, slackapi.Refuse("remote_unreachable")
	}
	return answer, err
}

func asRefusal(err error, refusal **slackapi.Error) bool {
	found, ok := err.(*slackapi.Error)
	if ok {
		*refusal = found
	}
	return ok
}

// sharedFrom is a request of a server about a channel kept here and shared
// with it, by one of its people who is in the channel.
func (w *web) sharedFrom(ctx context.Context, data *store.Store, key ed25519.PublicKey, body []byte, into any) (caller, store.Channel, store.User, error) {
	var asked struct {
		Channel string `json:"channel"`
		User    struct {
			ID, Name  string
			Bot       bool
			Workflows string
		} `json:"user"`
	}
	if json.Unmarshal(body, &asked) != nil || json.Unmarshal(body, into) != nil {
		return caller{}, store.Channel{}, store.User{}, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	pk, err := data.ConversationPK(ctx, asked.Channel)
	if err != nil {
		return caller{}, store.Channel{}, store.User{}, found(err, "channel_not_found")
	}
	shared, err := data.SharedServers(ctx, pk)
	if err != nil || !slices.ContainsFunc(shared, func(one store.RemoteServer) bool { return one.ID == server }) {
		return caller{}, store.Channel{}, store.User{}, slackapi.Refuse("channel_not_found")
	}
	// Someone never met here is in no channel of it: nobody is made of
	// whatever IDs a server asks with.
	user, err := data.RemoteUserOf(ctx, server, asked.User.ID)
	if err != nil {
		return caller{}, store.Channel{}, user, found(err, "not_in_channel")
	}
	channel, err := data.ChannelByPK(ctx, user.PK, pk)
	if err != nil {
		return caller{}, channel, user, err
	}
	if !channel.IsMember {
		return caller{}, channel, user, slackapi.Refuse("not_in_channel")
	}
	if asked.User.Name != "" {
		if err := data.Write(ctx, func(writer *store.Writer) error {
			_, err := writer.RemoteUser(channel.Org, server, asked.User.ID, asked.User.Name, "", w.now())
			return err
		}); err != nil {
			return caller{}, channel, user, err
		}
	}
	if channel.Archived {
		return caller{}, channel, user, slackapi.Refuse("is_archived")
	}
	heardRuns(ctx, data, user.PK, asked.User.Workflows)
	me := caller{data: data, user: user, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}, remote: server}
	return me, channel, user, nil
}

// takeReaction is another server's person reacting in a channel kept here.
func (w *web) takeReaction(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		TS   string `json:"ts"`
		Name string `json:"name"`
		Add  bool   `json:"add"`
	}
	me, channel, user, err := w.sharedFrom(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	ts, ok := store.ParseTS(asked.TS)
	if !ok {
		return nil, slackapi.Refuse("message_not_found")
	}
	message, err := data.Message(ctx, channel.PK, ts)
	if err != nil {
		return nil, found(err, "message_not_found")
	}
	return map[string]any{}, w.putReaction(ctx, me, user, channel, message, asked.Name, asked.Add)
}
