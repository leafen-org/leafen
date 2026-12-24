package messenger

import (
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servicelinks"
)

// What came of a request for access to a page or a drive's file, told whoever
// asked in the messenger, wherever it was answered: the service's own bot
// writes to them who granted it, or declined it, with the thing to open. Its
// title goes with a grant alone: one declined may not open it. The cards of
// links they couldn't open are read again on their screens then and there.

// identityOf is an account as itself, by its ID.
func identityOf(id string) account.Identity { return account.Identity{UserID: id} }

// HearAnswer tells an answer in the messenger, as the server's set of links
// tells it (servicelinks.Set.HearAnswers): written apart from what answered.
func (service *Service) HearAnswer(ctx context.Context, answer servicelinks.Answer) {
	service.mu.RLock()
	w := service.web
	service.mu.RUnlock()
	if w == nil || serviceBotNames[answer.Service] == "" {
		return
	}
	guard.Go("access answer told", func() { w.tellAnswer(context.WithoutCancel(ctx), answer) })
}

func (w *web) tellAnswer(ctx context.Context, answer servicelinks.Answer) {
	data := w.service.Data()
	if data == nil {
		return
	}
	decider, err := data.UserOfAccount(ctx, answer.Decider)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return
	}
	if answer.Approved {
		w.live.Send([]string{answer.Requester}, realtime.Event(slackapi.Fields(linkAccessGivenEventWire{Type: linkAccessGivenEvent, Link: w.origin() + answer.Address})))
	}
	w.sayOfService(ctx, data, answer.Service, answer.Requester, func(language string) (string, string, map[string]string) {
		text, blocks := answerLines(language, answer, decider.ID, w.origin())
		return text, blocks, map[string]string{}
	})
}

// answerLines are an answer's message: its words, and its blocks — who
// answered (decider, "" for someone not in the messenger) and how, what they
// said with it, and the thing to open.
func answerLines(language string, answer servicelinks.Answer, decider, origin string) (string, string) {
	who := meant.Said(meant.CardSomeone)
	if decider != "" {
		who = meant.User(decider)
	}
	line, text := meant.CardDeniedAccess(who), "Access request declined"
	if language == delivery.Korean {
		text = "액세스 요청 거부됨"
	}
	if answer.Approved {
		title := cardTitle(answer.Title)
		line, text = meant.CardGivenAccess(title, who), requestApproved(language)+title.In(language)
	}
	elements := []any{askedSection(line, language, "title")}
	if answer.Message != "" {
		elements = append(elements, map[string]any{"type": "rich_text_quote", "elements": []any{textElement(answer.Message)}})
	}
	raw, _ := json.Marshal([]any{
		map[string]any{"type": "rich_text", "elements": elements},
		map[string]any{"type": "actions", "elements": []any{askedButton(meant.CardOpens, language, "", "", origin+answer.Address)}},
	})
	return text, string(raw)
}

// requestApproved begins an approval's words where a card isn't drawn.
func requestApproved(language string) string {
	if language == delivery.Korean {
		return "요청 승인됨: "
	}
	return "Request approved: "
}
