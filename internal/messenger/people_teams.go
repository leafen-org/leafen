package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Whose people a workspace lists: its own — and, for its screens, those of
// other servers met in its shared channels, each of their own organization,
// as Slack's user object names someone of another organization by their
// team — never counted, added or suggested as one of the workspace's.

// everyoneOf are the people of the caller's workspaces, each once (as of
// the first they share), as Slack's Grid lists an organization's — or of the
// one team_id names, one of theirs (team_access_not_granted otherwise).
func (w *web) everyoneOf(ctx context.Context, me caller, team string) ([]store.Person, error) {
	places := me.places()
	if team != "" && me.app == "" && me.bot == "" {
		place, ok := me.in(team)
		if !ok {
			return nil, slackapi.Refuse("team_access_not_granted")
		}
		places = []store.Workspace{place}
	}
	if len(places) == 1 {
		return me.data.People(ctx, places[0])
	}
	seen := map[int64]bool{}
	everyone := []store.Person{}
	for _, place := range places {
		people, err := me.data.People(ctx, place)
		if err != nil {
			return nil, err
		}
		for _, person := range people {
			if !seen[person.PK] {
				seen[person.PK] = true
				everyone = append(everyone, person)
			}
		}
	}
	return everyone, nil
}

// outsideTeams are, by the ID here of each person of another server, the ID
// of their organization: the one of that server connected here, else the
// last one that was.
func outsideTeams(ctx context.Context, data *store.Store) (map[string]string, error) {
	teams, err := data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	of := map[string]store.ExternalTeam{}
	for _, team := range teams {
		was, known := of[team.Server]
		if team.Server != "" && (!known || was.Ended != 0 && (team.Ended == 0 || team.ConnectedAt > was.ConnectedAt)) {
			of[team.Server] = team
		}
	}
	found := map[string]string{}
	for server, team := range of {
		theirs, err := data.TheirIDs(ctx, server)
		if err != nil {
			return nil, err
		}
		for here := range theirs {
			found[here] = team.ID
		}
	}
	return found, nil
}

// outsider is someone of another server's organization, met in a shared
// channel. As Slack's, users.list leaves them out — users.info reads them
// ("cross-team user ID not found in users.list") —; this server's own
// screens ask for them too (include_external), to name them wherever they
// wrote.
func outsider(person store.Person) bool {
	return person.Kind == "remote"
}

// ofTeam is a person as users.list and users.info show them, of their
// organization where it is another's ("" for this one's).
func ofTeam(object map[string]any, team string) map[string]any {
	if team != "" {
		object["team_id"] = team
		if profile, ok := object["profile"].(map[string]any); ok {
			profile["team"] = team
		}
	}
	return object
}

// writersTeams has each message of someone of another server's
// organization say their team, as Slack's messages say their writer's.
func writersTeams(ctx context.Context, data *store.Store, people map[int64]store.Person, messages []messageWire) error {
	var outside map[string]string
	for at := range messages {
		for _, person := range people {
			if !outsider(person) || messages[at].User != person.ID {
				continue
			}
			if outside == nil {
				var err error
				if outside, err = outsideTeams(ctx, data); err != nil {
					return err
				}
			}
			if team := outside[person.ID]; team != "" {
				messages[at].Team = team
			}
		}
	}
	return nil
}
