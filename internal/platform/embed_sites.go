package platform

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/idna"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/webscreens"
)

// An app's screen on another website's page (docs/platform-apps.md "On another
// website's page"): a shop's homepage holds the booking app where its visitors
// are. It opens at an address of its own, /a/<slug>/_/embed, for someone with
// no account alone: its page reads no sign-in of the browser's, so a page
// around it has no member's screen to lay under its own and have pressed. The
// server's administrator names the websites, each by its origin, for an app
// that says it can be so held (guests.embed) and is open by its address; the
// browser holds the page, and the app's files a visit begun there opens, to
// those by frame-ancestors. A visit remembers its site and ends with it.

// embedSitesMost is how many websites the administrator names for an app.
const embedSitesMost = 10

// embeddedGuest is whom the files of an app's screen are opened to on the
// other websites' pages: a ticket of theirs, and no other, opens files such a
// page may be around.
const embeddedGuest = "guest:embedded"

const stepEmbedSites = `
	-- The websites whose pages may hold an app's screen for people with no
	-- account, each by its origin, as the administrator named them
	-- (embed_sites.go), and the one a visit began on, '' for any other visit.
	CREATE TABLE embed_sites (
		app_id TEXT NOT NULL,
		site TEXT NOT NULL,
		set_by TEXT NOT NULL,
		set_at TEXT NOT NULL,
		PRIMARY KEY (app_id, site)
	);
	ALTER TABLE guest_sessions ADD COLUMN site TEXT NOT NULL DEFAULT '';
	CREATE INDEX guest_sessions_site ON guest_sessions (app_id, site) WHERE site <> '';`

var siteHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// siteNamed is a website's origin as browsers say it, false for what names no
// one website: one of http, a page of it, several by a "*", an IP address.
func siteNamed(text string) (string, bool) {
	at, err := url.Parse(strings.TrimSpace(text))
	if err != nil || !strings.EqualFold(at.Scheme, "https") || at.User != nil || at.Path != "" && at.Path != "/" ||
		at.RawQuery != "" || at.ForceQuery || at.Fragment != "" {
		return "", false
	}
	host, err := idna.Lookup.ToASCII(at.Hostname())
	if err != nil || len(host) > 253 || !siteHost.MatchString(host) {
		return "", false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return "", false
	}
	port := at.Port()
	if port == "" || port == "443" {
		return "https://" + host, true
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", false
	}
	return "https://" + host + ":" + strconv.Itoa(number), true
}

// embedSites are the websites the administrator named for an app, as they
// were added; none where they can't be read.
func (service *Service) embedSites(ctx context.Context, appID string) []string {
	sites, err := texts(service.db.QueryContext(ctx, `SELECT site FROM embed_sites WHERE app_id = ? ORDER BY set_at, site`, appID))
	if err != nil {
		return nil
	}
	return sites
}

// embedsOn are the websites whose pages may hold an app's screen now: those
// named, while the app is open by its address and its version says it can be held.
func (service *Service) embedsOn(ctx context.Context, app *installed) []string {
	if !service.opensByAddress(ctx, app) || !app.manifest.Guests.Embed {
		return nil
	}
	return service.embedSites(ctx, app.manifest.ID)
}

// siteStands says whether visits begun on a website stand: any that began on none does.
func (service *Service) siteStands(ctx context.Context, app *installed, site string) bool {
	return site == "" || slices.Contains(service.embedsOn(ctx, app), site)
}

// keptFromEmbedded says a part of an app never works on another website's
// page: what the browser asks its person for there it asks in the name of the
// page around it, so none of it is asked.
func keptFromEmbedded(name string) bool {
	return strings.HasPrefix(name, deviceKind) && name != deviceKind+deviceCompute
}

// embeddedAsksNothing has the browser give the page, and the app's frame in
// it, none of what a page asks its person for, whatever the page around hands on.
// A name the browser doesn't know would be an error in that page's console: the
// two some Chromes don't, a light's sensor and Bluetooth, are off in the app's
// frame all the same, as it is handed neither.
var embeddedAsksNothing = strings.Join([]string{"accelerometer=()", "autoplay=()", "camera=()",
	"clipboard-read=()", "clipboard-write=()", "display-capture=()", "encrypted-media=()", "fullscreen=()", "gamepad=()", "geolocation=()",
	"gyroscope=()", "hid=()", "identity-credentials-get=()", "idle-detection=()", "local-fonts=()", "magnetometer=()", "microphone=()", "midi=()",
	"otp-credentials=()", "payment=()", "picture-in-picture=()", "publickey-credentials-create=()", "publickey-credentials-get=()",
	"screen-wake-lock=()", "serial=()", "storage-access=()", "usb=()", "window-management=()", "xr-spatial-tracking=()"}, ", ")

// embeddedPage answers the page other websites hold: GET /a/<slug>/_/embed. It
// is the same page for no app, one no website may hold and one some may, but
// for whom the browser lets hold it.
func (service *Service) embeddedPage(screens webscreens.Screens) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		app, _ := service.app(request.PathValue("slug"))
		held := screens
		held.Only = append([]string{}, service.embedsOn(request.Context(), app)...)
		header := response.Header()
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Permissions-Policy", embeddedAsksNothing)
		header.Set("X-Robots-Tag", "noindex")
		page := request.Clone(request.Context())
		page.URL.Path = BuildFiles
		held.ServeHTTP(response, page)
	}
}

// heldBySites is the policy of an app's file opened to a visit begun on
// another website: the pages around it may be the server's own and those websites'.
func (service *Service) heldBySites(ctx context.Context, app *installed, policy string) string {
	return strings.Replace(policy, framedBy, strings.Join(append([]string{"frame-ancestors 'self'"}, service.embedsOn(ctx, app)...), " "), 1)
}

// keepToSites ends the visits begun on websites that may hold the app's screen
// no more, with the links their guests made and their places in rooms.
func (service *Service) keepToSites(ctx context.Context, app *installed) {
	ctx = context.WithoutCancel(ctx)
	standing := service.embedsOn(ctx, app)
	left, _ := texts(service.db.QueryContext(ctx, `SELECT DISTINCT site FROM guest_sessions WHERE app_id = ? AND site <> ''`, app.manifest.ID))
	for _, site := range left {
		if slices.Contains(standing, site) {
			continue
		}
		// dropped writes: a visit left is refused as its site stands no more (visitKept), and so is a link of its guest's (linkMakerStands)
		_, _ = service.records().ExecContext(ctx, `DELETE FROM guest_links WHERE app_id = ? AND made_by IN (SELECT guest FROM guest_sessions WHERE app_id = ? AND site = ?)`,
			app.manifest.ID, app.manifest.ID, site)
		_, _ = service.records().ExecContext(ctx, `DELETE FROM guest_sessions WHERE app_id = ? AND site = ?`, app.manifest.ID, site)
	}
	service.rooms.Close(func(grant approoms.Grant) bool {
		return grant.App == app.manifest.ID && grant.Site != "" && !slices.Contains(standing, grant.Site)
	})
}

// embedView is what the administrator sees of it: the websites, and the
// address their pages hold, "" where others open the server at none of https.
type embedView struct {
	Sites []string `json:"sites"`
	Page  string   `json:"page,omitempty"`
	Most  int      `json:"most"`
}

func (service *Service) embedOf(request *http.Request, app *installed) *embedView {
	if app.whole.Guests == nil || !app.whole.Guests.Embed {
		return nil
	}
	view := &embedView{Sites: append([]string{}, service.embedSites(request.Context(), app.manifest.ID)...), Most: embedSitesMost}
	if origin := service.handOnOrigin(request); strings.HasPrefix(origin, "https://") {
		view.Page = origin + Prefix + app.manifest.Slug + "/_/embed"
	}
	return view
}

var errSitesFull = errors.New("as many websites as there may be")

// nameSite adds a website to an app's, or takes one away; it says whether that changed them.
func (service *Service) nameSite(ctx context.Context, appID, site string, on bool, by string) (bool, error) {
	if !on {
		gone, err := service.records().ExecContext(ctx, `DELETE FROM embed_sites WHERE app_id = ? AND site = ?`, appID, site)
		if err != nil {
			return false, err
		}
		count, err := gone.RowsAffected()
		return count > 0, err
	}
	added, err := service.records().ExecContext(ctx, `INSERT INTO embed_sites (app_id, site, set_by, set_at)
		SELECT ?, ?, ?, ? WHERE (SELECT count(*) FROM embed_sites WHERE app_id = ?) < ? ON CONFLICT DO NOTHING`,
		appID, site, by, stamp(appNow()), appID, embedSitesMost)
	if err != nil {
		return false, err
	}
	if count, err := added.RowsAffected(); err != nil || count > 0 {
		return count > 0, err
	}
	if sites := service.embedSites(ctx, appID); !slices.Contains(sites, site) {
		return false, errSitesFull
	}
	return false, nil
}

// adminEmbed names a website whose pages may hold an app's screen, or takes it
// away with every visit begun there: {"app", "site", "on"}. It is the
// administrator's own press, as letting guests in is.
func (service *Service) adminEmbed(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorPresses(response, request)
	if !ok {
		return
	}
	asked := struct {
		App  string `json:"app"`
		Site string `json:"site"`
		On   *bool  `json:"on"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.On == nil {
		refuse(response, http.StatusBadRequest, "embed_invalid", `This takes {"app": "app:<slug>", "site": "https://www.example.com", "on": true}.`)
		return
	}
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held || app.whole.Guests == nil || !app.whole.Guests.Embed {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app that other websites may hold.")
		return
	}
	site, named := siteNamed(asked.Site)
	if !named {
		refuse(response, http.StatusBadRequest, "embed_site_invalid", "A website is named by its https address alone, with nothing after it: https://www.example.com.")
		return
	}
	ctx := request.Context()
	changed, err := service.nameSite(ctx, app.manifest.ID, site, *asked.On, identity.UserID)
	switch {
	case errors.Is(err, errSitesFull):
		refuse(response, http.StatusConflict, "embed_sites_full", "An app has at most "+strconv.Itoa(embedSitesMost)+" websites: take one away first.")
		return
	case err != nil:
		refuse(response, http.StatusInternalServerError, "guests_unsaved", "It wasn't saved.")
		return
	case changed:
		line := account.Administered{What: account.AppEmbedSite, App: app.audited(), To: site}
		if !*asked.On {
			line.From, line.To = site, ""
		}
		service.noted(ctx, identity.UserID, line)
		service.keepToSites(ctx, app)
		service.appsChanged()
	default:
		nothingChanged(ctx)
	}
	answer(response, map[string]any{"ok": true, "embed": service.embedOf(request, app)})
}
