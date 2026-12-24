package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// conversationsStartOver makes a new channel as people are added to a private
// channel, so they don't see what was said before them: the channel is renamed
// "…-archived" and archived, and a new private channel of its name, topic and
// description takes its people — apps too — with those added: those of the
// workspace (users), where there are any — another organization's are invited
// to the new channel after it. The messenger's own method, for its screens.
func (w *web) conversationsStartOver(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	switch {
	case channel.Kind != "private":
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	case channel.Archived:
		return nil, slackapi.Refuse("is_archived")
	case !channel.IsMember:
		return nil, slackapi.Refuse("not_in_channel")
	}
	if err := w.refuseAct(ctx, me, channel, "can_archive"); err != nil {
		return nil, err
	}
	// Started over for someone of another organization (outside, the
	// messenger's own argument), nothing is put away where they can't be
	// invited.
	if flag(call, "outside") {
		if err := w.mayInviteOutside(ctx, me); err != nil {
			return nil, err
		}
	}
	added := []store.Person{}
	for _, id := range listed(call, "users") {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil || !person.Here() {
			return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
		}
		added = append(added, person)
	}
	members, err := me.data.MemberIDs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	name := channel.Name
	archived := []rune(name + "-archived")
	if len(archived) > 80 {
		archived = append([]rune(name)[:80-len("-archived")], []rune("-archived")...)
	}
	if _, err := w.renameChannel(ctx, me, channel, string(archived)); err != nil {
		return nil, err
	}
	if channel, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID); err != nil {
		return nil, err
	}
	if err := w.archiveChannel(ctx, me, channel, true); err != nil {
		return nil, err
	}
	made, err := w.conversationsCreate(ctx, with(call, map[string]any{"name": name, "is_private": true}))
	if err != nil {
		return nil, err
	}
	id := made["channel"].(conversationWire).ID
	fresh, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetTopic(fresh.PK, channel.Topic, me.user.PK, w.now()); err != nil {
			return err
		}
		return writer.SetPurpose(fresh.PK, channel.Purpose, me.user.PK, w.now())
	}); err != nil {
		return nil, err
	}
	people := []store.Person{}
	for _, id := range members {
		if id == me.user.ID {
			continue
		}
		if person, err := me.data.PersonByID(ctx, me.workspace, id); err == nil && person.Here() {
			people = append(people, person)
		}
	}
	for _, person := range added {
		if !slices.ContainsFunc(people, func(one store.Person) bool { return one.PK == person.PK }) {
			people = append(people, person)
		}
	}
	if len(people) > 0 {
		if _, err := w.addPeople(ctx, me, fresh, people); err != nil {
			return nil, err
		}
	}
	return slackapi.Answer(conversationsStartOverAnswer{Channel: conversationNamedWire{ID: fresh.ID, Name: fresh.Name}, Archived: channel.ID}), nil
}
