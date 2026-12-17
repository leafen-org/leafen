package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/servicelinks"
)

// Links to the server's other services' things — a page, a database, a
// drive's file or folder — put in a message, read through the server's one
// set of links between services (internal/servicelinks): the thing stays
// in its service, once, and each person sees the link's card as that
// service lets them (links.cards) — what it is where they can open it,
// that they can't where they can't, that it was deleted where it was.
// Whoever put the link in a conversation hears who in it can't open it
// (links.reach) and may give them access within their own rights, by the
// holding service's sharing rules (links.share), as Slack's Google Drive
// app asks whoever shared a file in a channel whether to change its
// permissions. Someone still without access asks the thing's owner on the
// holding service's own screen. The three are the messenger's own methods,
// for its screens; Slack's Web API has none. Each asks as the caller is —
// the person, their agent or an app acting as them —, which the holding
// service judges as it judges their own requests to it.

// UseServiceLinks hands the messenger a set of links between services in
// place of the server's own (servicelinks.Server), as its tests do.
func (service *Service) UseServiceLinks(set *servicelinks.Set) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.links = set
}

func (service *Service) serviceLinks() *servicelinks.Set {
	service.mu.RLock()
	defer service.mu.RUnlock()
	if service.links != nil {
		return service.links
	}
	return servicelinks.Server()
}

// ownLink says whether a link names a thing of one of the server's
// services, whose card the screens draw for each reader: no preview is read
// of it as of a page on the web.
func (service *Service) ownLink(ctx context.Context, link string) bool {
	_, ours, err := service.serviceLinks().Reach(ctx, account.Identity{}, link, nil)
	return ours && err == nil
}

// maxCardLinks is how many links one links.cards reads.
const maxCardLinks = 100

func (w *web) registerLinks(api *slackapi.API) {
	api.Handle("links.cards", reading(w.linksCards))
	api.Handle("links.reach", reading(w.linksReach))
	api.Handle("links.share", changing(w.linksShare))
	w.registerAccessAsks(api)
}

// linksCards are the cards of the links asked about, for the caller: one
// for each that names a thing of the server's, in their order.
func (w *web) linksCards(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	links := listArg(call, "links")
	if len(links) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(links) > maxCardLinks {
		return nil, slackapi.Refuse("too_many_links")
	}
	cards, err := w.service.serviceLinks().Cards(ctx, me.account, links)
	if err != nil {
		return nil, err
	}
	shown := make([]map[string]any, 0, len(cards))
	for _, card := range cards {
		shown = append(shown, cardObject(card))
	}
	return slackapi.Result{"cards": shown}, nil
}

// cardObject is a link's card as the screens read it.
func cardObject(card servicelinks.Card) map[string]any {
	shown := map[string]any{"url": card.Address, "service": card.Service, "can_open": card.CanOpen, "gone": card.Gone}
	if !card.CanOpen {
		return shown
	}
	shown["kind"], shown["id"], shown["role"], shown["can_share"] = card.Kind, card.ID, string(card.Role), card.CanShare
	shown["title"], shown["icon"], shown["thumbnail"], shown["mimetype"], shown["owner"] = card.Title, card.Icon, card.Thumbnail, card.MimeType, card.Owner
	if !card.Modified.IsZero() {
		shown["modified"] = card.Modified.Unix()
	}
	return shown
}

// reach is who of a conversation's people can't open what a link names:
// the people (their user and account IDs, the caller aside), those of them
// who can't, and the caller's own card of it.
type reach struct {
	users, accounts []string
	cant            []int
	card            servicelinks.Card
}

func (w *web) reachOf(ctx context.Context, me caller, conversation int64, link string) (reach, error) {
	set := w.service.serviceLinks()
	cards, err := set.Cards(ctx, me.account, []string{link})
	if err != nil {
		return reach{}, err
	}
	if len(cards) == 0 {
		return reach{}, slackapi.Refuse("link_not_found")
	}
	users, accounts, err := me.data.MemberPeople(ctx, conversation)
	if err != nil {
		return reach{}, err
	}
	found := reach{card: cards[0]}
	for at, account := range accounts {
		if account != me.account.UserID {
			found.users, found.accounts = append(found.users, users[at]), append(found.accounts, account)
		}
	}
	cant, _, err := set.Reach(ctx, me.account, link, found.accounts)
	if refusal := (servicelinks.Refusal{}); errors.As(err, &refusal) {
		return reach{}, slackapi.Refuse(string(refusal.Reason))
	}
	if err != nil {
		return reach{}, err
	}
	for at, account := range found.accounts {
		if slices.Contains(cant, account) {
			found.cant = append(found.cant, at)
		}
	}
	return found, nil
}

// linksReach is who of a conversation's people can't open what a link put
// in it names, and whether the caller may give them access, and as what.
func (w *web) linksReach(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	found, err := w.reachOf(ctx, me, channel.PK, arg(call, "link"))
	if err != nil {
		return nil, err
	}
	cant := []string{}
	for _, at := range found.cant {
		cant = append(cant, found.users[at])
	}
	return slackapi.Result{"cant": cant, "card": cardObject(found.card)}, nil
}

// linksShare gives those of a conversation's people who can't open what a
// link names access to it (the users asked, or all of them), as the role
// asked, from the caller, by the holding service's rules: whom it gave
// access to and whom it couldn't, each with why.
func (w *web) linksShare(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	role := servicelinks.Role(arg(call, "role"))
	if role.Rank() == 0 {
		return nil, slackapi.Refuse("invalid_role")
	}
	link := arg(call, "link")
	found, err := w.reachOf(ctx, me, channel.PK, link)
	if err != nil {
		return nil, err
	}
	asked := listArg(call, "users")
	people, users := []string{}, map[string]string{}
	for _, at := range found.cant {
		if len(asked) == 0 || slices.Contains(asked, found.users[at]) {
			people = append(people, found.accounts[at])
			users[found.accounts[at]] = found.users[at]
		}
	}
	given, refused := []string{}, map[string]any{}
	if len(people) == 0 {
		return slackapi.Result{"given": given, "refused": refused}, nil
	}
	shared, _, err := w.service.serviceLinks().Share(ctx, servicelinks.Share{
		Actor: me.account, Address: link, People: people, Role: role, Notify: flag(call, "notify"), Said: servicelinks.SaidOf(me.account),
	})
	if refusal := (servicelinks.Refusal{}); errors.As(err, &refusal) {
		return nil, slackapi.Refuse(string(refusal.Reason))
	}
	if err != nil {
		return nil, err
	}
	for _, account := range shared.Given {
		if user, ok := users[account]; ok {
			given = append(given, user)
		}
	}
	// Those given it read its card again where they have it open, now.
	if len(shared.Given) > 0 {
		w.live.Send(shared.Given, realtime.Event{"type": "link_access_given", "link": link})
	}
	for account, refusal := range shared.Refused {
		if user, ok := users[account]; ok {
			refused[user] = map[string]any{"reason": string(refusal.Reason), "code": refusal.Code, "message": refusal.Message}
		}
	}
	return slackapi.Result{"given": given, "refused": refused}, nil
}

// listArg is an argument that lists words: a JSON array, as the screens
// send it, or words between commas.
func listArg(call *slackapi.Call, name string) []string {
	found := []string{}
	add := func(word string) {
		if word = strings.TrimSpace(word); word != "" && !slices.Contains(found, word) {
			found = append(found, word)
		}
	}
	switch value := call.Args[name].(type) {
	case []any:
		for _, one := range value {
			if word, ok := one.(string); ok {
				add(word)
			}
		}
		return found
	}
	words := arg(call, name)
	var listed []string
	if strings.HasPrefix(words, "[") && json.Unmarshal([]byte(words), &listed) == nil {
		for _, word := range listed {
			add(word)
		}
		return found
	}
	for _, word := range strings.Split(words, ",") {
		add(word)
	}
	return found
}
