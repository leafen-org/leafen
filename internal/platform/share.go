package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What of the apps' goes to other Leafens by a link (internal/bringin): an app
// itself (share_apps.go, share_install.go), and what someone set up in one, a
// form or a board's columns, as the app gives it (share_setups.go). Each
// function here finds whose the part is by its kind; the server does the rest.

// shareSince is the first Leafen that knows these kinds.
const shareSince = "1.0.2"

// shared is a kind of part and what the platform does with one.
type shared struct {
	offer  func(ctx context.Context, by account.Identity, id string, shapeOnly bool) (bringin.Offer, error)
	stands func(ctx context.Context, by account.Identity, id string) (bringin.Standing, error)
	pack   func(ctx context.Context, packing bringin.Packing) (bringin.Packed, error)
	look   func(ctx context.Context, looking bringin.Looking) (bringin.Contents, error)
	bring  func(ctx context.Context, bringing bringin.Bringing) (bringin.Turn, error)
	undo   func(ctx context.Context, by, id string, brought bringin.Brought) (bringin.Turn, error)
}

func (service *Service) sharedKind(kind string) (shared, error) {
	switch kind {
	case bringin.KindApp:
		return shared{service.offerApp, service.appStands, service.packApp, service.lookAtApp, service.bringApp, service.undoApp}, nil
	case bringin.KindSetup:
		return shared{service.offerSetup, service.setupStands, service.packSetup, service.lookAtSetup, service.bringSetup, service.undoSetup}, nil
	}
	return shared{}, errors.New("the app platform has no parts of the kind " + kind)
}

// BringIn is what of the apps' goes to other Leafens by a link, and how what
// comes from one is brought in. An app is installed by the administrator, who
// opens what it asks for, so nothing of it comes in shut; a setup comes in
// while its app reaches nothing outside, and what it brings of addresses the
// app could send to is shut (share_setups_held.go).
func (service *Service) BringIn() bringin.Service {
	return bringin.Service{
		Kinds: []bringin.Kind{{ID: bringin.KindApp, Version: 1, Administrator: true, Follows: true}, {ID: bringin.KindSetup, Version: 1}},
		Offer: func(ctx context.Context, by account.Identity, thing bringin.Thing, shapeOnly, public bool) (bringin.Offer, error) {
			kind, err := service.sharedKind(thing.Kind)
			if err == nil && public {
				err = shareRefused("not_public", meant.ShareAppNeverPublic)
			}
			if err != nil {
				return bringin.Offer{}, err
			}
			return kind.offer(ctx, by, thing.ID, shapeOnly)
		},
		Stands: func(ctx context.Context, by account.Identity, thing bringin.Thing) (bringin.Standing, error) {
			kind, err := service.sharedKind(thing.Kind)
			if err != nil {
				return bringin.Standing{}, err
			}
			return kind.stands(ctx, by, thing.ID)
		},
		Pack: func(ctx context.Context, packing bringin.Packing) (bringin.Packed, error) {
			kind, err := service.sharedKind(packing.Thing.Kind)
			if err == nil && packing.Public {
				err = shareRefused("not_public", meant.ShareAppNeverPublic)
			}
			if err != nil {
				return bringin.Packed{}, err
			}
			return kind.pack(ctx, packing)
		},
		Places: func(context.Context, account.Identity, string, string) ([]bringin.Place, error) { return nil, nil },
		Look: func(ctx context.Context, looking bringin.Looking) (bringin.Contents, error) {
			kind, err := service.sharedKind(looking.Part.Kind)
			if err != nil {
				return bringin.Contents{}, err
			}
			return kind.look(ctx, looking)
		},
		Bring: func(ctx context.Context, bringing bringin.Bringing) (bringin.Turn, error) {
			kind, err := service.sharedKind(bringing.Part.Kind)
			if err != nil {
				return bringin.Turn{}, err
			}
			return kind.bring(ctx, bringing)
		},
		Held: service.setupHeld, Came: service.cameByLink,
		Open: func(ctx context.Context, by account.Identity, id string, brought bringin.Brought, held []string) error {
			return service.turnHeld(ctx, by, id, brought, held, true)
		},
		Close: func(ctx context.Context, by account.Identity, id string, brought bringin.Brought, held []string) error {
			if brought.Kind == bringin.KindApp {
				return service.stopBrought(ctx, by, brought)
			}
			return service.turnHeld(ctx, by, id, brought, held, false)
		},
		Undo: func(ctx context.Context, by, id string, brought bringin.Brought, _ json.RawMessage) (bringin.Turn, error) {
			kind, err := service.sharedKind(brought.Kind)
			if err != nil {
				return bringin.Turn{}, err
			}
			return kind.undo(ctx, by, id, brought)
		},
	}
}

func shareRefused(code string, why meant.Line) error {
	return &bringin.Refusal{Code: code, Why: why}
}

// partBytes are a part's bytes, up to most: one that is more isn't this kind's.
func partBytes(open func() (bringin.Opened, error), most int64) ([]byte, error) {
	opened, err := open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = opened.Close() }()
	if opened.Size() > most {
		return nil, errPartTooLarge
	}
	return io.ReadAll(io.NewSectionReader(opened, 0, opened.Size()))
}

var errPartTooLarge = errors.New("it is larger than a part of this kind may be")

// installedByID is an installed app by its manifest's id.
func (service *Service) installedByID(id string) (*installed, bool) {
	for _, app := range service.installedApps() {
		if app.manifest.ID == id {
			return app, true
		}
	}
	return nil, false
}

// sharedSlug is the installed app a thing's ID begins with, and what follows it.
func (service *Service) sharedSlug(id string) (app *installed, rest string, held bool) {
	slug, rest, _ := strings.Cut(id, "/")
	app, held = service.app(slug)
	return app, rest, held
}

// needsAtLeast is the oldest Leafen that brings a part in: the one that first
// knew its kind, or the app's own where that is later.
func (service *Service) needsAtLeast(app Manifest) string {
	if later := service.checks.VersionChange; app.MinLeafen != "" && later != nil && later(shareSince, app.MinLeafen) == "update" {
		return app.MinLeafen
	}
	return shareSince
}
