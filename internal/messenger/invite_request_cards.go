package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/messenger/store"
)

// A member's request to invite someone, told where the administrators are: the
// messenger's bot writes to each administrator of the workspace in their direct
// messages, or in the one channel they chose for it (settings.InviteChannel) —
// who asks to invite whom, as what and to which channels, in their words — with
// buttons to approve or deny it (admin.inviteRequests.approve/deny); once one
// of them decides, every one of those lines gives its buttons way to who
// decided, and who asked hears what became of it.

// inviteRequestValue begins the value of a request's buttons.
const inviteRequestValue = "invite_request|"

// requestDecided are what whoever asked hears of it, by what was decided.
var requestDecided = map[string]func(email, who meant.Value) meant.Line{"approved": meant.CardInviteApproved, "denied": meant.CardInviteDenied}

// requestRoles are the roles a request may ask for, as its card says them.
var requestRoles = map[string]meant.Line{
	"member": meant.CardMember, "multi_channel_guest": meant.CardGuest, "single_channel_guest": meant.CardSingleChannelGuest,
}

// tellInviteRequest writes a request where the workspace has them told: in
// the channel its administrators chose, or to each of them.
func (w *web) tellInviteRequest(ctx context.Context, me caller, request store.InviteRequest) {
	cards := []store.RequestCard{}
	if channel, chosen := w.requestsChannel(ctx, me); chosen {
		text, blocks := w.requestCard(ctx, me, request, delivery.WrittenLanguage(w.service.workspaceLocale(ctx, me.data, me.workspace)), false)
		if card, ok := w.postSlackbot(ctx, me, channel, text, blocks); ok {
			cards = append(cards, card)
		}
	}
	if len(cards) == 0 {
		members, err := me.data.Members(ctx, me.workspace)
		if err != nil {
			return
		}
		for _, one := range members {
			if !isAdmin(one.Role) || one.Deactivated || one.AccountID == "" {
				continue
			}
			text, blocks := w.requestCard(ctx, me, request, w.writtenFor(ctx, one.AccountID), true)
			admin := caller{data: me.data, user: store.User{PK: one.PK, ID: one.ID}, workspace: me.workspace}
			if card, ok := w.tellSlackbot(ctx, admin, text, blocks); ok {
				cards = append(cards, card)
			}
		}
	}
	_ = me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepRequestCards(me.workspace.ID, request.ID, cards) })
}

// requestCard is the line that tells of a request, with its buttons. Where
// others than administrators read it, the private channels it asks for are
// not named.
func (w *web) requestCard(ctx context.Context, me caller, request store.InviteRequest, language string, admins bool) (string, []any) {
	channels, private := []meant.Value{}, false
	for _, pk := range request.Channels {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
		if err != nil {
			continue
		}
		if channel.Kind != "private" || admins {
			channels = append(channels, meant.Name("#"+channel.Name))
		} else if !private {
			private = true
			channels = append(channels, meant.Said(meant.CardPrivateChannel))
		}
	}
	asked := meant.CardInvites(meant.Name(request.Email), meant.User(me.user.ID), meant.Name(me.workspace.Name))
	elements := []any{askedSection(asked, language)}
	if reason := strings.TrimSpace(request.Reason); reason != "" {
		elements = append(elements, map[string]any{"type": "rich_text_quote", "elements": []any{textElement(reason)}})
	}
	about := meant.Field(meant.CardInviteAs, meant.Said(requestRoles[request.Role]))
	if len(channels) > 0 {
		about = meant.On(about, meant.Said(meant.Field(meant.CardChannels, meant.List(channels))))
	}
	value := inviteRequestValue + request.ID + "|"
	return asked.In(language), []any{
		map[string]any{"type": "rich_text", "elements": elements},
		askedContext(about, language),
		map[string]any{"type": "actions", "elements": []any{
			askedButton(meant.CardApprove, language, "primary", value+"approve", ""),
			askedButton(meant.CardDeny, language, "", value+"deny", ""),
		}},
	}
}

// requestsChannel is the channel a workspace has its requests told in, false
// for none — or one that is no more, or no longer for this.
func (w *web) requestsChannel(ctx context.Context, me caller) (store.Channel, bool) {
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil || set.InviteChannel == "" {
		return store.Channel{}, false
	}
	pk, err := me.data.ConversationPK(ctx, set.InviteChannel)
	if err != nil {
		return store.Channel{}, false
	}
	channel, err := me.data.ChannelByPK(ctx, 0, pk)
	if err != nil {
		return store.Channel{}, false
	}
	told, err := w.tellsRequests(ctx, me, channel)
	return channel, err == nil && told
}

// tellsRequests says whether requests to invite someone may be told in a
// channel: one of the workspace's, in use, with no other organization in it,
// as they name whom one means to invite.
func (w *web) tellsRequests(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	if channel.Kind != "public" && channel.Kind != "private" || channel.Archived || !slices.Contains(w.channelPlaces(ctx, me, channel), me.workspace.ID) {
		return false, nil
	}
	if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		return false, nil
	}
	shared, err := me.data.SharedServers(ctx, channel.PK)
	return err == nil && len(shared) == 0, err
}

// settleRequest turns the lines that told of a request into what became of
// it, and tells who asked.
func (w *web) settleRequest(ctx context.Context, me caller, request store.InviteRequest, decision string) {
	cards, err := me.data.RequestCards(ctx, me.workspace.ID, request.ID)
	if err != nil {
		return
	}
	button := map[string]string{"approved": "approve", "denied": "deny"}[decision]
	for _, card := range cards {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, card.Conversation)
		if err != nil {
			continue
		}
		if message, err := me.data.Message(ctx, card.Conversation, card.TS); err == nil {
			_ = w.pressed(ctx, me, channel, message, button)
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{request.RequestedBy})
	asker, known := people[request.RequestedBy]
	if err != nil || !known || asker.Deactivated || asker.AccountID == "" {
		return
	}
	line, language := requestDecided[decision](meant.Name(request.Email), meant.User(me.user.ID)), w.writtenFor(ctx, asker.AccountID)
	blocks := []any{map[string]any{"type": "rich_text", "elements": []any{askedSection(line, language)}}}
	w.tellSlackbot(ctx, caller{data: me.data, user: store.User{PK: asker.PK, ID: asker.ID}, workspace: me.workspace}, line.In(language), blocks)
}

// tellSlackbot writes a line of the messenger's bot in someone's own direct
// messages, as the messenger's other lines from it (tellOwn).
func (w *web) tellSlackbot(ctx context.Context, me caller, text string, blocks []any) (store.RequestCard, bool) {
	channel, err := w.directBetween(ctx, me, me.user.PK)
	if err != nil {
		return store.RequestCard{}, false
	}
	return w.postSlackbot(ctx, me, channel, text, blocks)
}

// postSlackbot writes a line of the messenger's bot in a conversation.
func (w *web) postSlackbot(ctx context.Context, me caller, channel store.Channel, text string, blocks []any) (store.RequestCard, bool) {
	raw, err := json.Marshal(blocks)
	if err != nil {
		return store.RequestCard{}, false
	}
	var ts int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		ts, err = writer.Post(store.Message{Conversation: channel.PK, Text: text, Blocks: string(raw), Metadata: `{"slackbot":"1"}`, At: w.now()})
		return err
	}); err != nil {
		return store.RequestCard{}, false
	}
	if posted, err := me.data.Message(ctx, channel.PK, ts); err == nil {
		w.sendMessage(ctx, me, channel, messageObject(posted, nil, me.workspace.ID))
	}
	return store.RequestCard{Conversation: channel.PK, TS: ts}, true
}

func userElement(id string) map[string]any { return map[string]any{"type": "user", "user_id": id} }

func textElement(words string) map[string]any { return map[string]any{"type": "text", "text": words} }
