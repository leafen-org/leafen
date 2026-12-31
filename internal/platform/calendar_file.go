package platform

import (
	"context"
	"encoding/json"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/delivery"
)

// A date an app gives for a calendar, in a mail (leafen_mail's ics) or as a
// file its screen hands over (leafen_calendar_file). Both are written in one
// place and name the date alike: a calendar goes by that name, so one who took
// the date from the screen and is then sent it by mail has it once, and the
// mail that moves it or takes it off changes the one they have.

// dateEvent is a date of an app's as a calendar gets it, asked for at a moment
// and organized by no one. Its name is made of the app's own for it (ID) with
// the server's key, so no other app's and no other server's date is taken for
// it: made otherwise, the mails to come would no longer change the dates that
// people already have.
func (service *Service) dateEvent(ctx context.Context, app *installed, date mailDate, asked time.Time) (delivery.MailEvent, error) {
	key, err := service.mailKey(ctx)
	if err != nil {
		return delivery.MailEvent{}, err
	}
	return delivery.MailEvent{UID: keyed(key, "event", app.manifest.ID, date.ID) + "@leafen", Title: date.Title, Place: date.Place, Text: date.Text,
		Start: date.Start, End: date.End, Cancelled: date.Cancelled, Asked: asked}, nil
}

// calendarFiler is the host function leafen_calendar_file for a run: a date's
// file for the app to give at its screen. It takes the very date leafen_mail
// does and sends nothing, so it needs no mail of the server's and nothing in
// the manifest. Who organizes the date isn't in it: an invitation goes by mail,
// which is how its answer comes back.
func (service *Service) calendarFiler(run performance) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		date := mailDate{}
		if json.Unmarshal(payload, &date) != nil {
			return nil, saysNo(reasonRequest, `leafen_calendar_file takes a date as leafen_mail does in its ics, such as {"id", "title", "start", "end"}`)
		}
		if err := date.check(); err != nil {
			return nil, err
		}
		texts, err := service.mailTexts(ctx, run.app, mailAsked{ICS: &date})
		if err != nil {
			return nil, err
		}
		event, err := service.dateEvent(ctx, run.app, date.filled(texts), appNow())
		if err != nil {
			return nil, err
		}
		text, err := event.File()
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]string{"text": text})
	}
}
