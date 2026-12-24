package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/netproxy"
	"leafen.org/leafen/internal/outbound"
)

// The server's own connections outside its network — the update notice, the
// app catalog, the tunnels, link previews and the other
// requests a person's action or an administrator's setting starts — are
// listed in docs/self-hosting.md ("Outside connections"); workspace data goes
// to none of them on its own. One switch turns them all off for a closed
// network: LEAFEN_OUTWARD_CONNECTIONS=off for the whole deployment, or the
// administrator's line under Access from outside. It is on unless turned off.
//
// Off, nothing reaches past this computer and its network — its private,
// link-local and tailnet addresses and the names that resolve there
// (network_reach.go) — so a closed network's own mail server, sign-in
// provider, backup target and proxy keep working. Every connection passes
// outwardDestinationRefused first: an HTTP request through its transport's
// Proxy, which is netproxy.ForRequest (the default transport's, its clones'
// and Leafen's own), asked on every request whether a proxy carries it or
// not; a connection that isn't HTTP (mail, the check of the server's own
// address) before it dials; and the tunnels, which are a program and a
// library reaching services of their own, don't start. Browsers draw maps
// without outside tiles. A new transport or dial that skips this boundary
// fails the build's check (scripts/check-outward-connections).

const outwardConnectionsEnv = "LEAFEN_OUTWARD_CONNECTIONS"

var errOutwardConnectionsOff = errors.New("this server's outside connections are turned off")

// outwardRefusal is a destination the switch refuses: errOutwardConnectionsOff,
// answered to a request whose route passes it on as its cause as the refusal
// it is (api_error_refused_not_changed.go), not as the route's failure.
type outwardRefusal struct {
	host   string
	answer error
}

func newOutwardRefusal(host string) error {
	return &outwardRefusal{host: host, answer: refusedFor(http.StatusForbidden, errorCodeOutwardConnectionsOff,
		"This server's outside connections are off, so it reaches nothing outside this computer and its network ("+host+
			"). An administrator turns them on under Server admin › Access from outside › Outside connections.")}
}

func (refusal *outwardRefusal) Error() string {
	return errOutwardConnectionsOff.Error() + ": " + refusal.host + " is outside this computer and its network"
}

func (refusal *outwardRefusal) Unwrap() []error {
	return []error{errOutwardConnectionsOff, refusal.answer}
}

// outwardConnectionsTurnedOff is the administrator's line, as last read or saved.
var outwardConnectionsTurnedOff atomic.Bool

func init() {
	netproxy.SetGuard(outwardDestinationRefused)
	// The default transport goes by the guarded proxy rule before anything
	// starts, as the program's start sets it again (cmd/leafen).
	netproxy.Install()
}

func outwardConnectionsOffByEnvironment() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(outwardConnectionsEnv)), "off")
}

// outwardConnectionsOff says whether the server keeps to its network.
func outwardConnectionsOff() bool {
	return outwardConnectionsOffByEnvironment() || outwardConnectionsTurnedOff.Load()
}

// outwardDestinationRefused says why the server may not reach a host now,
// or nil: always nil while outside connections are on; off, nil only for
// this computer and its network, a name by every address it resolves to
// here.
func outwardDestinationRefused(ctx context.Context, host string) error {
	if !outwardConnectionsOff() {
		return nil
	}
	name := hostName(host)
	refused := newOutwardRefusal(name)
	if name == "" {
		return refused
	}
	if placeOfHost(name) != placeAnywhere {
		return nil
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return refused
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", name)
	if err != nil || len(addresses) == 0 {
		return refused
	}
	for _, address := range addresses {
		if placeOfAddress(address) == placeAnywhere {
			return refused
		}
	}
	return nil
}

// outwardURLRefused is outwardDestinationRefused for an address's host; one
// that can't be read is refused while off.
func outwardURLRefused(address string) error {
	if !outwardConnectionsOff() {
		return nil
	}
	parsed, err := url.Parse(strings.NewReplacer("{z}", "0", "{x}", "0", "{y}", "0", "{s}", "a").Replace(address))
	if err != nil || parsed.Host == "" {
		return errOutwardConnectionsOff
	}
	return outwardDestinationRefused(context.Background(), parsed.Host)
}

// outwardDial is a dialer that passes the boundary first, for a connection
// that isn't an HTTP request.
func outwardDial(dial func(ctx context.Context, network, address string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			host = address
		}
		if err := outwardDestinationRefused(ctx, host); err != nil {
			return nil, err
		}
		return dial(ctx, network, address)
	}
}

func loadOutwardConnectionsSetting(app core.App) (enabled bool, revision int, err error) {
	row := struct {
		Enabled  bool `db:"outward_connections_enabled"`
		Revision int  `db:"revision"`
	}{}
	err = app.DB().NewQuery(`SELECT [[outward_connections_enabled]], [[revision]] FROM {{leafen_server_settings}} WHERE [[id]] = 'default'`).One(&row)
	return row.Enabled, row.Revision, err
}

// registerOutwardConnections reads the administrator's line as the server
// starts and serves it.
func registerOutwardConnections(event *core.ServeEvent) {
	enabled, _, err := loadOutwardConnectionsSetting(event.App)
	if err != nil {
		// Unread, they stay as the environment says until the line is saved.
		event.App.Logger().Warn("outside connections: couldn't read the administrator's setting", "error", err)
	} else {
		outwardConnectionsTurnedOff.Store(!enabled)
	}
	if outwardConnectionsOff() {
		event.App.Logger().Info("Outside connections are off: the server reaches nothing past this computer and its network.")
	}
	event.Router.GET(apiRoot+"/admin/outward-connections", readOutwardConnections)
	event.Router.PUT(apiRoot+"/admin/outward-connections", saveOutwardConnections)
}

func projectOutwardConnections(enabled bool) administratorOutwardConnections {
	return administratorOutwardConnections{Enabled: enabled, EnvironmentDisabled: outwardConnectionsOffByEnvironment()}
}

func readOutwardConnections(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	enabled, _, err := loadOutwardConnectionsSetting(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the outside connections setting.", err)
	}
	return event.JSON(http.StatusOK, projectOutwardConnections(enabled))
}

// saveOutwardConnections turns the server's outside connections on or off,
// at once, kept in the server audit log.
func saveOutwardConnections(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	input := administratorOutwardConnectionsInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Check the outside connections setting: enabled, true or false.")
	}
	current, revision, err := loadOutwardConnectionsSetting(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the outside connections setting.", err)
	}
	if input.Enabled != current {
		actor := ""
		if event.Auth != nil {
			actor = event.Auth.Id
		}
		err = event.App.RunInTransaction(func(tx core.App) error {
			at := time.Now().UnixMilli()
			if _, err := tx.DB().NewQuery(`UPDATE {{leafen_server_settings}} SET [[outward_connections_enabled]] = {:enabled},
				[[revision]] = [[revision]] + 1, [[updated_at]] = {:at} WHERE [[id]] = 'default'`).
				Bind(dbx.Params{"enabled": input.Enabled, "at": at}).Execute(); err != nil {
				return err
			}
			_, err := tx.DB().Insert("leafen_server_settings_audit_events", dbx.Params{
				"id": core.GenerateDefaultRandomId(), "actor_id": actor, "revision": revision + 1, "field": "outward_connections",
				"from_value": strconv.FormatBool(current), "to_value": strconv.FormatBool(input.Enabled), "details": serverAuditThrough(tx), "created_at": at,
			}).Execute()
			return err
		})
		if err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorSettingsSaveFailed, "Couldn't save the outside connections setting.", err)
		}
		keptOwnAuditLine(event)
	} else {
		administratorRequestChangedNothing(event)
	}
	outwardConnectionsTurnedOff.Store(!input.Enabled)
	if !input.Enabled {
		cutOutwardConnections(event.Request.Context())
	}
	if input.Enabled && !current {
		// Back on, the lists are asked for again at once.
		notifyReleaseManifestRunner(event.App)
	}
	return event.JSON(http.StatusOK, projectOutwardConnections(input.Enabled))
}

// cutOutwardConnections ends what installed apps have open to where the server
// goes no more, their sockets and their calls on the way: what is in its
// network goes on.
func cutOutwardConnections(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	outbound.Cut(func(open outbound.Underway) bool { return outwardDestinationRefused(ctx, open.Host) != nil })
}

// ensureNativeOutwardConnectionsSchema adds the administrator's line, on as
// before for every server.
func ensureNativeOutwardConnectionsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_server_settings}}
		ADD COLUMN [[outward_connections_enabled]] INTEGER NOT NULL DEFAULT 1 CHECK ([[outward_connections_enabled]] IN (0, 1))`).Execute(); err != nil {
		return err
	}
	return validateNativeOutwardConnectionsSchema(app)
}

func validateNativeOutwardConnectionsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_server_settings')
		WHERE [[name]] = 'outward_connections_enabled' AND [[notnull]] = 1 AND [[dflt_value]] = '1'`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
