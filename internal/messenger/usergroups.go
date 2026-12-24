package messenger

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/nameform"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// User groups, as the Web API has them: usergroups.create, .update, .disable,
// .enable and .list, and their people with usergroups.users.list and .update. A
// message calls on a group as <!subteam^S…>; a group's people come into its
// channels; the workspace hears subteam_created and subteam_updated. A
// workspace's members make and change them, guests don't.
func (w *web) registerUsergroups(api *slackapi.API) {
	api.Handle(usergroupsCreateMethod, changing(w.usergroupsCreate))
	api.Handle(usergroupsUpdateMethod, changing(w.usergroupsUpdate))
	api.Handle(usergroupsDisableMethod, changing(w.usergroupsEnable(false)))
	api.Handle(usergroupsEnableMethod, changing(w.usergroupsEnable(true)))
	api.Handle(usergroupsListMethod, reading(w.usergroupsList))
	api.Handle(usergroupsUsersListMethod, reading(w.usergroupsUsersList))
	api.Handle(usergroupsUsersUpdateMethod, changing(w.usergroupsUsersUpdate))
}

// handleForm is what a handle may be: lower case letters of any alphabet,
// digits, ".", "-" and "_", no spaces.
// 80 letters at most, counted apart (bounded_rules.go).
var handleForm = boundedRule{rule: regexp.MustCompile(`^[` + nameform.Lower + `][` + nameform.Lower + `._-]*$`), most: 80}

func usergroupObject(workspace store.Workspace, group store.Usergroup, users bool) usergroupWire {
	object := usergroupWire{
		ID: group.ID, TeamID: workspace.ID, IsUsergroup: true, IsSubteam: true, Name: group.Name, Description: group.Description,
		Handle: group.Handle, DateCreate: group.CreatedAt, DateUpdate: group.UpdatedAt, DateDelete: group.DisabledAt,
		CreatedBy: group.CreatedBy, UpdatedBy: group.CreatedBy,
		Prefs: usergroupPrefsWire{Channels: group.Channels, Groups: []string{}}, UserCount: len(group.Users),
		// Whose people the server says (idp_groups.go): nobody here changes them.
		IsIDPGroup: group.Company != "", IsMembershipLocked: group.Company != "",
	}
	if users {
		object.Users = &group.Users
	}
	return object
}

// maker is a caller who may make and change user groups.
func (w *web) maker(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, err
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return me, err
	}
	return me, w.allowed(ctx, me, isAdmin(self.Role), func(set rules) string { return set.Groups })
}

// readUsergroup takes a group's name, handle and description from a call.
func readUsergroup(call *slackapi.Call, group *store.Usergroup) error {
	if name, given := call.Args["name"].(string); given || group.ID == "" {
		group.Name = strings.TrimSpace(name)
	}
	if handle, given := call.Args["handle"].(string); given {
		group.Handle = strings.TrimPrefix(strings.TrimSpace(handle), "@")
	}
	if description, given := call.Args["description"].(string); given {
		group.Description = strings.TrimSpace(description)
	}
	switch {
	case group.Name == "":
		return slackapi.Refuse("no_name")
	case utf8.RuneCountInString(group.Name) > 100 || utf8.RuneCountInString(group.Description) > 140:
		return slackapi.Refuse("too_long")
	case group.Handle == "":
		// With none given, one is made of the name.
		group.Handle = strings.Join(strings.Fields(strings.ToLower(group.Name)), "-")
	}
	if !handleForm.MatchString(group.Handle) || slices.Contains([]string{"here", "channel", "everyone"}, group.Handle) {
		return slackapi.Refuse("invalid_handle")
	}
	return nil
}

// listed splits a comma separated argument.
func listed(call *slackapi.Call, name string) []string {
	found := []string{}
	// Slack's own libraries write a list in JSON, others with commas; what is
	// neither names nothing.
	given, _ := names(call, name)
	had := map[string]bool{}
	for _, one := range given {
		if one = strings.TrimSpace(one); one != "" && !had[one] {
			had[one] = true
			found = append(found, one)
		}
	}
	return found
}

// groupPeople are the people a call names, all of them in the workspace.
func (w *web) groupPeople(ctx context.Context, me caller, named []string) ([]store.Person, error) {
	people := []store.Person{}
	for _, id := range named {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && (person.Role == "" || person.Deactivated)) {
			return nil, slackapi.Refuse("invalid_users")
		}
		if err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, nil
}

// groupChannels are the channels a call names, which the caller can see.
func (w *web) groupChannels(ctx context.Context, me caller, named []string) ([]store.Channel, error) {
	channels := []store.Channel{}
	for _, id := range named {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && channel.Kind != "public" && channel.Kind != "private") {
			return nil, slackapi.Refuse("channel_not_found")
		}
		if err != nil {
			return nil, err
		}
		if channel.Kind == "private" && !channel.IsMember {
			return nil, slackapi.Refuse("channel_not_found")
		}
		channels = append(channels, channel)
	}
	return channels, nil
}

// keepUsergroup keeps a group with its people and channels (nil leaves
// either), brings those who came into its channels and its people into the
// channels it was given, and tells the workspace: who left one of its
// channels stays out of it when the group changes otherwise.
func (w *web) keepUsergroup(ctx context.Context, me caller, group store.Usergroup, people []store.Person, channels []store.Channel, event string) (slackapi.Result, error) {
	return w.changeUsergroup(ctx, me, group, func(writer *store.Writer) error {
		if people == nil {
			return nil
		}
		return writer.SetUsergroupUsers(group.ID, numbersOf(people), w.now())
	}, channels, event)
}

func numbersOf(people []store.Person) []int64 {
	pks := make([]int64, 0, len(people))
	for _, person := range people {
		pks = append(pks, person.PK)
	}
	return pks
}

// changeUsergroup keeps a group with its people changed as users does.
func (w *web) changeUsergroup(ctx context.Context, me caller, group store.Usergroup, users func(*store.Writer) error, channels []store.Channel, event string) (slackapi.Result, error) {
	now := w.now()
	before, err := me.data.Usergroup(ctx, me.workspace.Org, group.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KeepUsergroup(group, me.user.PK, me.workspace.ID, now); err != nil {
			return err
		}
		if err := users(writer); err != nil {
			return err
		}
		if channels != nil {
			pks := make([]int64, 0, len(channels))
			for _, channel := range channels {
				pks = append(pks, channel.PK)
			}
			return writer.SetUsergroupChannels(group.ID, pks)
		}
		return nil
	})
	if errors.Is(err, store.ErrHandleTaken) {
		return nil, slackapi.Refuse("handle_already_exists")
	}
	if err != nil {
		return nil, err
	}
	kept, err := me.data.Usergroup(ctx, me.workspace.Org, group.ID)
	if err != nil {
		return nil, err
	}
	came := without(kept.Users, before.Users)
	if err := w.fillGroupChannels(ctx, me, kept, came, kept.Channels); err != nil {
		return nil, err
	}
	if err := w.fillGroupChannels(ctx, me, kept, without(kept.Users, came), without(kept.Channels, before.Channels)); err != nil {
		return nil, err
	}
	if err := w.keepToGroups(ctx, me, kept.ID, without(before.Users, kept.Users)); err != nil {
		return nil, err
	}
	w.sendToOrg(ctx, me, realtime.Event(slackapi.Fields(subteamEventWire{Type: event, Subteam: usergroupObject(me.workspace, kept, true)})))
	if event == "subteam_updated" {
		w.tellMembersChanged(ctx, me, before, kept, came)
	}
	return slackapi.Answer(usergroupAnswer{Usergroup: usergroupObject(me.workspace, kept, true)}), nil
}

// tellMembersChanged tells who came into a group and who left it, as
// Slack's subteam_members_changed, and each of them alone that they did
// (subteam_self_added, subteam_self_removed).
func (w *web) tellMembersChanged(ctx context.Context, me caller, before, kept store.Usergroup, came []string) {
	left := without(before.Users, kept.Users)
	if len(came)+len(left) == 0 {
		return
	}
	w.sendToOrg(ctx, me, realtime.Event(slackapi.Fields(subteamMembersChangedEventWire{Type: subteamMembersChangedEvent, SubteamID: kept.ID, TeamID: me.workspace.ID,
		DatePreviousUpdate: before.UpdatedAt, DateUpdate: kept.UpdatedAt,
		AddedUsers: came, AddedUsersCount: strconv.Itoa(len(came)), RemovedUsers: left, RemovedUsersCount: strconv.Itoa(len(left))})))
	for kind, people := range map[string][]string{subteamSelfAddedEvent: came, subteamSelfRemovedEvent: left} {
		for _, id := range people {
			person, err := me.data.PersonByID(ctx, me.workspace, id)
			if err != nil || person.AccountID == "" {
				continue
			}
			// Told to that person alone: the apps that act for them hear it by
			// their token (selfKey), where the group is.
			told := realtime.Event(slackapi.Fields(subteamSelfEventWire{Type: kind, SubteamID: kept.ID}))
			told[selfKey], told[placesKey] = id, []string{me.workspace.ID}
			w.live.Send([]string{person.AccountID}, told)
		}
	}
}

// without are those of one list not in another.
func without(list, others []string) []string {
	gone := map[string]bool{}
	for _, one := range others {
		gone[one] = true
	}
	kept := []string{}
	for _, one := range list {
		if !gone[one] {
			kept = append(kept, one)
		}
	}
	return kept
}

// fillGroupChannels brings some of a group's people into some of its
// channels, while it is on.
func (w *web) fillGroupChannels(ctx context.Context, me caller, group store.Usergroup, users, channels []string) error {
	if group.DisabledAt != 0 || len(channels) == 0 || len(users) == 0 {
		return nil
	}
	people, err := w.groupPeople(ctx, me, users)
	if err != nil {
		return err
	}
	for _, id := range channels {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && channel.Archived) {
			continue
		}
		if err != nil {
			return err
		}
		// Those of its workspaces alone: the group's others can't see it (channel_places.go).
		in := []store.Person{}
		for _, person := range people {
			if outside, err := me.data.OutsidePlaces(ctx, channel.PK, person.PK); err != nil {
				return err
			} else if !outside {
				in = append(in, person)
			}
		}
		if _, err := w.addPeople(ctx, me, channel, in); err != nil {
			return err
		}
	}
	return nil
}

func (w *web) usergroupsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.maker(ctx, call)
	if err != nil {
		return nil, err
	}
	group := store.Usergroup{Org: me.workspace.Org}
	if err := readUsergroup(call, &group); err != nil {
		return nil, err
	}
	if group.ID, err = ids.New(ids.UserGroup); err != nil {
		return nil, err
	}
	people, err := w.groupPeople(ctx, me, listed(call, "users"))
	if err != nil {
		return nil, err
	}
	channels, err := w.groupChannels(ctx, me, listed(call, "channels"))
	if err != nil {
		return nil, err
	}
	return w.keepUsergroup(ctx, me, group, people, channels, "subteam_created")
}

// usergroupNamed is the group a call names: a company group is one once it
// was made one to call on.
func (w *web) usergroupNamed(ctx context.Context, me caller, call *slackapi.Call) (store.Usergroup, error) {
	group, err := me.data.Usergroup(ctx, me.workspace.Org, arg(call, "usergroup"))
	if errors.Is(err, store.ErrNotFound) || err == nil && group.Company != "" && group.Handle == "" {
		return group, slackapi.Refuse("no_such_subteam")
	}
	return group, err
}

func (w *web) usergroupsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.maker(ctx, call)
	if err != nil {
		return nil, err
	}
	group, err := w.usergroupNamed(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if group.Company != "" {
		return w.companyUsergroupChanged(ctx, me, group, call)
	}
	if err := readUsergroup(call, &group); err != nil {
		return nil, err
	}
	var channels []store.Channel
	if _, given := call.Args["channels"]; given {
		if channels, err = w.groupChannels(ctx, me, listed(call, "channels")); err != nil {
			return nil, err
		}
	}
	return w.keepUsergroup(ctx, me, group, nil, channels, "subteam_updated")
}

func (w *web) usergroupsEnable(on bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.maker(ctx, call)
		if err != nil {
			return nil, err
		}
		group, err := w.usergroupNamed(ctx, me, call)
		if err != nil {
			return nil, err
		}
		if group.Company != "" {
			if err := w.mayChangeCompanyGroup(ctx, me); err != nil {
				return nil, err
			}
			kept, err := w.changeCompanyGroup(ctx, me, group, companyChange{on: &on})
			return slackapi.Answer(usergroupAnswer{Usergroup: usergroupObject(me.workspace, kept, true)}), err
		}
		if err = me.data.Write(ctx, func(writer *store.Writer) error { return writer.EnableUsergroup(group, on, w.now()) }); err != nil {
			return nil, handleRefusal(err)
		}
		// Turned on again, its people are not brought back into channels
		// they left.
		if group, err = me.data.Usergroup(ctx, me.workspace.Org, group.ID); err != nil {
			return nil, err
		}
		w.sendToOrg(ctx, me, realtime.Event(slackapi.Fields(subteamEventWire{Type: subteamUpdatedEvent, Subteam: usergroupObject(me.workspace, group, true)})))
		return slackapi.Answer(usergroupAnswer{Usergroup: usergroupObject(me.workspace, group, true)}), nil
	}
}

func (w *web) usergroupsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	groups, err := me.data.Usergroups(ctx, me.workspace.Org, flag(call, "include_disabled"))
	if err != nil {
		return nil, err
	}
	list := make([]usergroupWire, 0, len(groups))
	for _, group := range groups {
		list = append(list, usergroupObject(me.workspace, group, flag(call, "include_users")))
	}
	return slackapi.Answer(usergroupsListAnswer{Usergroups: list}), nil
}

func (w *web) usergroupsUsersList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	group, err := w.usergroupNamed(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if group.DisabledAt != 0 && !flag(call, "include_disabled") {
		return nil, slackapi.Refuse("no_such_subteam")
	}
	return slackapi.Answer(usergroupUsersAnswer{Users: group.Users}), nil
}

func (w *web) usergroupsUsersUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.maker(ctx, call)
	if err != nil {
		return nil, err
	}
	group, err := w.usergroupNamed(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if group.Company != "" {
		return nil, slackapi.Refuse("permission_denied")
	}
	named := listed(call, "users")
	if len(named) == 0 {
		return nil, slackapi.Refuse("no_users_provided")
	}
	people, err := w.groupPeople(ctx, me, named)
	if err != nil {
		return nil, err
	}
	return w.keepUsergroup(ctx, me, group, people, nil, "subteam_updated")
}
