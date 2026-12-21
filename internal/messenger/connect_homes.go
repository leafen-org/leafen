package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// People of two servers who meet in a channel a third keeps and shares with
// both — the organizations of a channel shared among several are connected
// with each other, as Slack's are — reach each other's server through that
// third only once: when one of them first opens direct messages or a group
// with the other, or uses a workflow of the other's server, it asks the
// host who that one is at home (people.home). The host, for people it has
// in one of its channels with both, introduces each server to the other —
// where it is, its key, and which of the people each knows through the
// host are the other's own, by their IDs there (people.introduce) — and
// from then on the two speak with each other directly, as connected servers
// do: what passes between them, the host never carries or sees. However many
// people each has there, all are told of, a page of them at a time; and
// whether the one asking has met the other's is asked of them alone.

// introduction is a server as a channel's host introduces it to another
// that shares the channel, with the people of its the other may have met
// through the host: by the host's ID for each and their own server's.
type introduction struct {
	Server introducedServer `json:"server"`
	People []introducedOne  `json:"people"`
}

type introducedServer struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Address string           `json:"address"`
	Key     string           `json:"key"`
	Teams   []introducedTeam `json:"teams"`
}

type introducedTeam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type introducedOne struct {
	User string `json:"user"`
	ID   string `json:"id"`
}

// introducePage is the most people one introduction tells of: a server takes
// no more at once, so more go in more introductions.
const introducePage = 2000

// takePeopleHome answers a server sharing channels kept here, asking for one
// of its people, who some people of a third server's met in those channels
// are at home, or where a server is that a link names: each server the
// asker meets so is told of the asker first. Only servers the asker's
// person is in a channel with — kept here, shared with both — are told of.
func (w *web) takePeopleHome(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Users  []string `json:"users"`
		Origin string   `json:"origin"`
		For    string   `json:"for"`
	}
	if err := json.Unmarshal(body, &asked); err != nil || len(asked.Users) > maxGroup+1 || len(asked.Users) == 0 && asked.Origin == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	asker, err := data.RemoteServerByID(ctx, "S"+strings.ToUpper(fingerprint(key)))
	if err != nil || !asker.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	// Who is asking is known here for a third server to be met through it;
	// this one's own are said to be so to anyone of the asker's.
	person, unknown := data.RemoteUserOf(ctx, asker.ID, asked.For)
	met := func(other string) (bool, error) {
		if unknown != nil {
			return false, nil
		}
		return data.MetWith(ctx, asker.ID, other, person.PK)
	}
	own, meet, askedOf := []string{}, []string{}, map[string][]introducedOne{}
	for _, id := range asked.Users {
		pk, kind, err := data.UserPK(ctx, id)
		if err != nil {
			return nil, slackapi.Refuse("user_not_found")
		}
		if kind != "remote" {
			own = append(own, id)
			continue
		}
		home, theirs, err := data.HomeOf(ctx, pk)
		if err != nil || home == asker.ID {
			return nil, slackapi.Refuse("user_not_found")
		}
		// The asker's person is in a channel here with that server's people —
		// with them, or with what their workflow wrote.
		if together, err := met(home); err != nil {
			return nil, err
		} else if !together {
			return nil, slackapi.Refuse("user_not_found")
		}
		if !slices.Contains(meet, home) {
			meet = append(meet, home)
		}
		askedOf[home] = append(askedOf[home], introducedOne{User: id, ID: theirs})
	}
	if asked.Origin != "" {
		other, err := data.RemoteServerAt(ctx, strings.TrimRight(asked.Origin, "/")+strings.TrimSuffix(Prefix, "/"))
		if err != nil || other.ID == asker.ID {
			return nil, slackapi.Refuse("not_connected")
		}
		if together, err := met(other.ID); err != nil {
			return nil, err
		} else if !together {
			return nil, slackapi.Refuse("not_connected")
		}
		if !slices.Contains(meet, other.ID) {
			meet = append(meet, other.ID)
		}
	}
	homes := []introduction{}
	for _, server := range meet {
		other, err := data.RemoteServerByID(ctx, server)
		if err != nil || !other.Connected() {
			return nil, slackapi.Refuse("not_connected")
		}
		// The other first, which may say no: an organization of its cut
		// off the asker's.
		if err := w.introduceAll(ctx, data, asker, other, nil); err != nil {
			return nil, err
		}
		// The asker is told of the other in the answer, with the first page
		// of its people; the others go to it as they go to the other. Those
		// asked of are told of, though only what they wrote is in the
		// channel (a workflow's).
		var told introduction
		if err := w.introduceAll(ctx, data, other, asker, &told); err != nil {
			return nil, err
		}
		for _, one := range askedOf[server] {
			if !slices.Contains(told.People, one) {
				told.People = append(told.People, one)
			}
		}
		homes = append(homes, told)
	}
	return map[string]any{"own": own, "homes": homes}, nil
}

// introduceAll introduces a server known here to another that shares
// channels with it here: what it is, and those of its people the other may
// have met here, a page of them each time, to the last. The first is put in
// first where one is given, for the answer the other is waiting for; the
// others are sent.
func (w *web) introduceAll(ctx context.Context, data *store.Store, server, to store.RemoteServer, first *introduction) error {
	told := introduction{Server: introducedServer{ID: server.ID, Name: server.Name, Address: server.Address, Key: server.PublicKey, Teams: []introducedTeam{}}}
	teams, err := data.ExternalTeams(ctx)
	if err != nil {
		return err
	}
	for _, team := range teams {
		if team.Server == server.ID && team.Ended == 0 && !team.Waits {
			told.Server.Teams = append(told.Server.Teams, introducedTeam{ID: team.ID, Name: team.Name})
		}
	}
	for after, sent := "", 0; ; sent++ {
		met, more, err := data.MetTogether(ctx, server.ID, to.ID, after, introducePage)
		if err != nil {
			return err
		}
		told.People = make([]introducedOne, 0, len(met))
		for _, one := range met {
			told.People = append(told.People, introducedOne{User: one.Here, ID: one.There})
		}
		var refusal *slackapi.Error
		if sent == 0 && first != nil {
			*first = told
		} else if _, err := w.federate(ctx, data, to.Address, "people.introduce", told); asRefusal(err, &refusal) {
			return refusal
		} else if err != nil {
			return slackapi.Refuse("remote_unreachable")
		}
		if !more {
			return nil
		}
		after = met[len(met)-1].There
	}
}

// takeIntroduce keeps a server a channel's host introduces, one sharing a
// channel of its with this one, and who of those met through the host are
// that server's own.
func (w *web) takeIntroduce(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told introduction
	if err := json.Unmarshal(body, &told); err != nil || len(told.People) > introducePage || len(told.Server.Teams) > 100 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	via, err := data.RemoteServerByID(ctx, "S"+strings.ToUpper(fingerprint(key)))
	if err != nil || !via.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	_, err = w.keepIntroduced(ctx, data, via.ID, told)
	return map[string]any{}, err
}

// keepIntroduced keeps a server another introduced, and the home of each of
// its people met through that one. A server known here already stays where
// it is known to be, and one an administrator here cut off or blocked stays
// so: the introduction is refused. One not known yet is kept only once it
// answers at the address it is introduced at, signed by the key it is
// introduced by.
func (w *web) keepIntroduced(ctx context.Context, data *store.Store, via string, told introduction) (store.RemoteServer, error) {
	raw, err := base64.StdEncoding.DecodeString(told.Server.Key)
	if err != nil || len(raw) != ed25519.PublicKeySize || told.Server.ID != "S"+strings.ToUpper(fingerprint(raw)) || told.Server.ID == via {
		return store.RemoteServer{}, slackapi.Refuse("invalid_arguments")
	}
	address, ok := federationAddress(told.Server.Address)
	if !ok || told.Server.ID == w.selfID(ctx, data) {
		return store.RemoteServer{}, slackapi.Refuse("invalid_arguments")
	}
	known, err := data.RemoteServerByID(ctx, told.Server.ID)
	switch {
	case err == nil && !known.Connected():
		return known, slackapi.Refuse("not_connected")
	case err != nil && !errors.Is(err, store.ErrNotFound):
		return known, err
	case err != nil:
		// Another known at its address — that server started over with a
		// new key, or another was installed in its place — is taken over by
		// none a third introduces: only by someone here inviting it, or
		// taking an invitation of its (KnowServerInPlace).
		if _, err := data.RemoteServerAt(ctx, address); err == nil {
			return known, slackapi.Refuse("not_connected")
		} else if !errors.Is(err, store.ErrNotFound) {
			return known, err
		}
		// One met for the first time holds the key it is introduced by
		// where it is said to be: asked there, it answers signed by it.
		if err := w.proveIntroduced(ctx, data, address, raw); err != nil {
			return known, slackapi.Refuse("remote_unreachable")
		}
	}
	homes := map[int64]string{}
	for _, one := range told.People {
		if user, err := data.RemoteRowOf(ctx, via, one.User); err == nil {
			homes[user.PK] = one.ID
		} else if !errors.Is(err, store.ErrNotFound) {
			return known, err
		}
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		if errors.Is(err, store.ErrNotFound) {
			if err := writer.KnowServer(store.RemoteServer{ID: told.Server.ID, Name: cmpOr(told.Server.Name, told.Server.ID), Address: address, PublicKey: told.Server.Key,
				Trust: "trusted", CreatedAt: w.now().Unix()}); err != nil {
				return err
			}
		}
		for _, team := range told.Server.Teams {
			if err := writer.HearOfTeam(team.ID, told.Server.ID, team.Name, w.now()); err != nil && !errors.Is(err, store.ErrWords) {
				return err
			}
		}
		for user, id := range homes {
			if err := writer.KeepHome(user, told.Server.ID, id); err != nil && !errors.Is(err, store.ErrWords) {
				return err
			}
		}
		return nil
	}); err != nil {
		return known, wordsRefused(err)
	}
	return data.RemoteServerByID(ctx, told.Server.ID)
}

// selfID is this server's ID among others: its key's fingerprint.
func (w *web) selfID(ctx context.Context, data *store.Store) string {
	private, err := w.identity(ctx, data)
	if err != nil {
		return ""
	}
	return "S" + strings.ToUpper(fingerprint(private.Public().(ed25519.PublicKey)))
}

// meetThrough asks a server some people of other servers were met through
// who they are at home, for the caller: the servers it introduces are kept,
// with each one's people. It says which of them are that server's own — all
// of them, as one asked before servers were introduced says.
func (w *web) meetThrough(ctx context.Context, me caller, via store.RemoteServer, users []string, origin string) ([]string, error) {
	var said struct {
		Own   []string       `json:"own"`
		Homes []introduction `json:"homes"`
	}
	err := w.federateInto(ctx, me.data, via.Address, "people.home", map[string]any{"users": users, "origin": origin, "for": me.user.ID}, &said)
	var refusal *slackapi.Error
	switch {
	case err != nil && asRefusal(err, &refusal) && refusal.Code == "unknown_method":
		return users, nil
	case err != nil && asRefusal(err, &refusal):
		return nil, refusal
	case err != nil || len(said.Homes) > maxGroup+1:
		return nil, slackapi.Refuse("remote_unreachable")
	}
	for _, one := range said.Homes {
		if _, err := w.keepIntroduced(ctx, me.data, via.ID, one); err != nil {
			return nil, err
		}
		w.sentWords.note(wordOf(0, me.user.PK, "met", one.Server.ID), w.now())
	}
	return said.Own, nil
}

// reachHome is the server someone of another server is at home on, and their
// ID there, reached as the caller: one met through a server not theirs is
// asked of it first, once in a while for each server the caller meets.
func (w *web) reachHome(ctx context.Context, me caller, person int64) (store.RemoteServer, string, error) {
	server, theirs, err := me.data.HomeOf(ctx, person)
	if err != nil {
		return store.RemoteServer{}, "", slackapi.Refuse("user_not_found")
	}
	// One their server said is its own isn't asked again a while.
	if through, rowID, ok := me.data.MetThrough(ctx, person); ok && !w.sentWords.was(wordOf(person, 0, "own"), w.now()) &&
		(through == server || !w.sentWords.was(wordOf(0, me.user.PK, "met", server), w.now())) {
		via, err := me.data.RemoteServerByID(ctx, through)
		if err != nil || !via.Connected() {
			return store.RemoteServer{}, "", slackapi.Refuse("not_connected")
		}
		// One that can't be reached now leaves them as they are known: what
		// is sent them waits for it.
		own, err := w.meetThrough(ctx, me, via, []string{rowID}, "")
		var refusal *slackapi.Error
		if asRefusal(err, &refusal) && refusal.Code != "remote_unreachable" {
			return store.RemoteServer{}, "", err
		}
		if slices.Contains(own, rowID) {
			w.sentWords.note(wordOf(person, 0, "own"), w.now())
		}
		if server, theirs, err = me.data.HomeOf(ctx, person); err != nil {
			return store.RemoteServer{}, "", slackapi.Refuse("user_not_found")
		}
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		return known, "", slackapi.Refuse("not_connected")
	}
	return known, theirs, nil
}

// meetAt asks the servers keeping channels the caller is in with others to
// introduce the server at an address, which one of them shares with this
// one: each in turn, however many, until one does.
func (w *web) meetAt(ctx context.Context, me caller, origin string) bool {
	hosts, err := me.data.HostsOf(ctx, me.user.PK)
	if err != nil {
		return false
	}
	for _, id := range hosts {
		via, err := me.data.RemoteServerByID(ctx, id)
		if err != nil || !via.Connected() || strings.TrimSuffix(via.Address, strings.TrimSuffix(Prefix, "/")) == strings.TrimRight(origin, "/") {
			continue
		}
		if _, err := w.meetThrough(ctx, me, via, nil, origin); err == nil {
			return true
		}
	}
	return false
}
