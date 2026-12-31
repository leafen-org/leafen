package platform

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// A picture an app names by an address outside, in what it writes in another
// service as a person, is read from there by whoever looks at it — by the
// server for them, but the address goes out all the same, with whatever the
// app wrote into it. So it is a way out like leafen_relay's, and goes to the
// same places: those of the manifest's network.relay and, for an app that
// reads the web (network.web), any on it, as the administrator lets each now.
// What it writes in a page is held so too, wherever an address there is read
// as someone opens it (internal/app/app_pictures_outside.go).

// pictureShown is how a picture is in the record of an app's calls outside.
const pictureShown = "PICTURE"

// PicturesOutside says why an app, acting as someone (account.Identity.App),
// may not have people read pictures at these addresses, "" where it may; each
// is in the record of its calls outside.
func (service *Service) PicturesOutside(ctx context.Context, person account.Identity, addresses []string) (string, error) {
	app := service.appByID(strings.TrimPrefix(person.App.ID, actorID("")))
	if app == nil {
		return "The app isn't installed.", nil
	}
	settings, err := service.settingValues(ctx, app.manifest.ID)
	if err != nil {
		return "", err
	}
	// All or none: the record says the one that kept the rest back, or all that go.
	records := []outbound.Record{}
	for _, address := range addresses {
		target, err := url.Parse(address)
		if err != nil || target.Host == "" {
			return "A picture outside Leafen is named by a whole http or https address.", nil
		}
		record := outbound.Record{Method: pictureShown, Outcome: "ok", RequestBytes: len(address), Host: target.Host, Path: outbound.KeptPath(target.EscapedPath())}
		if address == account.AnywhereOutside {
			record.Host, record.Path = "*", ""
		}
		if no := service.pictureOutside(ctx, app, person.UserID, target, settings); no != nil {
			record.Outcome = "denied"
			service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, person, record)
			at := "What is at " + record.Host
			if address == account.AnywhereOutside {
				at = "An address of its own choosing"
			}
			return at + " isn't read for this app: " + relayNo(no, "").Message, nil
		}
		records = append(records, record)
	}
	for _, record := range records {
		service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, person, record)
	}
	return "", nil
}

// pictureOutside is why an app may not have a picture outside read, nil where it may.
func (service *Service) pictureOutside(ctx context.Context, app *installed, userID string, target *url.URL, settings map[string]string) error {
	if service.outsideClosed(ctx) {
		return errOutsideClosed
	}
	if err := service.broughtShut(ctx, app.manifest.ID, sentToURL(target)); err != nil {
		return err
	}
	if err := service.carriesOut(ctx, app, userID); err != nil {
		return err
	}
	network := partOf(app.manifest.Network)
	if target.String() == account.AnywhereOutside && !network.Web {
		if no := app.keptShut("network.web"); no != nil {
			return no
		}
		return saysNo(reasonNotDeclared, "The app may not reach just any address (network.web).")
	}
	if _, listed := outbound.EntryFor(app.manifest.relayedAt(network.Relay, settings), target); !listed {
		if no := app.keptShutAt(target, http.MethodGet, settings); no != nil {
			return no
		}
		if !network.Web {
			return saysNo(reasonNotDeclared, "The app may reach no such address (network.relay, network.web).")
		}
		if err := outbound.OnTheWeb(target); err != nil {
			return saysNo(reasonNotDeclared, "%v.", err)
		}
	}
	return service.mayLeave(ctx, userID, account.Leaving{To: target})
}
