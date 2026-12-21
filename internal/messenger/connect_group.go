package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Group direct messages with people of other Leafen servers (Slack Connect
// group DMs): opened by conversations.open as any group is, with people met
// in shared channels. The opener's server keeps it, as one direct message's
// does, and shares it with the server of each of the others; those keep a
// copy, told of it by group.open through the outbox ahead of what is said in
// it. Each is asked first whether the people named as its own are; one met
// in a channel a third server keeps is reached at their own server, which
// the third introduces first (connect_homes.go).

// groupMember is one of a group's people as a server it is shared with is
// told: by its ID there when they are that server's own, or someone of
// another's it keeps (here), by theirs here otherwise; and someone of a
// third server by who they are at home, for one that met them elsewhere.
type groupMember struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Own  bool           `json:"own"`
	Here bool           `json:"here,omitempty"`
	Home *introducedOne `json:"home,omitempty"`
}

// remoteInGroup says whether those named to open a group with take in
// someone of another server.
func remoteInGroup(ctx context.Context, data *store.Store, ids []string) bool {
	return slices.ContainsFunc(ids, func(id string) bool {
		_, kind, err := data.UserPK(ctx, strings.TrimSpace(id))
		return err == nil && kind == "remote"
	})
}

// openRemoteGroup is the caller's group direct message with some people,
// some of other servers, made when there is none yet.
func (w *web) openRemoteGroup(ctx context.Context, me caller, ids []string, call *slackapi.Call) (slackapi.Result, error) {
	members, remotes, met, named := []int64{me.user.PK}, []int64{}, map[string]bool{}, map[int64]string{}
	locals := []int64{me.user.PK}
	for _, id := range ids {
		if id = strings.TrimSpace(id); id == "" || id == me.user.ID {
			continue
		}
		pk, kind, err := me.data.UserPK(ctx, id)
		if err != nil {
			return nil, slackapi.Refuse("user_not_found")
		}
		if kind == "remote" {
			server, _, err := me.data.RemotePerson(ctx, id)
			if err != nil {
				return nil, slackapi.Refuse("user_not_found")
			}
			met[server] = true
			if !slices.Contains(remotes, pk) {
				remotes = append(remotes, pk)
			}
		} else {
			person, err := me.data.PersonByID(ctx, me.workspace, id)
			if errors.Is(err, store.ErrNotFound) || err == nil && !person.Here() {
				return nil, slackapi.Refuse("user_not_found")
			} else if err != nil {
				return nil, err
			}
			if person.Deactivated {
				return nil, slackapi.Refuse("user_disabled")
			}
			locals = append(locals, pk)
		}
		if !slices.Contains(members, pk) {
			members, named[pk] = append(members, pk), id
		}
	}
	if len(members)-1 > maxGroup {
		return nil, slackapi.Refuse("too_many_users")
	}
	// One other person, of another server: direct messages with them.
	if len(members) == 2 && len(locals) == 1 {
		server, theirs, err := me.data.RemotePerson(ctx, named[members[1]])
		if err != nil {
			return nil, slackapi.Refuse("user_not_found")
		}
		return w.openRemoteDM(ctx, me, members[1], server, theirs, call)
	}
	for server := range met {
		one, err := me.data.RemoteServerByID(ctx, server)
		if err != nil || one.Trust == "blocked" {
			return nil, slackapi.Refuse("user_not_found")
		}
		if !one.Connected() {
			return nil, slackapi.Refuse("not_connected")
		}
	}
	if err := w.refuseAcross(ctx, me, me.workspace.ID, "connect"); err != nil {
		return nil, err
	}
	found, err := me.data.GroupMessage(ctx, me.workspace.Org, members)
	if err == nil {
		if there, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, found); err == nil && arg(call, "prevent_creation") == "" {
			if err := w.putAway(ctx, me, there, false); err != nil {
				return nil, err
			}
		}
		return opened(found, true), nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if arg(call, "prevent_creation") == "true" || arg(call, "prevent_creation") == "1" {
		return slackapi.Answer(conversationsOpenAnswer{NoOp: true}), nil
	}
	if err := w.outsideRefused(); err != nil {
		return nil, err
	}
	if err := w.unparted(ctx, me, "mpim", locals); err != nil {
		return nil, err
	}
	// Each is reached at their own server — one met through a third, which
	// introduces this one first (connect_homes.go) —, and each server says
	// its people are its own and may be in it; one that can't be reached now
	// is told later, as a direct message's is.
	servers, known := map[string][]string{}, map[string]store.RemoteServer{}
	for _, pk := range remotes {
		home, theirs, err := w.reachHome(ctx, me, pk)
		if err != nil {
			return nil, err
		}
		servers[home.ID], known[home.ID] = append(servers[home.ID], theirs), home
	}
	for server, theirs := range servers {
		_, err := w.federate(ctx, me.data, known[server].Address, "group.check", map[string]any{"users": theirs})
		var refusal *slackapi.Error
		if asRefusal(err, &refusal) {
			return nil, refusal
		}
	}
	var made store.Made
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		made, err = writer.Conversation(store.Conversation{Kind: "mpim", Org: me.workspace.Org, CreatedBy: me.user.PK, At: w.now(), Members: members})
		if err != nil || made.There {
			return err
		}
		for server := range servers {
			if err := writer.AddConnectInvite(store.ConnectInvite{ID: newSecret("I", 8), Conversation: made.PK, Server: server, InvitedBy: me.user.PK, Status: "approved",
				CreatedAt: w.now().Unix(), Direction: "outgoing"}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if made.There {
		return opened(made.ID, true), nil
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, members)
	if err != nil {
		return nil, err
	}
	w.federation.forget()
	for server := range servers {
		told, err := w.groupAsTold(ctx, me.data, server, members, people)
		if err != nil {
			return nil, err
		}
		w.outbox.put(serverTarget+server, map[string]any{"op": "group.open", "channel": made.ID, "members": told,
			"from": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me)}, "team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}})
		w.federation.send(server)
	}
	w.sayOpen(me, "mpim", made.ID, true)
	return opened(made.ID, false), nil
}

// groupAsTold are a group's people as a server it is shared with is told.
func (w *web) groupAsTold(ctx context.Context, data *store.Store, server string, members []int64, people map[int64]store.Person) ([]groupMember, error) {
	theirs, err := data.TheirIDs(ctx, server)
	if err != nil {
		return nil, err
	}
	told := []groupMember{}
	for _, pk := range members {
		person := people[pk]
		one := groupMember{ID: person.ID, Name: person.Name()}
		if person.Kind == "remote" {
			home, id, err := data.HomeOf(ctx, pk)
			switch there, known := theirs[person.ID]; {
			case err == nil && home == server:
				one.ID, one.Own = id, true
			case known:
				one.ID, one.Here = there, true
			}
			if err == nil && home != server {
				one.Home = &introducedOne{User: home, ID: id}
			}
		}
		told = append(told, one)
	}
	return told, nil
}

// ownPeople are this server's people by their IDs, in one workspace that
// talks with other servers: those a group of another server's takes in.
func (w *web) ownPeople(ctx context.Context, data *store.Store, ids []string) (store.Workspace, []int64, error) {
	var workspace store.Workspace
	found := []int64{}
	for _, id := range ids {
		pk, kind, err := data.UserPK(ctx, id)
		if err != nil || kind == "remote" {
			return workspace, nil, slackapi.Refuse("user_not_found")
		}
		theirs, ok, err := w.connectingWorkspace(ctx, data, id)
		if err != nil {
			return workspace, nil, err
		}
		if !ok || workspace.Org != "" && theirs.Org != workspace.Org {
			return workspace, nil, slackapi.Refuse("user_not_found")
		}
		if workspace.Org == "" {
			workspace = theirs
		}
		found = append(found, pk)
	}
	if workspace.Org == "" {
		return workspace, nil, slackapi.Refuse("user_not_found")
	}
	if set, err := settingsOf(ctx, data, workspace.ID); err != nil || !set.ConnectOn {
		return workspace, nil, slackapi.Refuse("restricted_action")
	}
	return workspace, found, nil
}

// takeGroupCheck answers whether those another server names as this one's
// are, and may be in a group or a direct message with it.
func (w *web) takeGroupCheck(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Users []string `json:"users"`
	}
	if err := json.Unmarshal(body, &asked); err != nil || len(asked.Users) == 0 || len(asked.Users) > maxGroup {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if known, err := data.RemoteServerByID(ctx, "S"+strings.ToUpper(fingerprint(key))); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	_, _, err := w.ownPeople(ctx, data, asked.Users)
	return map[string]any{}, err
}

// takeGroupOpen is another server's word that one of its people opened a
// group direct message with people here among others: a copy of it, kept by
// that server.
func (w *web) takeGroupOpen(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Channel string        `json:"channel"`
		Members []groupMember `json:"members"`
		From    struct{ ID, Name string }
		Team    struct{ ID, Name string }
	}
	if err := json.Unmarshal(body, &told); err != nil || !store.RemoteIDOK(told.Channel) || !store.RemoteIDOK(told.From.ID) || len(told.Members) > maxGroup+1 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	// An organization an administrator cut off isn't connected again by its
	// own people's asking.
	if theirs, err := data.TeamOf(ctx, told.Team.ID, server); err != nil || !theirs {
		return nil, errors.Join(err, slackapi.Refuse("not_connected"))
	}
	if _, err := data.ConversationPK(ctx, told.Channel); err == nil {
		return map[string]any{}, nil
	}
	own := []string{}
	for _, one := range told.Members {
		if one.Own {
			own = append(own, one.ID)
		}
	}
	workspace, locals, err := w.ownPeople(ctx, data, own)
	if err != nil {
		return nil, err
	}
	// Someone kept here already of another server's — by the ID this one
	// gave them, or by who they are at home — is that one, known by the
	// opener's server's ID for them too: only one that server knows (KnownTo).
	// Any other it names is one of its own, as it says, and no one else here.
	kept, self := map[string]int64{}, w.selfID(ctx, data)
	for _, one := range told.Members {
		if one.Own {
			continue
		}
		pk := int64(0)
		if found, kind, err := data.UserPK(ctx, one.ID); one.Here && err == nil && kind == "remote" {
			pk = found
		} else if one.Home != nil && one.Home.User != self && one.Home.User != server {
			if user, err := data.RemoteUserOf(ctx, one.Home.User, one.Home.ID); err == nil {
				pk = user.PK
			}
		}
		if pk == 0 {
			continue
		}
		if known, err := data.KnownTo(ctx, server, pk); err != nil {
			return nil, err
		} else if known {
			kept[one.ID] = pk
		}
	}
	var opener store.User
	if err := data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KnowTeam(told.Team.ID, server, told.Team.Name, w.now()); err != nil {
			return err
		}
		members := locals
		for _, one := range told.Members {
			if one.Own {
				continue
			}
			user := store.User{PK: kept[one.ID], ID: one.ID}
			if user.PK != 0 {
				err = writer.KeepName(user.PK, server, one.ID)
			} else {
				user, err = writer.RemoteUser(workspace.Org, server, one.ID, one.Name, "", w.now())
			}
			if err != nil {
				return err
			}
			if one.ID == told.From.ID {
				opener = user
			}
			members = append(members, user.PK)
		}
		if opener.PK == 0 {
			return store.ErrWords
		}
		made, err := writer.ImportedConversation(told.Channel, store.Conversation{Kind: "mpim", Org: workspace.Org, CreatedBy: opener.PK, At: w.now(), Members: members})
		if err != nil {
			return err
		}
		if err := writer.HostedBy(made.PK, server); err != nil {
			return err
		}
		return writer.AddConnectInvite(store.ConnectInvite{ID: newSecret("I", 8), Conversation: made.PK, Server: server, InvitedBy: opener.PK, Status: "approved",
			CreatedAt: w.now().Unix(), Direction: "incoming", Host: from})
	}); err != nil {
		return nil, wordsRefused(err)
	}
	return map[string]any{}, nil
}
