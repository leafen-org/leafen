package platform

import (
	"context"
	"encoding/json"
	"slices"
	"time"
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

// mailStill says whether an app's mail on its way may go yet: not once the app
// was stopped or removed meanwhile, or its mail closed.
func (service *Service) mailStill(appID string) func(context.Context) bool {
	return func(ctx context.Context) bool {
		app := service.appByID(appID)
		return app != nil && app.runs() && service.doorOpen(ctx, app, "network.mail") == nil
	}
}

// comesAgain names a run that is tried again where it fails, the same for
// each of its tries: what is done later, a webhook's call, a change in the
// app's tables or in a database it follows, and one at a set time that is done
// once more where the server stopped in the middle of it (endCutOff). "" for a
// run that goes once.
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
	case bySchedule:
		of, _ := run.told["schedule"].(map[string]string)
		due, err := time.Parse(time.RFC3339, of["due"])
		if err == nil && slices.ContainsFunc(run.app.manifest.Schedules, func(each schedule) bool { return each.Key == of["key"] && each.Repeatable }) {
			return bySchedule + ":" + of["key"] + ":" + run.person.UserID + ":" + stamp(due)
		}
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
