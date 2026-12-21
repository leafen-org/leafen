package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What another organization sees of someone here (관리 › 설정 › Slack
// Connect 멤버 프로필): their name and photo by default, or the standard work
// details too — title, status, local time, pronouns and the name's
// pronunciation —, and whether its people may share their contact. A server
// opening the profile of someone of another kept here asks their own server
// (people.profile), which answers only for those in a conversation shared
// with it or with its people, as far as their workspace lets.

// profileFresh is how long a profile asked of another server is taken as
// it is.
const profileFresh = 10 * time.Minute

type profilesAsked struct {
	mu   sync.Mutex
	when map[int64]time.Time
}

// due says whether someone's profile wasn't asked a while, and counts it
// asked now.
func (asked *profilesAsked) due(person int64) bool {
	asked.mu.Lock()
	defer asked.mu.Unlock()
	if asked.when == nil {
		asked.when = map[int64]time.Time{}
	}
	if at, ok := asked.when[person]; ok && time.Since(at) < profileFresh {
		return false
	}
	asked.when[person] = time.Now()
	return true
}

// refreshRemoteProfile asks a person's own server for their profile, when
// it wasn't asked a while.
func (w *web) refreshRemoteProfile(ctx context.Context, me caller, person store.Person) {
	if person.Kind != "remote" || w.outsideRefused() != nil || !w.profiles.due(person.PK) {
		return
	}
	server, theirs, err := me.data.HomeOf(ctx, person.PK)
	if err != nil {
		return
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		return
	}
	asking, cancel := context.WithTimeout(ctx, lookupWait)
	defer cancel()
	_, _ = w.askProfile(asking, me, person, known, theirs)
}

// contactSharingNow is who may share the contact of someone of another
// server, as their own server says when they are shared: a preference
// changed there stops it at once, and one whose server can't be asked is
// shared by no one until it can.
func (w *web) contactSharingNow(ctx context.Context, me caller, person store.Person) (string, error) {
	known, theirs, err := w.reachHome(ctx, me, person.PK)
	if err != nil {
		return "", err
	}
	_ = w.profiles.due(person.PK)
	told, err := w.askProfile(ctx, me, person, known, theirs)
	var refusal *slackapi.Error
	switch {
	case asRefusal(err, &refusal):
		return "", refusal
	case err != nil:
		return "", slackapi.Refuse("user_server_unreachable")
	case !told:
		return "", slackapi.Refuse("user_not_found")
	}
	prefs, err := me.data.Prefs(ctx, person.PK)
	if err != nil {
		return "", err
	}
	return prefs[contactPref], nil
}

// askProfile asks a person's server for their profile and keeps what it
// tells: false when it tells nothing of them, someone none of this server's
// people are in a conversation with.
func (w *web) askProfile(ctx context.Context, me caller, person store.Person, known store.RemoteServer, theirs string) (bool, error) {
	answer, err := w.federate(ctx, me.data, known.Address, "people.profile", map[string]any{"user": theirs})
	if err != nil {
		return false, err
	}
	profile, _ := answer["profile"].(map[string]any)
	if profile == nil {
		return false, nil
	}
	text := func(key string) *string {
		value := mcpArg(profile, key)
		return &value
	}
	expires := int64(0)
	if raw, ok := profile["status_expiration"].(float64); ok {
		expires = int64(raw)
	}
	edit := store.ProfileEdit{RealName: text("real_name"), DisplayName: text("display_name"), Title: text("title"), Pronouns: text("pronouns"),
		NamePronunciation: text("name_pronunciation"), StatusText: text("status_text"), StatusEmoji: text("status_emoji"), StatusExpires: &expires}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.EditProfile(person.PK, me.workspace.Org, edit, w.now()); err != nil {
			return err
		}
		// Whether people of other organizations may share their contact:
		// a word not known is taken as the narrowest.
		sharing := mcpArg(profile, contactPref)
		if sharing != "" && sharing != "org" {
			sharing = "nobody"
		}
		if err := writer.SetPref(person.PK, contactPref, sharing); err != nil {
			return err
		}
		return writer.SetPref(person.PK, "tz", mcpArg(profile, "tz"))
	}); err != nil {
		return false, err
	}
	w.keepTheirPhoto(ctx, me, person, known.Address, profile["photo"])
	return true, nil
}

// takeProfile answers a connected server's asking for the profile of
// someone here it shares a conversation with.
func (w *web) takeProfile(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		User string `json:"user"`
	}
	if err := json.Unmarshal(body, &asked); err != nil || asked.User == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	workspace, ok := w.personWorkspace(ctx, data, asked.User)
	if !ok {
		return map[string]any{}, nil
	}
	person, err := data.PersonByID(ctx, workspace, asked.User)
	if err != nil {
		return map[string]any{}, nil
	}
	// One in a conversation shared with that server, or with its people met
	// in a channel a third keeps.
	shares, err := data.SharesWith(ctx, server, person.PK)
	if err == nil && !shares {
		shares, err = data.MeetsPeopleOf(ctx, server, person.PK)
	}
	if err != nil || !shares {
		return map[string]any{}, nil
	}
	profile := map[string]any{"real_name": person.RealName, "photo": photoShownOutside(person.Profile)}
	if prefs, err := data.Prefs(ctx, person.PK); err == nil {
		profile[contactPref] = prefs[contactPref]
	}
	if set, err := settingsOf(ctx, data, workspace.ID); err == nil && set.ConnectProfile == "standard" {
		profile["display_name"], profile["title"], profile["pronouns"] = person.DisplayName, person.Profile.Title, person.Profile.Pronouns
		profile["name_pronunciation"], profile["tz"] = person.Profile.NamePronunciation, person.Profile.TZ
		if person.Profile.StatusExpires == 0 || person.Profile.StatusExpires > w.now().Unix() {
			profile["status_text"], profile["status_emoji"], profile["status_expiration"] = person.Profile.StatusText, person.Profile.StatusEmoji, person.Profile.StatusExpires
		}
	}
	return map[string]any{"profile": profile}, nil
}
