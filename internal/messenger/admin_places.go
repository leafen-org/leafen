package messenger

import (
	"context"
	"encoding/csv"
	"io"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An organization's several workspaces, as Slack's Grid administers them:
// the workspace a call is about (team_id), its workspaces listed and how
// each is found, a person put in one, channels moved to one, and a user
// group made available in some.

func (w *web) registerAdminPlaces(api *slackapi.API) {
	api.Handle("admin.teams.settings.setDiscoverability", changing(w.adminDiscoverability))
	api.Handle("admin.users.assign", changing(w.adminAssign))
	// The messenger's own, for its screens: what goes with the workspace as
	// it is deleted, and deleting it (Slack's own page does both).
	api.Handle("admin.workspace.deletion", reading(w.workspaceDeletion))
	api.Handle("admin.workspace.delete", changing(w.workspaceDelete))
	api.Handle("admin.conversations.bulkMove", changing(w.adminBulkMove))
	api.Handle("admin.usergroups.addTeams", changing(w.adminGroupTeams))
	api.Handle("admin.usergroups.removeTeams", changing(w.adminGroupTeamsOff))
	api.Handle("admin.usergroups.uploadUsers", slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: groupFileMost + 1<<20, Run: w.adminGroupUpload})
	// The messenger's own, for its screens: the organization's workspaces a
	// person may find, and joining an open one (Slack's workspace directory).
	api.Handle("workspaces.list", reading(w.workspacesList))
	api.Handle("workspaces.join", changing(w.workspacesJoin))
	api.Handle("workspaces.request", changing(w.workspacesRequest))
	api.Handle("workspaces.leave", changing(w.workspacesLeave))
}

// adminIn is the caller as an administrator of the workspace a call names
// (team_id — their first when it names none): one of its admins or owners,
// or of its organization's, who look after each of its workspaces.
func (w *web) adminIn(ctx context.Context, call *slackapi.Call) (caller, error) {
	team := arg(call, "team_id")
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, err
	}
	if team == "" || team == me.workspace.ID {
		return w.adminOf(ctx, call)
	}
	place, err := w.orgWorkspace(ctx, me, team)
	if err != nil {
		return me, err
	}
	person, err := me.data.PersonByID(ctx, place, me.user.ID)
	if err != nil {
		return me, err
	}
	if !isAdmin(person.Role) {
		role, err := me.data.OrgRole(ctx, place.Org, me.user.PK)
		if err != nil {
			return me, err
		}
		if !isAdmin(role) {
			return me, slackapi.Refuse("not_an_admin")
		}
	}
	me.workspace = place
	return me, nil
}

// orgWorkspace is a workspace of the caller's organization by its ID.
func (w *web) orgWorkspace(ctx context.Context, me caller, id string) (store.Workspace, error) {
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return store.Workspace{}, err
	}
	for _, one := range all {
		if one.ID == id && one.Org == me.workspace.Org {
			return one, nil
		}
	}
	return store.Workspace{}, slackapi.Refuse("team_not_found")
}

// discoverabilities are Slack's API words for how a workspace is found, and
// what the messenger keeps them as (Slack's Open, By request, By invite
// only and Hidden).
var discoverabilities = map[string]string{"open": "open", "invite_only": "request", "closed": "invite_only", "unlisted": "hidden"}

// discoverabilityWord is what the API says of how a workspace is found.
func discoverabilityWord(kept string) string {
	for word, value := range discoverabilities {
		if value == kept {
			return word
		}
	}
	return "closed"
}

func (w *web) adminDiscoverability(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	value, ok := discoverabilities[arg(call, "discoverability")]
	if !ok {
		return nil, slackapi.Refuse("invalid_discoverability")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetDiscoverability(me.workspace.ID, value) }); err != nil {
		return nil, err
	}
	w.sendToOrg(ctx, me, realtime.Event{"type": "workspace_changed"})
	return slackapi.Result{}, nil
}

// adminAssign puts a person of the organization in a workspace of it, as
// Slack's admin.users.assign: a member, or a guest (is_restricted, or
// is_ultra_restricted for one channel), coming into its general channels and
// those channel_ids names.
func (w *web) adminAssign(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
	if err != nil {
		return nil, found(err, "user_not_found")
	}
	if role, err := me.data.OrgRole(ctx, me.workspace.Org, person.PK); err != nil {
		return nil, err
	} else if role == "" {
		return nil, slackapi.Refuse("user_not_found")
	}
	if person.Role != "" && !person.Deactivated {
		return nil, slackapi.Refuse("user_already_team_member")
	}
	role := "member"
	switch {
	case flag(call, "is_ultra_restricted"):
		role = "single_channel_guest"
	case flag(call, "is_restricted"):
		role = "multi_channel_guest"
	}
	var channels []store.Channel
	for _, id := range listed(call, "channel_ids") {
		channel, err := w.anyChannel(ctx, me, id)
		if err != nil {
			return nil, err
		}
		channels = append(channels, channel)
	}
	if role == "single_channel_guest" && len(channels) != 1 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if err := w.putIn(ctx, me, me.workspace, person, role, channels, "user_added_to_team"); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// putIn puts a person in a workspace with a role, in its general channels
// (a member) and in some more, as Slack's do when someone comes in, and has
// their screens and the workspace's know it.
func (w *web) putIn(ctx context.Context, me caller, place store.Workspace, person store.Person, role string, channels []store.Channel, action string) error {
	now := w.now()
	joined := map[int64]int64{}
	shown, err := joinLinesShown(ctx, me.data, place.ID)
	if err != nil {
		return err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.JoinWorkspace(place.ID, person.PK, role, now); err != nil {
			return err
		}
		var into []int64
		if !strings.HasSuffix(role, "_guest") {
			general, err := writer.JoinGeneral(place.ID, person.PK, now)
			if err != nil {
				return err
			}
			into = general
		}
		for _, channel := range channels {
			if !slices.Contains(into, channel.PK) {
				if err := writer.Join(channel.PK, person.PK, now); err != nil {
					return restrictedRefusal(err)
				}
				into = append(into, channel.PK)
			}
		}
		if err := sayJoined(writer, into, person.PK, now, joined, shown); err != nil {
			return err
		}
		return w.audit(writer, me, action, userEntity(person), map[string]any{"team_id": place.ID})
	})
	if err != nil {
		return err
	}
	w.people.forget(person.AccountID)
	user := store.User{PK: person.PK, ID: person.ID}
	w.people.tellCame(ctx, me.data, user, place)
	w.people.announceJoins(ctx, me.data, user, place, joined)
	w.live.Send([]string{person.AccountID}, realtime.Event{"type": "workspace_changed"})
	_, err = w.personChanged(ctx, me, person.PK)
	return err
}

// adminBulkMove moves channels of one workspace to another of the
// organization, as Slack's admin.conversations.bulkMove: a channel already
// in more than one, or whose name the other has, stays and is said not
// moved.
func (w *web) adminBulkMove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	target, err := w.orgWorkspace(ctx, me, arg(call, "target_team_id"))
	if err != nil {
		return nil, slackapi.Refuse("invalid_target_team")
	}
	ids := listed(call, "channel_ids")
	if len(ids) == 0 {
		return nil, slackapi.Refuse("missing_argument")
	}
	notMoved := []string{}
	for _, id := range ids {
		channel, err := w.anyChannel(ctx, me, id)
		if err != nil || channel.OrgWide || len(channel.Workspaces) != 1 || channel.General {
			notMoved = append(notMoved, id)
			continue
		}
		if channel.Workspaces[0] == target.ID {
			continue
		}
		taken, err := me.data.NameTakenIn(ctx, channel.Org, channel.Name, []string{target.ID}, channel.PK)
		if err != nil {
			return nil, err
		}
		if taken {
			notMoved = append(notMoved, id)
			continue
		}
		before := channel.Workspaces
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.PlaceChannel(channel.PK, []string{target.ID}, false); err != nil {
				return err
			}
			return w.audit(writer, me, "channel_moved", map[string]any{"type": "channel", "channel": map[string]any{"id": channel.ID, "name": channel.Name, "privacy": channel.Kind}},
				map[string]any{"team_id": target.ID})
		}); err != nil {
			return nil, err
		}
		if accounts, err := me.data.PlacesAccounts(ctx, append(before, target.ID)); err == nil {
			w.live.Send(accounts, realtime.Event{"type": "channel_created", "channel": map[string]any{
				"id": channel.ID, "name": channel.Name, "created": channel.CreatedAt, "creator": channel.Creator, "context_team_id": target.ID,
			}})
		}
	}
	answer := slackapi.Result{"bulk_action_id": "Ba" + strings.ToUpper(newSecret("", 4))}
	if len(notMoved) > 0 {
		answer["not_moved_ids"] = notMoved
	}
	return answer, nil
}

// groupFileMost is how large a CSV of a group's people may be: 15,000 lines,
// as Slack's limit, of an ID and an address each.
const groupFileMost = 15000 * 512

// adminGroupUpload adds to a user group the people a CSV names, a line each —
// their member ID, their email address —, as Slack's
// admin.usergroups.uploadUsers: guests and those not found are named back,
// the rest counted.
func (w *web) adminGroupUpload(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	group, err := me.data.Usergroup(ctx, me.workspace.Org, arg(call, "id"))
	if err != nil {
		return nil, found(err, "invalid_usergroup")
	}
	raw, err := uploadedText(call, "file", groupFileMost)
	if err != nil {
		return nil, err
	}
	lines, err := csv.NewReader(strings.NewReader(raw)).ReadAll()
	if err != nil {
		return nil, slackapi.Refuse("unable_to_parse_csv")
	}
	if len(lines) > 15000 {
		return nil, slackapi.Refuse("subteam_limit_exceeded")
	}
	people, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	byID, byMail := map[string]store.Person{}, map[string]store.Person{}
	for _, person := range people {
		byID[person.ID] = person
		if mail := strings.ToLower(person.Profile.Email); mail != "" {
			byMail[mail] = person
		}
	}
	added, invalid := []store.Person{}, []map[string]string{}
	for _, line := range lines {
		id, mail := "", ""
		if len(line) > 0 {
			id = strings.TrimSpace(line[0])
		}
		if len(line) > 1 {
			mail = strings.ToLower(strings.TrimSpace(line[1]))
		}
		person, ok := byID[id]
		if !ok {
			person, ok = byMail[mail]
		}
		switch {
		case !ok || person.Deactivated || person.Kind != "person":
			invalid = append(invalid, map[string]string{"user_id": id, "reason": "user_not_found"})
		case isGuest(person.Role):
			invalid = append(invalid, map[string]string{"user_id": person.ID, "reason": "guest_user"})
		default:
			added = append(added, person)
		}
	}
	if len(added) == 0 {
		return slackapi.Result{"invalid_users": invalid}, slackapi.Refuse("no_valid_users")
	}
	// Beside those in it, who may be of the organization's other workspaces.
	if _, err := w.changeUsergroup(ctx, me, group, func(writer *store.Writer) error {
		return writer.AddUsergroupUsers(group.ID, numbersOf(added), w.now())
	}, nil, "subteam_updated"); err != nil {
		return nil, err
	}
	return slackapi.Result{"successful_user_count": len(added), "invalid_users": invalid}, nil
}

// uploadedText is the text of a file a call uploads (a form's field), or
// given as words, within most bytes.
func uploadedText(call *slackapi.Call, field string, most int64) (string, error) {
	if form := call.Request.MultipartForm; form != nil && len(form.File[field]) > 0 {
		header := form.File[field][0]
		if header.Size > most {
			return "", slackapi.Refuse("too_large")
		}
		file, err := header.Open()
		if err != nil {
			return "", err
		}
		defer file.Close()
		raw, err := io.ReadAll(io.LimitReader(file, most))
		return string(raw), err
	}
	if words := arg(call, field); words != "" {
		return words, nil
	}
	return "", slackapi.Refuse("unable_to_parse_csv")
}

// adminGroupTeamsOff makes a user group one of some workspaces no longer, as
// Slack's admin.usergroups.removeTeams: those that aren't the
// organization's are named back (invalid_team_ids).
func (w *web) adminGroupTeamsOff(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	group, err := me.data.Usergroup(ctx, me.workspace.Org, arg(call, "usergroup_id"))
	if err != nil {
		return nil, found(err, "usergroup_not_found")
	}
	given := listed(call, "team_ids")
	if len(given) == 0 {
		return nil, slackapi.Refuse("no_team_ids_given")
	}
	places, wrong := []string{}, []string{}
	for _, id := range given {
		if place, err := w.orgWorkspace(ctx, me, id); err != nil {
			wrong = append(wrong, id)
		} else {
			places = append(places, place.ID)
		}
	}
	if len(wrong) > 0 {
		return slackapi.Result{"errors": wrong}, slackapi.Refuse("invalid_team_ids")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.GroupOutOfWorkspaces(group.ID, places) }); err != nil {
		return nil, err
	}
	w.sendToOrg(ctx, me, realtime.Event{"type": "subteam_updated", "subteam": map[string]any{"id": group.ID}})
	return slackapi.Result{}, nil
}

// adminGroupTeams makes a user group of the organization one of some of its
// workspaces too, as Slack's admin.usergroups.addTeams.
func (w *web) adminGroupTeams(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	group, err := me.data.Usergroup(ctx, me.workspace.Org, arg(call, "usergroup_id"))
	if err != nil {
		return nil, found(err, "invalid_usergroup")
	}
	var places []string
	for _, id := range listed(call, "team_ids") {
		place, err := w.orgWorkspace(ctx, me, id)
		if err != nil {
			return nil, slackapi.Refuse("invalid_team")
		}
		places = append(places, place.ID)
	}
	if len(places) == 0 {
		return nil, slackapi.Refuse("missing_argument")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.GroupInWorkspaces(group.ID, places) }); err != nil {
		return nil, err
	}
	w.sendToOrg(ctx, me, realtime.Event{"type": "subteam_updated", "subteam": map[string]any{"id": group.ID}})
	return slackapi.Result{}, nil
}
