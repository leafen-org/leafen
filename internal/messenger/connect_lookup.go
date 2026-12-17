package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Finding someone of a connected organization by their email (Slack
// Connect discoverability): an email no one here has is asked of the servers
// this one shares with, each answering with its person only when they let
// anyone with their email find them (환경설정 › 비공개 및 가시성 › Slack
// Connect 검색 기능, connect_discoverable). Only a person's own screen asks;
// an app's token finds no one elsewhere.

const lookupWait = 3 * time.Second

// lookupElsewhere is someone of a connected server with an email, as a
// person here.
func (w *web) lookupElsewhere(ctx context.Context, me caller, email string) (store.User, bool) {
	if w.outsideOff() {
		return store.User{}, false
	}
	servers, err := me.data.TrustedServers(ctx)
	if err != nil {
		return store.User{}, false
	}
	for _, server := range servers {
		asking, cancel := context.WithTimeout(ctx, lookupWait)
		answer, err := w.federate(asking, me.data, server.Address, "people.lookup", map[string]any{"email": email})
		cancel()
		user, _ := answer["user"].(map[string]any)
		if err != nil || mcpArg(user, "id") == "" {
			continue
		}
		var found store.User
		if me.data.Write(ctx, func(writer *store.Writer) error {
			found, err = writer.RemoteUser(me.workspace.Org, server.ID, mcpArg(user, "id"), mcpArg(user, "name"), "", w.now())
			return err
		}) == nil {
			return found, true
		}
	}
	return store.User{}, false
}

// takePeopleLookup answers a connected server's asking for someone here by
// their email.
func (w *web) takePeopleLookup(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(body, &asked); err != nil || !strings.Contains(asked.Email, "@") {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	// A few a minute: emails tried one after another learn nothing more.
	if !w.federationRates.allow("lookup:"+server, lookupsPerServer, w.now()) {
		return map[string]any{}, nil
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	for _, workspace := range workspaces {
		people, err := data.People(ctx, workspace)
		if err != nil {
			return nil, err
		}
		for _, person := range people {
			if !strings.EqualFold(person.Profile.Email, asked.Email) || person.Deactivated || !person.Here() || person.App != "" || person.Kind != "person" {
				continue
			}
			prefs, err := data.Prefs(ctx, person.PK)
			if err != nil || prefs["connect_discoverable"] == "nobody" {
				return map[string]any{}, nil
			}
			// The workspace may keep its members from being found at all; one
			// in several is found where one of them lets it.
			if set, err := settingsOf(ctx, data, workspace.ID); err != nil || !set.ConnectOn || !set.ConnectFindable {
				continue
			}
			return map[string]any{"user": map[string]any{"id": person.ID, "name": person.Name()}}, nil
		}
	}
	return map[string]any{}, nil
}
