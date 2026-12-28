//go:build !leafen_noapps

package app

import (
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/text/unicode/norm"
)

func init() { handoverHoldRequests = appEndpointGates.Hold }

// serveTakenOverEndpoint answers a request to an app's endpoint whose place
// a service took, while that service answers, the app no longer runs there
// and no other app holds the slug: to where the service keeps what was
// there, or that it is gone.
// The request's own app password names its person, so the service leads
// them to their own place; a wrong one is counted as a wrong app password
// anywhere is.
func serveTakenOverEndpoint(event *core.RequestEvent) (bool, error) {
	slug, key := event.Request.PathValue("slug"), event.Request.PathValue("key")
	for _, service := range servicesOn() {
		over := service.Takeover
		if over.AppID == "" || over.Slug != slug || over.Endpoint != key || !serviceAnswers(event.Request.Context(), service) {
			continue
		}
		// Another app on the slug answers as its own, and so does the app
		// itself while it runs: until the service holds all its files, its
		// people reach them where they always did.
		holders, err := loadAppInstalls(event.App, "[[slug]] = {:slug} AND ([[app_id]] != {:app} OR [[removed_at]] = 0 AND [[status]] = 'active')",
			dbx.Params{"slug": slug, "app": over.AppID})
		if err != nil {
			return true, appEndpointFailure(event, "Leafen couldn't read the app.", err)
		}
		if len(holders) > 0 {
			return false, nil
		}
		path := []string{}
		for _, name := range strings.Split(event.Request.PathValue("path"), "/") {
			if name != "" {
				path = append(path, norm.NFC.String(name))
			}
		}
		location, gone := over.Moved(event.Request.Context(), takenOverPerson(event, service), path)
		appEndpointHeaders(event.Response.Header())
		if gone {
			return true, appEndpointPlain(event, http.StatusGone, "This is no longer here: "+serviceCalled(service)+" took the app's place.")
		}
		// A folder asked for as one, its path ending in a slash, is led to as one.
		if strings.HasSuffix(event.Request.URL.Path, "/") && !strings.HasSuffix(location, "/") {
			location += "/"
		}
		if origin, err := publicServerOrigin(event.Request); err == nil {
			location = origin + location
		}
		event.Response.Header().Set("Location", location)
		return true, appEndpointPlain(event, http.StatusPermanentRedirect, "Moved to "+location)
	}
	return false, nil
}

// takenOverPerson is the person a request's app password for the service
// names, "" for none or a wrong one.
func takenOverPerson(event *core.RequestEvent, service Service) string {
	username, secret, basic := event.Request.BasicAuth()
	if !basic || strings.TrimSpace(secret) == "" {
		return ""
	}
	now := time.Now()
	misses := appPasswordMisses.key(event.Request, username)
	if appPasswordMisses.blocked(misses, now) {
		return ""
	}
	identity, signedIn, err := serviceAppPasswordPerson(event.App, event.Request, service.Name, username, secret, now)
	if err != nil {
		return ""
	}
	if !signedIn {
		appPasswordRefused(event.App, event.Request, misses, username, appPasswordDoor{Service: service.Name}, now)
		return ""
	}
	return identity.UserID
}
