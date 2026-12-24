package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A section others shared (sections_share.go), as whoever looks at it is told
// of it and adds it to their own.

// mostSharedAsked is how many shared sections one call asks about.
const mostSharedAsked = 50

// letsIn says whether the sharer of a section may add a person to a private
// channel now: what conversations.invite looks at before it does, asked as
// them.
func (w *web) letsIn(ctx context.Context, sharer caller, channel store.Channel, person string) (bool, error) {
	role, err := sharer.data.RoleIn(ctx, sharer.workspace.ID, sharer.user.PK)
	if err != nil || role == "" || isGuest(role) || channel.Kind != "private" || channel.Archived {
		return false, err
	}
	if frontline, err := w.isFrontline(ctx, sharer); err != nil || frontline {
		return false, err
	}
	_, _, _, _, err = w.invitees(ctx, &slackapi.Call{Args: map[string]any{"channel": channel.ID, "users": person}, Authed: true, As: sharer, Method: conversationsInviteMethod})
	if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
		return false, nil
	}
	return err == nil, err
}

// sharerOf is who shared a section, as someone who acts for themselves; false
// for one who left, or whose account is off.
func (w *web) sharerOf(ctx context.Context, data *store.Store, shared store.SharedSection) (caller, bool, error) {
	sharer, err := w.callerOf(ctx, data, shared.Workspace, shared.User)
	if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
		return sharer, false, nil
	}
	sharer.itself = false
	return sharer, err == nil, err
}

// sharedAs is a shared section to a reader: those of its channels they read,
// public ones first, the private ones it lets them into now, and how many
// others there are.
type sharedAs struct {
	with    store.SharedWith
	sharer  caller
	reads   []store.Channel
	invited []store.Channel
	closed  int
}

func (w *web) sharedTo(ctx context.Context, me caller, shared store.SharedSection) (sharedAs, error) {
	as := sharedAs{}
	with, err := me.data.SharedTo(ctx, shared.ID, me.user.PK, w.now())
	if err != nil {
		return as, err
	}
	as.with = with
	may := false
	if len(with.Invited) > 0 {
		if as.sharer, may, err = w.sharerOf(ctx, me.data, shared); err != nil {
			return as, err
		}
	}
	readable, err := me.data.ReadableIDs(ctx, me.user.PK, shared.Channels)
	if err != nil {
		return as, err
	}
	private := []store.Channel{}
	for _, pk := range shared.Channels {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
		if err != nil {
			return as, err
		}
		if readable[pk] != "" && channel.Kind == "public" {
			as.reads = append(as.reads, channel)
			continue
		} else if readable[pk] != "" {
			private = append(private, channel)
			continue
		}
		lets := false
		if may && slices.Contains(with.Invited, pk) {
			if lets, err = w.letsIn(ctx, as.sharer, channel, me.user.ID); err != nil {
				return as, err
			}
		}
		if lets {
			as.invited = append(as.invited, channel)
		} else {
			as.closed++
		}
	}
	as.reads = append(as.reads, private...)
	return as, nil
}

// sectionsShared is what the caller is told of some shared sections.
func (w *web) sectionsShared(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	asked := listed(call, "shared_section_ids")
	if len(asked) == 0 || len(asked) > mostSharedAsked {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	told := []sharedSectionWire{}
	for _, id := range asked {
		shared, err := w.sharedSection(ctx, me, id)
		if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
			continue
		} else if err != nil {
			return nil, err
		}
		as, err := w.sharedTo(ctx, me, shared)
		if err != nil {
			return nil, err
		}
		one := sharedSectionWire{SharedSectionID: id, Name: shared.Name, Emoji: shared.Emoji, Channels: []sharedSectionChannelWire{},
			InvitedCount: len(as.invited), ClosedCount: as.closed, IsAdded: as.with.Added}
		if len(as.invited) > 0 || shared.User == me.user.PK && shared.ExpiresAt > w.now().Unix() {
			one.ExpiresAt = shared.ExpiresAt
		}
		for _, channel := range as.reads {
			one.Channels = append(one.Channels, sharedSectionChannelWire{ID: channel.ID, Name: channel.Name, IsPrivate: channel.Kind == "private", IsMember: channel.IsMember, IsArchived: channel.Archived})
		}
		told = append(told, one)
	}
	return slackapi.Answer(sharedSectionsAnswer{SharedSections: told}), nil
}

// sectionsAddShared adds a shared section to the caller's own, under a name,
// an emoji and an order of theirs where they give them: they join its public
// channels — those asked for alone (channel_ids), where any are — as by
// conversations.join, come into the private ones it lets them into as invited
// by its sharer, and all they are in goes into the new section.
func (w *web) sectionsAddShared(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	shared, err := w.sharedSection(ctx, me, arg(call, "shared_section_id"))
	if err != nil {
		return nil, err
	}
	name, emoji, sort := shared.Name, shared.Emoji, arg(call, "sort")
	if _, given := call.Args["name"]; given {
		if name, err = sectionName(call); err != nil {
			return nil, err
		}
	}
	if given, ok := call.Args["emoji"].(string); ok {
		emoji = given
	}
	if sort == "" {
		sort = "alphabetical"
	} else if !sectionSorts[sort] {
		return nil, slackapi.Refuse("invalid_sort")
	}
	as, err := w.sharedTo(ctx, me, shared)
	if err != nil {
		return nil, err
	}
	asked := listed(call, "channel_ids")
	missed, into := as.closed, []store.Channel{}
	// taken does what brings the caller into a channel: refused, they miss it.
	taken := func(channel store.Channel, method string, by caller, args map[string]any) error {
		_, err := w.api.Do(ctx, method, by, w.origin(), args)
		if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
			missed++
			return nil
		} else if err == nil {
			into = append(into, channel)
		}
		return err
	}
	for _, channel := range as.reads {
		switch {
		case channel.Archived, len(asked) > 0 && !slices.Contains(asked, channel.ID):
		case channel.IsMember:
			into = append(into, channel)
		default:
			if err := taken(channel, conversationsJoinMethod, me, map[string]any{"channel": channel.ID}); err != nil {
				return nil, err
			}
		}
	}
	for _, channel := range as.invited {
		if err := taken(channel, conversationsInviteMethod, as.sharer, map[string]any{"channel": channel.ID, "users": me.user.ID}); err != nil {
			return nil, err
		}
	}
	if len(into) == 0 {
		return nil, slackapi.Refuse("no_channels")
	}
	made := sharedSectionAddedAnswer{ChannelIDs: idsOf(into), MissedCount: missed}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if made.ChannelSectionID, err = writer.CreateSection(me.user.PK, me.workspace.Org, name, emoji, sort, w.now()); err != nil {
			return err
		}
		pks := []int64{}
		for _, channel := range into {
			pks = append(pks, channel.PK)
			if err := writer.SharedUsed(channel.PK, me.user.PK); err != nil {
				return err
			}
		}
		return errors.Join(writer.MoveToSection(me.user.PK, me.workspace.Org, made.ChannelSectionID, pks), writer.SharedAdded(shared.ID, me.user.PK, w.now()))
	}); err != nil {
		return nil, err
	}
	w.sectionsChanged(me)
	return slackapi.Answer(made), nil
}
