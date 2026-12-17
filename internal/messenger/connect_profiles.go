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
// pronunciation. A server opening the profile of one of its people kept
// elsewhere asks that server (people.profile), which answers only for those
// in a conversation it shares with it, as far as their workspace lets.

// profileFresh is how long a profile asked of another server is taken as
// it is.
const profileFresh = 10 * time.Minute

type profilesAsked struct {
	mu   sync.Mutex
	when map[int64]time.Time
}

// refreshRemoteProfile asks a person's own server for their profile, when
// it wasn't asked a while.
func (w *web) refreshRemoteProfile(ctx context.Context, me caller, person store.Person) {
	if person.Kind != "remote" || w.outsideOff() {
		return
	}
	w.profiles.mu.Lock()
	if w.profiles.when == nil {
		w.profiles.when = map[int64]time.Time{}
	}
	if asked, ok := w.profiles.when[person.PK]; ok && time.Since(asked) < profileFresh {
		w.profiles.mu.Unlock()
		return
	}
	w.profiles.when[person.PK] = time.Now()
	w.profiles.mu.Unlock()
	server, theirs, err := me.data.RemotePerson(ctx, person.ID)
	if err != nil {
		return
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		return
	}
	asking, cancel := context.WithTimeout(ctx, lookupWait)
	defer cancel()
	answer, err := w.federate(asking, me.data, known.Address, "people.profile", map[string]any{"user": theirs})
	profile, _ := answer["profile"].(map[string]any)
	if err != nil || profile == nil {
		return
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
	_ = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.EditProfile(person.PK, me.workspace.Org, edit, w.now()); err != nil {
			return err
		}
		return writer.SetPref(person.PK, "tz", mcpArg(profile, "tz"))
	})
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
	if shares, err := data.SharesWith(ctx, server, person.PK); err != nil || !shares {
		return map[string]any{}, nil
	}
	profile := map[string]any{"real_name": person.RealName}
	if set, err := settingsOf(ctx, data, workspace.ID); err == nil && set.ConnectProfile == "standard" {
		profile["display_name"], profile["title"], profile["pronouns"] = person.DisplayName, person.Profile.Title, person.Profile.Pronouns
		profile["name_pronunciation"], profile["tz"] = person.Profile.NamePronunciation, person.Profile.TZ
		if person.Profile.StatusExpires == 0 || person.Profile.StatusExpires > w.now().Unix() {
			profile["status_text"], profile["status_emoji"], profile["status_expiration"] = person.Profile.StatusText, person.Profile.StatusEmoji, person.Profile.StatusExpires
		}
	}
	return map[string]any{"profile": profile}, nil
}
