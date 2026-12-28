package platform

import (
	"context"
	"encoding/json"
)

// What sending an app's mail asks of the rest of the platform: whether the
// server sends any now, which run asks, and what goes along.

// mailReady says why no app's mail is taken on this server as things stand,
// "" where it is: every app's ways out are shut, or there is no mail server.
func mailReady(ctx context.Context, service *Service, app *installed) string {
	if why := outOpen(ctx, service, app); why != "" {
		return why
	}
	if !service.mailsGo(ctx) {
		return reasonNotSet
	}
	return ""
}

// mailsHeld says the line waits: while every app's ways out are shut nothing of
// theirs leaves, and what was asked for before is there for when they open
// again, or is given up once it is a day old as any mail that couldn't go.
func (service *Service) mailsHeld(ctx context.Context) bool { return service.outsideClosed(ctx) }

// comesAgain names a run that is tried again where it fails, the same for
// each of its tries: what is done later, a webhook's call, and a change in the
// app's tables or in a database it follows. "" for a run that goes once.
func (run performance) comesAgain() string {
	if later := run.once(); later != "" {
		return byJob + ":" + later
	}
	switch run.by {
	case byHook, byEvent:
		of := run.told[run.by]
		if hook, is := of.(map[string]any); is && run.by == byHook {
			of = hook["id"]
		}
		name, err := json.Marshal(of)
		if err != nil {
			return ""
		}
		// Two people are told of one change alike: each one's run is another (follows.go).
		if run.by == byEvent && run.person.UserID != "" {
			return run.by + ":" + run.person.UserID + ":" + string(name)
		}
		return run.by + ":" + string(name)
	}
	return ""
}

// mailGuestLink is the link a mail to an address carries, of someone with no
// account's own, for so many days (leafen_guest_link).
func (service *Service) mailGuestLink(ctx context.Context, run performance, open string, days int) (string, *mailLink, error) {
	made, err := service.makeOwnLink(ctx, run, open, days)
	if err != nil {
		return "", nil, err
	}
	return made.URL, &mailLink{ID: made.ID, Expires: made.Expires}, nil
}
