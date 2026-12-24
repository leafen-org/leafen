package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Sharing a section of one's sidebar: what it is called and the channels in it,
// as it is then (store/shared_sections.go), for others to add to their own —
// written to people in direct messages (users.channelSections.share), or by a
// link anyone of the organization may open (users.channelSections.shareLink).
// Each reader is told of it what they may know (users.channelSections.shared):
// the channels they read, and of the others how many they are — never what
// they are called, or their IDs. Adding it (users.channelSections.addShared)
// makes a section of their own, which they join its public channels for.
//
// One written to people invites them into its private channels for a while.
// That is an invitation of its sharer's like any other, made as it is taken:
// they add whoever takes it as they would by conversations.invite, by every
// rule of it as the rules are then — still in the channel, still someone who
// may add that person to it. It is asked before that too, as the section is
// shared and as its card is read, so a card offers only what holds. A link
// invites nobody. Guests share none, nor frontline members.

const (
	// sharedSectionLife is how long a section shared with people lets them
	// into its private channels.
	sharedSectionLife = 14 * 24 * time.Hour
	// mostSharedWith is how many people a section is shared with at once.
	mostSharedWith = 100
	// sharedSectionKey is the field of a message's card that holds the shared
	// section it is of.
	sharedSectionKey = "shared_section"
)

func (w *web) registerSharedSections(api *slackapi.API) {
	api.Handle(usersChannelSectionsShareMethod, changing(w.sectionsShare))
	api.Handle(usersChannelSectionsShareLinkMethod, changing(w.sectionsShareLink))
	api.Handle(usersChannelSectionsSharedMethod, reading(w.sectionsShared))
	api.Handle(usersChannelSectionsAddSharedMethod, changing(w.sectionsAddShared))
}

// toShare is what a call shares: a section of the caller's own, or one
// shared before (shared_section_id), with those of its channels the caller may
// share — of their organization, not put away, a private one they are in — and
// asks to (channel_ids; every one where it names none).
func (w *web) toShare(ctx context.Context, call *slackapi.Call) (caller, store.SharedSection, []store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.SharedSection{}, nil, err
	}
	shared := store.SharedSection{}
	held := []store.Channel{}
	if id := arg(call, "shared_section_id"); id != "" {
		if shared, err = w.sharedSection(ctx, me, id); err != nil {
			return me, shared, nil, err
		}
		for _, pk := range shared.Channels {
			channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
			if err != nil {
				return me, shared, nil, err
			}
			held = append(held, channel)
		}
	} else {
		sections, err := me.data.Sections(ctx, me.user.PK, me.workspace.Org)
		if err != nil {
			return me, shared, nil, err
		}
		at := slices.IndexFunc(sections, func(one store.Section) bool {
			return one.ID == arg(call, "channel_section_id") && one.Kind == "custom"
		})
		if at < 0 {
			return me, shared, nil, slackapi.Refuse("channel_section_not_found")
		}
		shared.Name, shared.Emoji = sections[at].Name, sections[at].Emoji
		for _, id := range sections[at].Conversations {
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
			if errors.Is(err, store.ErrNotFound) {
				continue
			} else if err != nil {
				return me, shared, nil, err
			}
			held = append(held, channel)
		}
	}
	asked := listed(call, "channel_ids")
	reads, err := me.data.Reads(ctx, me.user.PK, idsOf(held))
	if err != nil {
		return me, shared, nil, err
	}
	channels := []store.Channel{}
	for _, channel := range held {
		may := reads[channel.ID] && (channel.Kind == "public" || channel.Kind == "private" && channel.IsMember) && !channel.Archived && !channel.Copy
		if may && (len(asked) == 0 || slices.Contains(asked, channel.ID)) {
			channels = append(channels, channel)
		}
	}
	if len(channels) == 0 {
		return me, shared, nil, slackapi.Refuse("no_channels")
	}
	shared.Org, shared.Workspace, shared.User = me.workspace.Org, me.workspace.ID, me.user.PK
	shared.CreatedAt, shared.ExpiresAt, shared.Channels = w.now().Unix(), 0, nil
	for _, channel := range channels {
		shared.Channels = append(shared.Channels, channel.PK)
	}
	return me, shared, channels, nil
}

func idsOf(channels []store.Channel) []string {
	ids := make([]string, 0, len(channels))
	for _, channel := range channels {
		ids = append(ids, channel.ID)
	}
	return ids
}

// sharedSection is a shared section of the caller's organization.
func (w *web) sharedSection(ctx context.Context, me caller, id string) (store.SharedSection, error) {
	shared, err := me.data.SharedSectionByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) || err == nil && shared.Org != me.workspace.Org {
		return shared, slackapi.Refuse("shared_section_not_found")
	}
	return shared, err
}

// sharedPlace is a direct message a section is shared in, and whom it is
// written to there.
type sharedPlace struct {
	channel store.Channel
	people  []store.Person
}

// sectionsShare shares a section with people, each in a direct message
// (users), or with those of a group they have one with (channel), with a note
// of the sharer's.
func (w *web) sectionsShare(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, shared, channels, err := w.toShare(ctx, call)
	if err != nil {
		return nil, err
	}
	places, err := w.sharedPlaces(ctx, me, call)
	if err != nil {
		return nil, err
	}
	blocks, _, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	text := textArg(call)
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = richtext.Words(blocks)
	}
	// Whom it may let into which of its private channels, now.
	lets := map[int64][]int64{}
	for _, channel := range channels {
		if channel.Kind != "private" {
			continue
		}
		shared.ExpiresAt = w.now().Add(sharedSectionLife).Unix()
		for _, place := range places {
			for _, person := range place.people {
				if may, err := w.letsIn(ctx, me, channel, person.ID); err != nil {
					return nil, err
				} else if may {
					lets[person.PK] = append(lets[person.PK], channel.PK)
				}
			}
		}
	}
	id := ""
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if id, err = writer.ShareSection(shared); err != nil {
			return err
		}
		for _, place := range places {
			for _, person := range place.people {
				if err := writer.InviteToShared(id, person.PK, lets[person.PK]); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	card, err := json.Marshal([]map[string]any{{sharedSectionKey: id, "fallback": shared.Name}})
	if err != nil {
		return nil, err
	}
	sent := sectionSharedAnswer{SharedSectionID: id, Messages: []sharedSectionMessageWire{}}
	for _, place := range places {
		people := []int64{}
		for _, person := range place.people {
			people = append(people, person.PK)
		}
		posted, _, err := w.say(ctx, me, place.channel, saying{text: text, blocks: blocks, attachments: string(card)}, func(writer *store.Writer, ts int64) error {
			return errors.Join(writer.SharedIn(id, people, place.channel.PK, ts), writer.ReadOwn(place.channel.PK, me.user.PK, 0, ts))
		})
		if err != nil {
			return nil, err
		}
		sent.Messages = append(sent.Messages, sharedSectionMessageWire{Channel: place.channel.ID, TS: store.TS(posted.TS)})
	}
	return slackapi.Answer(sent), nil
}

// sharedPlaces are the direct messages a call shares a section in, opened as
// conversations.open does for the caller: one with each person it names, or a
// group's they are in, of their organization's people alone.
func (w *web) sharedPlaces(ctx context.Context, me caller, call *slackapi.Call) ([]sharedPlace, error) {
	users, groups := listed(call, "users"), listed(call, "channel")
	switch {
	case len(users)+len(groups) == 0:
		return nil, slackapi.Refuse("no_user")
	case len(users) > mostSharedWith || len(groups) > mostSharedWith:
		return nil, slackapi.Refuse("too_many_users")
	}
	people := []store.Person{}
	for _, id := range users {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) || err == nil && (!person.Here() || person.Kind != "person") {
			return nil, slackapi.Refuse("user_not_found")
		} else if err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	places := []sharedPlace{}
	for _, id := range groups {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) || err == nil && (channel.Kind != "mpim" || !channel.IsMember) {
			return nil, slackapi.Refuse("channel_not_found")
		} else if err != nil {
			return nil, err
		} else if channel.ExtShared {
			return nil, slackapi.Refuse("cannot_share_outside")
		}
		members, err := me.data.ConversationMemberPKs(ctx, channel.PK)
		if err != nil {
			return nil, err
		}
		found, err := me.data.PeopleByPK(ctx, me.workspace, members)
		if err != nil {
			return nil, err
		}
		place := sharedPlace{channel: channel}
		for _, member := range members {
			if person := found[member]; person.PK != me.user.PK && person.Kind == "person" {
				place.people = append(place.people, person)
			}
		}
		places = append(places, place)
	}
	for _, person := range people {
		if _, err := w.api.Do(ctx, conversationsOpenMethod, me, w.origin(), map[string]any{"users": person.ID}); err != nil {
			return nil, err
		}
		id, err := me.data.DirectMessage(ctx, me.workspace.Org, me.user.PK, person.PK)
		if err != nil {
			return nil, err
		}
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if err != nil {
			return nil, err
		}
		places = append(places, sharedPlace{channel: channel, people: []store.Person{person}})
	}
	return places, nil
}

// sectionsShareLink shares a section by a link.
func (w *web) sectionsShareLink(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, shared, _, err := w.toShare(ctx, call)
	if err != nil {
		return nil, err
	}
	id := ""
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		id, err = writer.ShareSection(shared)
		return err
	}); err != nil {
		return nil, err
	}
	return slackapi.Answer(sectionLinkAnswer{SharedSectionID: id, URL: Prefix + "channel-section/" + id}), nil
}
