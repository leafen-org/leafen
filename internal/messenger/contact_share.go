package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Sharing someone's contact (a profile's ⋮ › "연락처 공유"): a card of them —
// name, photo, organization — posted where the sharer chooses, with a note of
// theirs, so whoever reads it there may write to them, of another organization
// too. A member shares a coworker, or someone they work with in a conversation
// shared with another organization; guests (no guest rule lets them) and
// frontline members share no one. Each person says who may share theirs
// (환경설정 › 비공개 및 가시성 › 연락처 공유): anyone (""), the people of their
// own organization ("org"), or no one; someone of another server as their own
// server says when they are shared (people.profile). The method's name is ours.

// contactPref is the preference of who may share one's contact.
const contactPref = "contact_sharing"

func (w *web) registerContacts(api *slackapi.API) {
	api.Handle(usersShareContactMethod, changing(w.shareContact))
}

func (w *web) shareContact(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	pk, kind, err := me.data.UserPK(ctx, arg(call, "user"))
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("user_not_found")
	} else if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{pk})
	if err != nil {
		return nil, err
	}
	person := people[pk]
	if person.PK == 0 || person.Deactivated || person.Kind == "bot" || pk == me.user.PK {
		return nil, slackapi.Refuse("user_not_found")
	}
	// Frontline members share no one, as guests don't.
	if frontline, err := me.data.IsFrontline(ctx, me.workspace.Org, me.user.PK); err != nil {
		return nil, err
	} else if frontline {
		return nil, slackapi.Refuse("restricted_action")
	}
	team, err := w.contactShared(ctx, me, person, kind == "remote")
	if err != nil {
		return nil, err
	}
	target, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel"))
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, slackapi.Refuse("channel_not_found")
	case err != nil:
		return nil, err
	case target.Archived:
		return nil, slackapi.Refuse("is_archived")
	case !target.IsMember:
		return nil, slackapi.Refuse("not_in_channel")
	}
	blocks, _, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	text := textArg(call)
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = richtext.Words(blocks)
	}
	card, err := json.Marshal([]map[string]any{{"is_contact": true, "author_id": person.ID, "author_name": person.Name(), "author_subname": team,
		"fallback": person.Name()}})
	if err != nil {
		return nil, err
	}
	posted, object, err := w.say(ctx, me, target, saying{text: text, blocks: blocks, attachments: string(card)}, func(writer *store.Writer, ts int64) error {
		return writer.ReadOwn(target.PK, me.user.PK, 0, ts)
	})
	if err != nil {
		return nil, err
	}
	w.followSaid(ctx, me, target, posted, keepsLinks(call))
	return slackapi.Answer(chatPostMessageAnswer{Channel: target.ID, TS: store.TS(posted.TS), Message: object}), nil
}

// contactShared refuses sharing someone the caller may not share, else
// answers the organization they are of: a coworker one's own, someone of
// another server's met in a conversation with the caller, as each lets.
func (w *web) contactShared(ctx context.Context, me caller, person store.Person, remote bool) (string, error) {
	if !remote {
		if found, err := me.data.PersonByID(ctx, me.workspace, person.ID); err != nil || !found.Here() {
			return "", slackapi.Refuse("user_not_found")
		}
		prefs, err := me.data.Prefs(ctx, person.PK)
		if err != nil {
			return "", err
		}
		// The caller is of their organization.
		if prefs[contactPref] == "nobody" {
			return "", slackapi.Refuse("cannot_share_contact")
		}
		return me.workspace.Name, nil
	}
	if met, err := me.data.Together(ctx, me.user.PK, person.PK); err != nil || !met {
		return "", errors.Join(err, slackapi.Refuse("user_not_found"))
	}
	// Their own server says who may share them, now.
	if sharing, err := w.contactSharingNow(ctx, me, person); err != nil {
		return "", err
	} else if sharing != "" {
		return "", slackapi.Refuse("cannot_share_contact")
	}
	// Their organization as their profile names it: their own server's,
	// one met through a third too.
	of, err := outsideTeams(ctx, me.data)
	if err != nil {
		return "", err
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return "", err
	}
	for _, team := range teams {
		if team.ID == of[person.ID] {
			return team.Name, nil
		}
	}
	return "", nil
}

// externalTeamInfo is another organization connected here, as Slack's
// team.info names one by its team argument: its name and icon, for whoever
// meets its people.
func (w *web) externalTeamInfo(ctx context.Context, me caller, id string) (slackapi.Result, error) {
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return nil, err
	}
	for _, team := range teams {
		if team.ID == id && team.Ended == 0 && !team.Waits {
			return slackapi.Result{"team": map[string]any{"id": team.ID, "name": team.Name, "domain": "", "icon": map[string]any{"image_default": true}, "is_external": true}}, nil
		}
	}
	return nil, slackapi.Refuse("team_not_found")
}
