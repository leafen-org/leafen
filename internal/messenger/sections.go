package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A person's sidebar sections (users.channelSections.*, the messenger's own, as
// the Web API documents none): their list, making one of their own (a name, an
// emoji, how it sorts), changing one (its name and emoji; how any sorts,
// filters and folds — the sidebar's own too, Starred, the channels, the direct
// messages and the apps, by their kinds' names), deleting one of their own (its
// conversations go back), and moving conversations into one. Each change is
// said to the person's own windows.
func (w *web) registerSections(api *slackapi.API) {
	api.Handle(usersChannelSectionsListMethod, reading(w.sectionsList))
	api.Handle(usersChannelSectionsCreateMethod, changing(w.sectionsCreate))
	api.Handle(usersChannelSectionsUpdateMethod, changing(w.sectionsUpdate))
	api.Handle(usersChannelSectionsDeleteMethod, changing(w.sectionsDelete))
	api.Handle(usersChannelSectionsBulkUpdateMethod, changing(w.sectionsMove))
	w.registerSharedSections(api)
}

var (
	sectionSorts   = map[string]bool{"alphabetical": true, "recent": true, "priority": true}
	sectionFilters = map[string]bool{"active": true, "unread": true, "mentions": true, "all": true}
	sectionTypes   = map[string]string{"custom": "standard", "channels": "channels", "direct_messages": "direct_messages", "stars": "stars", "recent_apps": "recent_apps"}
	// builtInSections are the sidebar's own, as they list, and how each sorts
	// before the person changes it: direct messages by recent activity.
	builtInSections = []string{"stars", "channels", "direct_messages", "recent_apps"}
	builtInSort     = map[string]string{"stars": "alphabetical", "channels": "alphabetical", "direct_messages": "recent", "recent_apps": "alphabetical"}
)

func sectionObject(section store.Section) channelSectionWire {
	return channelSectionWire{
		ChannelSectionID: section.ID, Type: sectionTypes[section.Kind], Name: section.Name, Emoji: section.Emoji,
		Sort: section.Sort, Filter: section.Filter, IsCollapsed: section.Collapsed,
		ChannelIDsPage: channelSectionPageWire{ChannelIDs: section.Conversations, Count: len(section.Conversations)},
	}
}

func (w *web) sectionsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	sections, err := me.data.Sections(ctx, me.user.PK, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	listed := []channelSectionWire{}
	has := map[string]bool{}
	for _, section := range sections {
		has[section.Kind] = true
		listed = append(listed, sectionObject(section))
	}
	// The built-in ones are there before the person changes them.
	for _, kind := range builtInSections {
		if !has[kind] {
			listed = append(listed, sectionObject(store.Section{ID: kind, Kind: kind, Sort: builtInSort[kind], Filter: "active", Conversations: []string{}}))
		}
	}
	return slackapi.Answer(channelSectionsAnswer{ChannelSections: listed}), nil
}

// sectionName is a section's name as given: there, and not too long.
func sectionName(call *slackapi.Call) (string, error) {
	name := strings.TrimSpace(arg(call, "name"))
	switch {
	case name == "":
		return "", slackapi.Refuse("invalid_name_required")
	case utf8.RuneCountInString(name) > 80:
		return "", slackapi.Refuse("invalid_name_maxlength")
	}
	return name, nil
}

func (w *web) sectionsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	name, err := sectionName(call)
	if err != nil {
		return nil, err
	}
	sort := arg(call, "sort")
	if sort == "" {
		sort = "alphabetical"
	} else if !sectionSorts[sort] {
		return nil, slackapi.Refuse("invalid_sort")
	}
	var id string
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		id, err = writer.CreateSection(me.user.PK, me.workspace.Org, name, arg(call, "emoji"), sort, w.now())
		return err
	}); err != nil {
		return nil, err
	}
	w.sectionsChanged(me)
	return slackapi.Answer(channelSectionMadeAnswer{ChannelSectionID: id}), nil
}

// sectionArg is a section named, the person's own: a built-in one by its
// kind's name (made to keep its settings).
func (w *web) sectionArg(writer *store.Writer, me caller, id string) (string, string, error) {
	if builtInSort[id] != "" {
		made, err := writer.BuiltInSection(me.user.PK, me.workspace.Org, id, w.now())
		return made, id, err
	}
	kind, err := writer.SectionOf(me.user.PK, id)
	if errors.Is(err, store.ErrNotFound) {
		return "", "", slackapi.Refuse("channel_section_not_found")
	}
	return id, kind, err
}

func (w *web) sectionsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	change := store.SectionChange{}
	if _, given := call.Args["name"]; given {
		name, err := sectionName(call)
		if err != nil {
			return nil, err
		}
		change.Name = &name
	}
	if emoji, given := call.Args["emoji"]; given {
		text, _ := emoji.(string)
		change.Emoji = &text
	}
	if sort := arg(call, "sort"); sort != "" {
		if !sectionSorts[sort] {
			return nil, slackapi.Refuse("invalid_sort")
		}
		change.Sort = &sort
	}
	if filter := arg(call, "filter"); filter != "" {
		if !sectionFilters[filter] {
			return nil, slackapi.Refuse("invalid_filter")
		}
		change.Filter = &filter
	}
	if folded := arg(call, "is_collapsed"); folded != "" {
		collapsed := folded == "true" || folded == "1"
		change.Collapsed = &collapsed
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		id, kind, err := w.sectionArg(writer, me, arg(call, "channel_section_id"))
		if err != nil {
			return err
		}
		if kind != "custom" && (change.Name != nil || change.Emoji != nil) {
			return slackapi.Refuse("cant_rename_section")
		}
		return writer.UpdateSection(me.user.PK, id, change)
	})
	if err != nil {
		return nil, err
	}
	w.sectionsChanged(me)
	return slackapi.Result{}, nil
}

// sectionsDelete deletes a section of the person's own, its conversations
// back in their built-in ones; or Starred, every conversation in it unstarred
// and the section gone until they star one again.
func (w *web) sectionsDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var unstarred []store.Starred
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		id, kind, err := w.sectionArg(writer, me, arg(call, "channel_section_id"))
		if err != nil {
			return err
		}
		switch kind {
		case "custom":
			return writer.DeleteSection(me.user.PK, id)
		case "stars":
			unstarred, err = writer.DeleteStarredSection(me.user.PK, id)
			return err
		}
		return slackapi.Refuse("cant_delete_section")
	})
	if err != nil {
		return nil, err
	}
	for _, one := range unstarred {
		w.live.Send([]string{me.account.UserID}, starEvent(false, me.user.ID, starEventItemWire{Type: channelType(one.Kind), Channel: one.ID}, w.now()))
	}
	w.sectionsChanged(me)
	return slackapi.Result{}, nil
}

// sectionsMove moves conversations into sections: insert, a list of
// {channel_section_id, channel_ids}; into a built-in section takes them out of
// the person's own. Each is one the person has in their sidebar.
func (w *web) sectionsMove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var moves []channelSectionMoveWire
	if json.Unmarshal([]byte(arg(call, "insert")), &moves) != nil || len(moves) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	type move struct {
		section  string
		channels []store.Channel
	}
	resolved := []move{}
	for _, one := range moves {
		channels := []store.Channel{}
		for _, id := range one.ChannelIDs {
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
			if errors.Is(err, store.ErrNotFound) || (err == nil && !channel.IsMember) {
				return nil, slackapi.Refuse("channel_not_found")
			} else if err != nil {
				return nil, err
			}
			channels = append(channels, channel)
		}
		resolved = append(resolved, move{one.ChannelSectionID, channels})
	}
	// A move into or out of Starred stars or unstars it, as stars.add and
	// stars.remove say.
	stars := []realtime.Event{}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		stars = stars[:0]
		for _, one := range resolved {
			id, kind, err := w.sectionArg(writer, me, one.section)
			if err != nil {
				return err
			}
			pks := []int64{}
			for _, channel := range one.channels {
				pks = append(pks, channel.PK)
				if channel.Starred != (kind == "stars") {
					stars = append(stars, starEvent(kind == "stars", me.user.ID, starEventItemWire{Type: channelType(channel.Kind), Channel: channel.ID}, w.now()))
				}
			}
			if err := writer.MoveToSection(me.user.PK, me.workspace.Org, id, pks); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, event := range stars {
		w.live.Send([]string{me.account.UserID}, event)
	}
	w.sectionsChanged(me)
	return slackapi.Result{}, nil
}

// sectionsChanged tells the person's windows their sections changed.
func (w *web) sectionsChanged(me caller) {
	w.live.Send([]string{me.account.UserID}, realtime.Event(slackapi.Fields(channelSectionsChangedEventWire{Type: channelSectionsChangedEvent})))
}
