package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/appengine"
)

// The short address of an app's public endpoint: /tv in place of
// /a/_platform/endpoints/signage/tv/, for what someone types on a television's
// remote or reads off a wall. The manifest only wishes for a name
// (endpoints[].short); the administrator gives it as they open the endpoint —
// that name, another or none — and it stands with the endpoint's opening: it
// ends as the endpoint is shut or the app removed, and is offered again as the
// endpoint is opened again soon (endpoint_aside.go). The server leads a browser
// on from it to the endpoint's own address and answers nothing at it
// (internal/app/root_names.go), so what an endpoint may answer, to whom and
// how often is decided at the one address.
//
// Which names are Leafen's own is the server's to say
// (account.Checks.RootNameHeld), as it is again each time one is opened: a
// release that puts something of Leafen's at a name has it from then on.

const (
	minShortName = 2
	maxShortName = 30
)

// shortNamePattern is a short address's name: words of small letters and
// digits with a hyphen between them. One letter alone is Leafen's kind of
// path (/p, /a), and a page's ID, 32 letters or 36, is longer than any.
var shortNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func shortNameValid(name string) bool {
	return len(name) >= minShortName && len(name) <= maxShortName && shortNamePattern.MatchString(name)
}

// checkShort is what the manifest may wish for an endpoint's short address.
func (endpoint endpointPart) checkShort() error {
	switch {
	case endpoint.Short == "":
		return nil
	case !endpoint.Public:
		return fmt.Errorf("endpoints %s has a short address only as a public endpoint (public)", endpoint.Key)
	case !shortNameValid(endpoint.Short):
		return fmt.Errorf("endpoints %s short is %d to %d small letters and digits, a hyphen between words", endpoint.Key, minShortName, maxShortName)
	}
	return nil
}

// Why a name isn't given to an endpoint, "" where it may be.
const (
	shortInvalid = "short_invalid"
	shortHeld    = "short_held"
	shortTaken   = "short_taken"
)

// shortSaid is each reason's line for a program; the screens have their own.
var shortSaid = map[string]string{
	shortInvalid: fmt.Sprintf("A short address is %d to %d small letters and digits, a hyphen between words.", minShortName, maxShortName),
	shortHeld:    "Leafen keeps that name for itself. Choose another.",
	shortTaken:   "Another app has that name. Choose another.",
}

// rootNameHeld says whether a name at the server's root is Leafen's own.
func (service *Service) rootNameHeld(name string) bool {
	return service.checks.RootNameHeld != nil && service.checks.RootNameHeld(name)
}

// shortRefused is why an app's endpoint can't have a name as its short
// address: one that isn't a name, one of Leafen's own, another installed app's
// (its address's, or its endpoint's short one) or another endpoint's of its own.
func (service *Service) shortRefused(ctx context.Context, app *installed, key, name string) (string, error) {
	if !shortNameValid(name) {
		return shortInvalid, nil
	}
	if service.rootNameHeld(name) {
		return shortHeld, nil
	}
	if other, held := service.app(name); held && other.manifest.ID != app.manifest.ID {
		return shortTaken, nil
	}
	holder, endpoint, err := service.shortHolder(ctx, name)
	if err != nil || holder == nil || holder.manifest.ID == app.manifest.ID && endpoint == key {
		return "", err
	}
	return shortTaken, nil
}

// wishedShort is the short address an endpoint of an app's is offered as it is
// opened: the one it had till it was shut, or the one the app wishes for, "" for
// none, or one it can't have.
func (service *Service) wishedShort(ctx context.Context, app *installed, endpoint endpointPart) string {
	if had, err := service.shortBefore(ctx, app, endpoint.Key); err == nil && had != "" {
		return had
	}
	if endpoint.Short == "" {
		return ""
	}
	if refused, err := service.shortRefused(ctx, app, endpoint.Key, endpoint.Short); refused != "" || err != nil {
		return ""
	}
	return endpoint.Short
}

// shortHolder is the installed app and its public endpoint a short address
// leads to, nil for a name none has: an app's new version may have no such
// endpoint any more.
func (service *Service) shortHolder(ctx context.Context, name string) (*installed, string, error) {
	appID, key := "", ""
	err := service.db.QueryRowContext(ctx, `SELECT app_id, endpoint FROM endpoint_open WHERE short = ? AND short <> ''`, name).Scan(&appID, &key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	app := service.appByID(appID)
	if app == nil || !app.manifest.publicEndpoint(key) {
		return nil, "", nil
	}
	return app, key, nil
}

// publicEndpoint says whether the app has a public endpoint of this key.
func (manifest Manifest) publicEndpoint(key string) bool {
	return slices.ContainsFunc(manifest.Endpoints, func(each endpointPart) bool { return each.Key == key && each.Public })
}

// ShortAddress is the path a name at the server's root leads on to, the public
// endpoint's an administrator gave it to, "" for a name none has. The server
// asks it for a path nothing of its own answers (app.Service.ShortAddress).
func (service *Service) ShortAddress(ctx context.Context, name string) string {
	if service.db == nil || !shortNameValid(name) {
		return ""
	}
	app, key, err := service.shortHolder(ctx, name)
	if err != nil || app == nil {
		return ""
	}
	return endpointPath(app.manifest.Slug, key)
}

// endpointPath is the path an app's endpoint is at.
func endpointPath(slug, key string) string { return EndpointsPrefix + slug + "/" + key + "/" }

// addressAsked is what a worker sends leafen_link: a place in the app, or one of
// its endpoints by its key.
type addressAsked struct {
	placeAsked
	Endpoint string `json:"endpoint"`
}

// endpointLink is the address of one of an app's endpoints, and the short one
// the administrator gave it.
type endpointLink struct {
	URL   string `json:"url"`
	Short string `json:"short,omitempty"`
	endpointPaths
}

// endpointPaths is where an endpoint is on the server, whatever the server's
// own address: what comes after that, in the endpoint's address and in its
// short one; public once it answers anyone, and only then has it a short one.
type endpointPaths struct {
	Path      string `json:"path"`
	ShortPath string `json:"shortPath,omitempty"`
	Public    bool   `json:"public"`
}

// linkToEndpoint answers a worker's leafen_link for one of its app's own
// endpoints, for it to tell its people where to open it. With no address of
// the server's (origin) the no it is told says the paths alone: which name the
// request came by is its asker's word, and never fills in for it.
func (service *Service) linkToEndpoint(ctx context.Context, app *installed, asked addressAsked, origin string) ([]byte, error) {
	at := slices.IndexFunc(app.manifest.Endpoints, func(each endpointPart) bool { return each.Key == asked.Endpoint })
	if at < 0 || asked.Open != "" {
		return nil, saysNo(reasonRequest, `leafen_link takes {"open": "…"}, or {"endpoint": "…"} with the key of one of the app's own`)
	}
	paths := endpointPaths{Path: endpointPath(app.manifest.Slug, asked.Endpoint)}
	if app.manifest.Endpoints[at].Public {
		opened, short, err := service.endpointStanding(ctx, app.manifest.ID, asked.Endpoint)
		if err != nil {
			return nil, err
		}
		if paths.Public = opened; short != "" && !service.rootNameHeld(short) {
			paths.ShortPath = "/" + short
		}
	}
	if origin == "" {
		no := saysNo(reasonNotSet, "%s", noAddressElsewhere)
		no.endpointPaths = &paths
		return nil, no
	}
	link := endpointLink{URL: origin + paths.Path, endpointPaths: paths}
	if paths.ShortPath != "" {
		link.Short = origin + paths.ShortPath
	}
	return json.Marshal(link)
}

const noAddressElsewhere = "This server has no address people elsewhere open it at."

// linker is the host function leafen_link for an app: an address its people
// open it by, wherever they read it — so one only they can come in by, as
// every address of the app's, which says nothing of what is there to anyone
// else — or where one of its endpoints is.
func (service *Service) linker(app *installed) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := addressAsked{}
		if json.Unmarshal(payload, &asked) != nil {
			return nil, saysNo(reasonRequest, `leafen_link takes {"open": "…"}`)
		}
		if len(asked.Open) > maxNoticeOpen {
			return nil, saysNo(reasonSize, "open is at most %d bytes", maxNoticeOpen)
		}
		origin := service.linkOrigin()
		if asked.Endpoint != "" {
			return service.linkToEndpoint(ctx, app, asked, origin)
		}
		if origin == "" {
			return nil, saysNo(reasonNotSet, "%s", noAddressElsewhere)
		}
		return json.Marshal(placeMade{URL: origin + appLink(app, asked.Open)})
	}
}

// openEndpoint keeps one of an app's public endpoints opened, with its short
// address or none. A name kept by an endpoint that is no more is let go first.
// When it was opened names the opening (endpointOpening), and is written to the
// moment; one shut a while ago is opened as of when it was before (shutEndpoint).
func (service *Service) openEndpoint(ctx context.Context, app *installed, key, short, by string) error {
	shut, err := service.shutEndpoint(ctx, app.manifest.ID, key)
	if err != nil {
		return err
	}
	opened := shut.Opened
	if opened == "" {
		opened = appNow().UTC().Format(time.RFC3339Nano)
	}
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if short != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE endpoint_open SET short = '' WHERE short = ?`, short); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO endpoint_open (app_id, endpoint, opened_by, opened_at, short) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (app_id, endpoint) DO UPDATE SET short = excluded.short`, app.manifest.ID, key, by, opened, short); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM platform_settings WHERE key = ?`, shutSetting(app.manifest.ID, key)); err != nil {
		return err
	}
	return tx.Commit()
}

// readShort is a short address as someone wrote it: with the slash before it,
// or in capitals, as a television's keys may write it.
func readShort(written string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(written), "/"))
}
