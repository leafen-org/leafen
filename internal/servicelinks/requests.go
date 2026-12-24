package servicelinks

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/account"
)

// Requests for access are told beyond the service holding the thing: a
// page's or a drive file's request goes to whoever may grant it in the
// holding service's own inbox, and, told here, in a service that tells
// people — the messenger's direct message. A holding service tells each request
// it makes (TellRequest) once it is kept; a service that tells people hears
// them (HearRequests); and a grantor's answer given there is decided by the
// holding service, by the same approval as its own screen's (Decide,
// Provider.Decide) — the grantor's rights, its sharing rules, no more. Once
// one is answered, wherever it was, the holding service tells that as well
// (TellAnswer), and whoever asked hears of it where they talk (HearAnswers).

// Request is someone's request for access to a thing, as its holding service
// tells it.
type Request struct {
	// Service is the holding service ("pages", "drive"), as Provider.Service;
	// ID is the request's own ID there, which Decide is handed back.
	Service, ID string
	// Address is the thing's address, a path of the server's, as a link to it
	// reads; Kind (Card.Kind) and Title say what it is.
	Address, Kind, Title string
	// Requester is the account that asks, Role what they ask for, and
	// Message their words, if they gave any.
	Requester string
	Role      Role
	Message   string
	// Grantors are the accounts that may grant it, each to be told.
	Grantors []string
}

// HearRequests has service's hear told every request a holding service
// tells, as it tells it, while service is on (UseOn): hear doesn't keep it
// waiting, and what it does with one is its own — a request told nowhere
// else still stands in the holding service.
func (set *Set) HearRequests(service string, hear func(ctx context.Context, request Request)) {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.hearers = append(set.hearers, hearer{service: service, hear: hear})
}

// hearer is a service that hears requests (HearRequests).
type hearer struct {
	service string
	hear    func(ctx context.Context, request Request)
}

// TellRequest tells a request to every service that hears them. A holding
// service calls it once the request is kept, outside its transaction.
func (set *Set) TellRequest(ctx context.Context, request Request) {
	if request.Service == "" || request.ID == "" || len(request.Grantors) == 0 {
		return
	}
	set.mu.RLock()
	hearers, on := slices.Clone(set.hearers), set.on
	set.mu.RUnlock()
	for _, each := range hearers {
		if on == nil || on(each.service) {
			each.hear(ctx, request)
		}
	}
}

// Answer is a request answered, as its holding service tells it.
type Answer struct {
	// Service, Address, Kind and Title are the thing's, as Request's: its
	// title is for someone who may open it now, and not for one declined.
	Service, Address, Kind, Title string
	// Requester is the account that asked, and Decider the one that answered.
	Requester, Decider string
	Approved           bool
	// Message is what the decider said with it, if anything.
	Message string
}

// HearAnswers has service's hear told every answer a holding service tells,
// as HearRequests has it told the requests.
func (set *Set) HearAnswers(service string, hear func(ctx context.Context, answer Answer)) {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.answerers = append(set.answerers, answerer{service: service, hear: hear})
}

// answerer is a service that hears answers (HearAnswers).
type answerer struct {
	service string
	hear    func(ctx context.Context, answer Answer)
}

// TellAnswer tells an answer to every service that hears them. A holding
// service calls it once the answer is kept, outside its transaction.
func (set *Set) TellAnswer(ctx context.Context, answer Answer) {
	if answer.Service == "" || answer.Requester == "" || answer.Requester == answer.Decider {
		return
	}
	set.mu.RLock()
	answerers, on := slices.Clone(set.answerers), set.on
	set.mu.RUnlock()
	for _, each := range answerers {
		if on == nil || on(each.service) {
			each.hear(ctx, answer)
		}
	}
}

// Decide answers a request of service's (Request.ID) as the grantor
// answered it in another service: approved or declined by the holding
// service's own approval, judging the grantor as it judges their own
// answer on its screen — whether they may, what its rules let them give. A
// holding service that decides none here refuses (Failed).
func (set *Set) Decide(ctx context.Context, grantor account.Identity, service, id string, approve bool) error {
	set.mu.RLock()
	index := slices.IndexFunc(set.providers, func(each Provider) bool { return each.Service == service && (set.on == nil || set.on(service)) })
	var decide func(context.Context, account.Identity, string, bool) error
	if index >= 0 {
		decide = set.providers[index].Decide
	}
	set.mu.RUnlock()
	if decide == nil {
		return Refusal{Reason: Failed, Message: "This request is answered where it was made."}
	}
	if grantor.UserID == "" {
		return Refusal{Reason: NotPermitted, Message: "A request is answered by someone who may grant it."}
	}
	if may, err := set.appMay(ctx, grantor, service, account.AppChanges); err != nil {
		return err
	} else if !may {
		return appRefusal(service, account.AppChanges)
	}
	return decide(ctx, grantor, id, approve)
}
