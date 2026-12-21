package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servicelinks"
)

// Requests for access to the server's other services' things — a page, a
// drive's file or folder —, told in the messenger as Google Drive for Slack
// tells a file's owner in Slack: the service's own bot ("Pages", "Drive", one
// of each organization) writes to each person who may grant it, in its
// direct message with them: who asks for what, in their words, with buttons
// to grant it or decline it — decided by the holding service as its own
// screen decides it (servicelinks.Set.Decide), the grantor's rights and its
// sharing rules — and to open it there. Only a person signed in presses
// them: an agent's or an app's call is refused. Someone who never came
// into the messenger is told in the holding service alone.

// accessBotPrefix begins the bot ID of a service's messages here, which the
// screens draw with their buttons.
const accessBotPrefix = "BACC"

// accessValuePrefix begins the value of a request's buttons.
const accessValuePrefix = "access|"

// serviceBotNames are the bots' names, by the service they speak for.
var serviceBotNames = map[string]string{account.AppPages: "Pages", "drive": "Drive"}

func (w *web) registerAccessAsks(api *slackapi.API) {
	api.Handle("links.requests.decide", changing(w.requestsDecide))
	api.Handle("files.access.request", changing(w.filesAccessRequest))
}

// HearRequest tells a request for access in the messenger, as the server's
// set of links tells it (servicelinks.Set.HearRequests): written apart from
// the request that made it, which goes on.
func (service *Service) HearRequest(ctx context.Context, request servicelinks.Request) {
	service.mu.RLock()
	w := service.web
	service.mu.RUnlock()
	if w == nil || serviceBotNames[request.Service] == "" {
		return
	}
	guard.Go("access request told", func() { w.tellRequest(context.WithoutCancel(ctx), request) })
}

// tellRequest writes to each grantor who is in the messenger, in the first
// workspace they are a member of.
func (w *web) tellRequest(ctx context.Context, request servicelinks.Request) {
	data := w.service.Data()
	if data == nil {
		return
	}
	asker, err := data.UserOfAccount(ctx, request.Requester)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return
	}
	for _, grantor := range request.Grantors {
		if grantor == request.Requester {
			continue
		}
		user, err := data.UserOfAccount(ctx, grantor)
		if err != nil {
			continue
		}
		workspaces, err := data.MemberOf(ctx, user.PK)
		if err != nil || len(workspaces) == 0 {
			continue
		}
		var bot store.User
		if err := data.Write(ctx, func(writer *store.Writer) (err error) {
			bot, err = writer.ServiceBot(workspaces[0].Org, request.Service, serviceBotNames[request.Service], w.now())
			return err
		}); err != nil {
			continue
		}
		me := caller{data: data, user: bot, workspace: workspaces[0], itself: true}
		channel, err := w.directBetween(ctx, me, user.PK)
		if err != nil {
			continue
		}
		language := w.callerLanguage(ctx, caller{account: account.Identity{UserID: grantor}})
		text, blocks := requestLines(language, request, asker.ID, w.origin())
		metadata, _ := json.Marshal(map[string]string{"access_request": request.Service + "|" + request.ID})
		_, _, _ = w.say(ctx, me, channel, saying{author: bot, bot: accessBotPrefix + strings.ToUpper(request.Service), subtype: "bot_message",
			text: text, blocks: blocks, metadata: string(metadata)}, nil)
	}
}

// requestRoleWords are what a request asks for, as the share windows say it.
var requestRoleWords = map[servicelinks.Role][2]string{
	servicelinks.Reader:    {"볼 수 있음", "Can view"},
	servicelinks.Commenter: {"댓글 가능", "Can comment"},
	servicelinks.Writer:    {"편집 가능", "Can edit"},
}

// requestLines are a request's message: its words, and its blocks — who
// asks for what (asker, "" for someone not in the messenger), what they
// asked for and said, and its buttons.
func requestLines(language string, request servicelinks.Request, asker, origin string) (string, string) {
	ko := language == "ko"
	say := func(korean, english string) string {
		if ko {
			return korean
		}
		return english
	}
	title := request.Title
	if title == "" {
		title = say("제목 없음", "Untitled")
	}
	who := map[string]any{"type": "text", "text": say("누군가", "Someone")}
	if asker != "" {
		who = map[string]any{"type": "user", "user_id": asker}
	}
	line := []any{who, map[string]any{"type": "text", "text": say("님이 ", " requested access to ")},
		map[string]any{"type": "text", "text": title, "style": map[string]any{"bold": true}}}
	if ko {
		line = append(line, map[string]any{"type": "text", "text": "에 대한 액세스를 요청했습니다."})
	} else {
		line = append(line, map[string]any{"type": "text", "text": "."})
	}
	elements := []any{map[string]any{"type": "rich_text_section", "elements": line}}
	if message := strings.TrimSpace(request.Message); message != "" {
		elements = append(elements, map[string]any{"type": "rich_text_quote", "elements": []any{map[string]any{"type": "text", "text": message}}})
	}
	role := requestRoleWords[request.Role]
	value := accessValuePrefix + request.Service + "|" + request.ID + "|"
	button := func(words, style, value string) map[string]any {
		one := map[string]any{"type": "button", "text": map[string]any{"type": "plain_text", "text": words}, "value": value}
		if style != "" {
			one["style"] = style
		}
		return one
	}
	open := button(say("열기", "Open"), "", "")
	delete(open, "value")
	open["url"] = origin + request.Address
	blocks := []any{
		map[string]any{"type": "rich_text", "elements": elements},
		map[string]any{"type": "context", "elements": []any{map[string]any{"type": "mrkdwn", "text": say("요청한 권한: ", "Asked for: ") + say(role[0], role[1])}}},
		map[string]any{"type": "actions", "elements": []any{
			button(say("액세스 권한 부여", "Grant access"), "primary", value+"yes"),
			button(say("거부", "Decline"), "", value+"no"),
			open,
		}},
	}
	raw, _ := json.Marshal(blocks)
	text := say("액세스 요청: ", "Access request: ") + title
	return text, string(raw)
}

// requestsDecide answers a request told here as the person pressed its
// button: by the holding service, then the buttons give way to who pressed
// which.
func (w *web) requestsDecide(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if servicelinks.SaidOf(me.account) != servicelinks.SaidByPerson {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	value := arg(call, "value")
	parts := strings.Split(strings.TrimPrefix(value, accessValuePrefix), "|")
	if !strings.HasPrefix(value, accessValuePrefix) || len(parts) != 3 || parts[2] != "yes" && parts[2] != "no" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if !strings.Contains(message.Blocks, value) {
		return nil, slackapi.Refuse("message_not_found")
	}
	// A canvas's or a list's of the messenger's own, told by Slackbot.
	if parts[0] == givenService {
		return w.givenDecide(ctx, me, call, channel, message, parts[1], parts[2])
	}
	if !strings.HasPrefix(message.Bot, accessBotPrefix) {
		return nil, slackapi.Refuse("message_not_found")
	}
	err = w.service.serviceLinks().Decide(ctx, me.account, parts[0], parts[1], parts[2] == "yes")
	if refusal := (servicelinks.Refusal{}); errors.As(err, &refusal) {
		return nil, slackapi.Refuse(string(refusal.Reason))
	}
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"channel": channel.ID}, w.pressed(ctx, me, channel, message, parts[2])
}
