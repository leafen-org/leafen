package platform

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// What a run may do now. One goes on for up to an hour, and meanwhile the
// administrator closes a part of its app, gives an address anew, stops the app
// or takes it back from the run's person. So a run isn't held to its app as it
// was when it began: whatever it asks of Leafen, it asks as its app stands then
// (openTo), and what it has open outside — a call on its way, a socket — goes
// on only while it could be begun as well now (outNow, socketNow). Every
// function of a run's is made for each call of it from what openTo says, so
// none needs to ask it: it finds in the manifest it is given what is open, as a
// run that begins now would.
//
// What is closed so ends as the administrator is answered: what asks after it
// is refused, and what was on its way is cut (cutShut).

// foundApp is a run's app as it was last found to stand.
type foundApp struct {
	mu sync.Mutex
	// now is the app as installed when that was, and is what the run has of it.
	now, is *installed
}

// goneApp says of a run's app that it isn't installed any more.
const goneApp = "gone"

// openTo is a run as it may go on now.
func (service *Service) openTo(run performance) performance {
	now, held := service.app(run.app.manifest.Slug)
	switch {
	case now == run.app:
		return run
	case !held || now.manifest.ID != run.app.manifest.ID:
		now = nil
	}
	if run.found == nil {
		run.app = run.app.openAs(now)
		return run
	}
	run.found.mu.Lock()
	defer run.found.mu.Unlock()
	if run.found.is == nil || run.found.now != now {
		run.found.now, run.found.is = now, run.app.openAs(now)
	}
	run.app = run.found.is
	return run
}

// openAs is an app as a run has it that began with it so, now that it stands as
// now says, nil for one that isn't installed any more: the run's own version,
// with the data it began with, as wide as the app is opened. Another version
// installed meanwhile opens nothing to it: it has what its own version asks, as
// far as that is still open. Of an app stopped or gone it has a moment to leave
// in the app's data what it holds, and no way out of Leafen.
func (app *installed) openAs(now *installed) *installed {
	is := *app
	switch {
	case now == nil:
		is.paused = goneApp
	default:
		is.audience, is.paused, is.opened, is.manifest = now.audience, now.paused, now.opened, now.manifest
		if now.digest != app.digest {
			is.manifest = now.opened.letsBefore(app.whole)
		}
	}
	if !is.runs() {
		is.manifest.Network = nil
	}
	return &is
}

// letsBefore is lets for a run that goes on as another version than the one
// opened: of what is open no more than its own asks, thing by thing. One that
// is open otherwise than its own asks it, neither of them wider, isn't its.
func (is opened) letsBefore(manifest Manifest) Manifest {
	return is.letsAs(manifest, func(kept, asked any) bool { return asksWithin(wordless(kept), wordless(asked)) })
}

// losesOut says that what goes on as this version, once another is installed
// over it, reaches less outside than it did.
func (app *installed) losesOut(now *installed) bool {
	reached := func(manifest Manifest) any {
		network := partOf(manifest.Network)
		// Its screen's alone.
		network.Direct, network.Outside = nil, outsidePages{}
		return asksOf(Manifest{Network: &network})["network"]
	}
	return !asksWithin(reached(app.manifest), reached(app.openAs(now).manifest))
}

// hostMaker makes one of a run's functions, for the run as it stands.
type hostMaker func(run performance) appengine.HostFunc

// madeNow are a run's functions, each made for the run as it stands when it is asked.
func (service *Service) madeNow(run performance, made map[string]hostMaker) map[string]appengine.HostFunc {
	hosts := make(map[string]appengine.HostFunc, len(made))
	for name, of := range made {
		hosts[name] = func(ctx context.Context, payload []byte) ([]byte, error) {
			return of(service.openTo(run))(ctx, payload)
		}
	}
	return hosts
}

// outShut is why nothing a run has on its way out goes on, whichever way it
// goes, nil while it may: every app's ways out are shut, or its person's part in
// it is over (personOut).
func (service *Service) outShut(ctx context.Context, run performance) error {
	if service.outsideClosed(ctx) {
		return errOutsideClosed
	}
	return service.personOut(ctx, run)
}

// hookNow is why a call to a webhook goes out no more, nil while it may (outbound.Call.Closed).
func (service *Service) hookNow(ctx context.Context, run performance) func(outbound.Way) error {
	ctx = context.WithoutCancel(ctx)
	return func(outbound.Way) error {
		now := service.openTo(run)
		if err := service.outShut(ctx, now); err != nil {
			return err
		}
		return now.app.keptShut(hooksDoor)
	}
}

// outNow is why a call goes out no more by the way it goes, nil while it may
// (outbound.Call.Closed): by an entry, which is still among those the run
// reaches, at the address the administrator gives now; or as the web is read.
func (reach *reachOut) outNow(ctx context.Context) func(outbound.Way) error {
	ctx = context.WithoutCancel(ctx)
	return func(way outbound.Way) error {
		service, now := reach.service, reach.service.openTo(reach.run)
		if err := service.outShut(ctx, now); err != nil || way.To == nil && way.Entry == nil {
			return err
		}
		if way.To != nil {
			if err := service.broughtShut(ctx, now.app.manifest.ID, sentToURL(way.To)); err != nil {
				return err
			}
		}
		network := partOf(now.app.manifest.Network)
		if way.Entry == nil {
			switch {
			case network.Web && (network.WebHTTP || !strings.EqualFold(way.To.Scheme, "http")):
				return nil
			case network.Web:
				return now.app.keptShut("network.webHttp")
			}
			return now.app.keptShut("network.web")
		}
		if no := now.app.keptShut("network.relay"); no != nil {
			return no
		}
		settings, err := service.settingValues(ctx, now.app.manifest.ID)
		if err != nil {
			return saysNo(reasonFailed, "%v: the app's addresses couldn't be read", errRelayFailed)
		}
		if list, number, line := strings.Cut(way.Entry.Setting, listAt); line {
			_, entry, _, no := (&reachOut{service: service, run: now, settings: settings}).atLine("{{setting:" + list + listAt + number + "}}")
			if no == nil && (entry.URL != way.Entry.URL || slices.ContainsFunc(way.Entry.May, func(may string) bool { return !slices.Contains(entry.May, may) })) {
				no = errAddressShut
			}
			return no
		}
		if !slices.ContainsFunc(now.app.manifest.relayedAt(now.reached(network.Relay), settings), func(entry outbound.Entry) bool {
			return entry.URL == way.Entry.URL && (entry.PrivateNetwork || !way.Entry.PrivateNetwork)
		}) {
			return errAddressShut
		}
		return nil
	}
}

// errAddressShut is the no of an address that was the app's to reach as a call
// there, or a socket, began.
var errAddressShut = saysNo(reasonNotApproved, "The address isn't the app's to reach any more.")

// socketNow is why a socket may be open no more, nil while it may
// (outbound.Sockets.Stands): its address isn't the app's to open now, or a
// credential it carries isn't as it was when the socket took it.
func (service *Service) socketNow(ctx context.Context, run performance) func(outbound.SocketEntry, string) func() error {
	ctx = context.WithoutCancel(ctx)
	named := func(err error) error {
		if no := (*hostNo)(nil); errors.As(err, &no) {
			return outbound.NamedBy(no.Reason, no.Cause, no)
		}
		return err
	}
	return func(to outbound.SocketEntry, credential string) func() error {
		if credential != "" {
			was := service.credentialMark(ctx, service.openTo(run), credential)
			return func() error {
				if service.credentialMark(ctx, service.openTo(run), credential) != was {
					return outbound.Named(reasonNotApproved, errors.New("the account the socket goes by was revoked or changed"))
				}
				return nil
			}
		}
		return func() error {
			now := service.openTo(run)
			if err := service.outShut(ctx, now); err != nil {
				return named(err)
			}
			if no := now.app.keptShut("network.sockets"); no != nil {
				return named(no)
			}
			if !slices.ContainsFunc(service.socketEntries(ctx, now.app), func(entry outbound.SocketEntry) bool {
				return !entry.Unset && entry.Host == to.Host && entry.Port == to.Port && entry.TLS == to.TLS && (entry.PrivateNetwork || !to.PrivateNetwork)
			}) {
				return named(errAddressShut)
			}
			return nil
		}
	}
}

// credentialMark tells a credential as a run may carry it now from the same one
// given anew: what is kept of it, sealed; "" for one it may carry no more.
func (service *Service) credentialMark(ctx context.Context, run performance, named string) string {
	credential, declared := run.app.manifest.credentialNamed(named)
	whose := run.person.UserID
	if credential.Owner == ownerApp {
		whose = noOne
	} else if on, err := service.credentialsOn(ctx, run.app.manifest.ID); err != nil || !on || whose == "" {
		return ""
	}
	sealed := ""
	// dropped read: unread, it is one that may be carried no more
	_ = service.records().QueryRowContext(ctx, `SELECT sealed FROM person_credentials WHERE app_id = ? AND user_id = ? AND key = ?`,
		run.app.manifest.ID, whose, credential.named()).Scan(&sealed)
	if !declared {
		return ""
	}
	return sealed
}

// cutShut ends what the runs of an app, "" for every app, have open outside or
// on its way there that they may begin no more.
func cutShut(appID string) {
	outbound.Cut(func(open outbound.Underway) bool {
		return (open.Owner == outsideOwner(appID) || appID == "" && strings.HasPrefix(open.Owner, ownPrefix)) && open.Shut() != nil
	})
}
