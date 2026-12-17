package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/store"
)

// A member's request to invite someone, told as Slack tells it: Slackbot
// writes to each administrator of the workspace in their direct messages —
// who asks to invite whom, as what and to which channels, in their words —
// with buttons to approve or deny it (admin.inviteRequests.approve/deny);
// once one of them decides, every one of those lines gives its buttons way
// to who decided, and who asked hears what became of it.

// inviteRequestValue begins the value of a request's buttons.
const inviteRequestValue = "invite_request|"

// requestWords are what the lines say, in the two languages the server writes.
var requestWords = map[string]map[string]string{
	delivery.Korean: {
		"asked": " 님이 %s을(를) %s에 초대하도록 요청했습니다.", "approve": "승인", "deny": "거부", "member": "멤버", "multi_channel_guest": "게스트",
		"single_channel_guest": "단일 채널 게스트", "as": "초대할 역할: %s", "channels": "채널: %s", "approved": " 님이 %s 초대 요청을 승인했습니다.",
		"denied": " 님이 %s 초대 요청을 거부했습니다.",
	},
	delivery.English: {
		"asked": " asked to invite %s to %s.", "approve": "Approve", "deny": "Deny", "member": "Member", "multi_channel_guest": "Guest",
		"single_channel_guest": "Single-channel guest", "as": "Invite as: %s", "channels": "Channels: %s", "approved": " approved the request to invite %s.",
		"denied": " denied the request to invite %s.",
	},
}

// tellInviteRequest writes a request to each of the workspace's administrators.
func (w *web) tellInviteRequest(ctx context.Context, me caller, request store.InviteRequest) {
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return
	}
	channels := []string{}
	for _, pk := range request.Channels {
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk); err == nil {
			channels = append(channels, "#"+channel.Name)
		}
	}
	cards := []store.RequestCard{}
	for _, one := range members {
		if !isAdmin(one.Role) || one.Deactivated || one.AccountID == "" {
			continue
		}
		admin := caller{data: me.data, user: store.User{PK: one.PK, ID: one.ID}, workspace: me.workspace}
		said := requestWords[w.writtenFor(ctx, one.AccountID)]
		line := []any{userElement(me.user.ID), textElement(fmt.Sprintf(said["asked"], request.Email, me.workspace.Name))}
		elements := []any{map[string]any{"type": "rich_text_section", "elements": line}}
		if reason := strings.TrimSpace(request.Reason); reason != "" {
			elements = append(elements, map[string]any{"type": "rich_text_quote", "elements": []any{textElement(reason)}})
		}
		about := fmt.Sprintf(said["as"], said[request.Role])
		if len(channels) > 0 {
			about += " · " + fmt.Sprintf(said["channels"], strings.Join(channels, ", "))
		}
		value := inviteRequestValue + request.ID + "|"
		blocks := []any{
			map[string]any{"type": "rich_text", "elements": elements},
			map[string]any{"type": "context", "elements": []any{map[string]any{"type": "mrkdwn", "text": about}}},
			map[string]any{"type": "actions", "elements": []any{
				map[string]any{"type": "button", "text": map[string]any{"type": "plain_text", "text": said["approve"]}, "style": "primary", "value": value + "approve"},
				map[string]any{"type": "button", "text": map[string]any{"type": "plain_text", "text": said["deny"]}, "value": value + "deny"},
			}},
		}
		if card, ok := w.tellSlackbot(ctx, admin, "<@"+me.user.ID+">"+fmt.Sprintf(said["asked"], request.Email, me.workspace.Name), blocks); ok {
			cards = append(cards, card)
		}
	}
	_ = me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepRequestCards(me.workspace.ID, request.ID, cards) })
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
	said := requestWords[w.writtenFor(ctx, asker.AccountID)]
	line := fmt.Sprintf(said[decision], request.Email)
	blocks := []any{map[string]any{"type": "rich_text", "elements": []any{
		map[string]any{"type": "rich_text_section", "elements": []any{userElement(me.user.ID), textElement(line)}}}}}
	w.tellSlackbot(ctx, caller{data: me.data, user: store.User{PK: asker.PK, ID: asker.ID}, workspace: me.workspace}, "<@"+me.user.ID+">"+line, blocks)
}

// tellSlackbot writes a line of Slackbot's in someone's own direct
// messages, as the messenger's other lines from it (tellOwn).
func (w *web) tellSlackbot(ctx context.Context, me caller, text string, blocks []any) (store.RequestCard, bool) {
	channel, err := w.directBetween(ctx, me, me.user.PK)
	if err != nil {
		return store.RequestCard{}, false
	}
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
