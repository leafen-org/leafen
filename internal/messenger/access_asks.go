package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servicelinks"
)

// Requests for access to the server's other services' things — a page, a
// drive's file or folder —, told in the messenger, where people are: the
// service's own bot ("Pages", "Drive", one of each organization) writes to each
// person who may grant it, in its direct message with them: who asks for what,
// in their words, with buttons to grant it or decline it — decided by the
// holding service as its own screen decides it (servicelinks.Set.Decide), the
// grantor's rights and its sharing rules — and to open it there. Only a person
// signed in presses them: an agent's or an app's call is refused. Someone who
// never came into the messenger is told in the holding service alone.

// accessBotPrefix begins the bot ID of a service's messages here, which the
// screens draw with their buttons.
const accessBotPrefix = "BACC"

// accessValuePrefix begins the value of a request's buttons.
const accessValuePrefix = "access|"

// serviceBotNames are the bots' names, by the service they speak for.
var serviceBotNames = map[string]string{account.AppPages: "Pages", "drive": "Drive"}

func (w *web) registerAccessAsks(api *slackapi.API) {
	api.Handle(linksRequestsDecideMethod, changing(w.requestsDecide))
	api.Handle(filesAccessRequestMethod, changing(w.filesAccessRequest))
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
		w.sayOfService(ctx, data, request.Service, grantor, func(language string) (string, string, map[string]string) {
			text, blocks := requestLines(language, request, asker.ID, w.origin())
			return text, blocks, map[string]string{"access_request": request.Service + "|" + request.ID}
		})
	}
}

// sayOfService has a service's bot write to someone who is in the messenger,
// in their direct message in the first workspace they are a member of, what
// words gives in their language; it says whether it did.
func (w *web) sayOfService(ctx context.Context, data *store.Store, service, account string, words func(language string) (text, blocks string, about map[string]string)) bool {
	user, err := data.UserOfAccount(ctx, account)
	if err != nil {
		return false
	}
	workspaces, err := data.MemberOf(ctx, user.PK)
	if err != nil || len(workspaces) == 0 {
		return false
	}
	var bot store.User
	if err := data.Write(ctx, func(writer *store.Writer) (err error) {
		bot, err = writer.ServiceBot(workspaces[0].Org, service, serviceBotNames[service], w.now())
		return err
	}); err != nil {
		return false
	}
	me := caller{data: data, user: bot, workspace: workspaces[0], itself: true}
	channel, err := w.directBetween(ctx, me, user.PK)
	if err != nil {
		return false
	}
	text, blocks, about := words(w.callerLanguage(ctx, caller{account: identityOf(account)}))
	metadata, _ := json.Marshal(about)
	_, _, err = w.say(ctx, me, channel, saying{author: bot, bot: accessBotPrefix + strings.ToUpper(service), subtype: "bot_message",
		text: text, blocks: blocks, metadata: string(metadata)}, nil)
	return err == nil
}

// requestRoleLines are what a request asks for, as the share windows say it.
var requestRoleLines = map[servicelinks.Role]meant.Line{
	servicelinks.Reader:    meant.CardCanView,
	servicelinks.Commenter: meant.CardCanComment,
	servicelinks.Writer:    meant.CardCanEdit,
}

// requestLines are a request's message: its words, and its blocks — who
// asks for what (asker, "" for someone not in the messenger), what they
// asked for and said, and its buttons.
func requestLines(language string, request servicelinks.Request, asker, origin string) (string, string) {
	title, who := cardTitle(request.Title), meant.Said(meant.CardSomeone)
	if asker != "" {
		who = meant.User(asker)
	}
	elements := []any{askedSection(meant.CardAsksAccess(title, who), language, "title")}
	if message := strings.TrimSpace(request.Message); message != "" {
		elements = append(elements, map[string]any{"type": "rich_text_quote", "elements": []any{textElement(message)}})
	}
	value := accessValuePrefix + request.Service + "|" + request.ID + "|"
	blocks := []any{
		map[string]any{"type": "rich_text", "elements": elements},
		askedContext(meant.Field(meant.CardAskedFor, meant.Said(requestRoleLines[request.Role])), language),
		map[string]any{"type": "actions", "elements": []any{
			askedButton(meant.CardGrants, language, "primary", value+"yes", ""),
			askedButton(meant.CardDeclines, language, "", value+"no", ""),
			askedButton(meant.CardOpens, language, "", "", origin+request.Address),
		}},
	}
	raw, _ := json.Marshal(blocks)
	return accessRequested(language) + title.In(language), string(raw)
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
	// A canvas's or a list's of the messenger's own, told by the messenger's
	// bot.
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
	return slackapi.Answer(linksRequestsDecideAnswer{Channel: channel.ID}), w.pressed(ctx, me, channel, message, parts[2])
}
