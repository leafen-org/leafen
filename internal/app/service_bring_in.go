package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// What goes from one Leafen to another by a link is one promise every
// service fills (bringin.Service, Service.BringIn) — the pages too, which
// are no Service: theirs is pagesBringIn. Whatever makes a link's file,
// looks a file through, brings its parts in, opens what came in shut or
// undoes it finds who has a kind here (bringInOf), and knows nothing of what
// a kind is.

// errBringInNotReady is what a part of the promise not written yet answers.
var errBringInNotReady = errors.New(errorCodeBringInNotReady)

// pagesBringIn is the pages' own. Each file that does one of these sets it
// as the program starts (init): pages_bring_in_offer.go, pages_bring_in_stands.go
// and pages_bring_in_pack.go what goes out, pages_bring_in_places.go,
// pages_bring_in_look.go and pages_bring_in_bring.go what comes in, and
// held_things_open.go what came in shut, opened and shut again.
var pagesBringIn = bringin.Service{
	Kinds: []bringin.Kind{
		{ID: bringin.KindPage, Version: 1, Placed: true, Follows: true},
		{ID: bringin.KindWorkspace, Version: 1, Follows: true},
	},
	Offer: func(context.Context, account.Identity, bringin.Thing, bool, bool) (bringin.Offer, error) {
		return bringin.Offer{}, errBringInNotReady
	},
	Stands: func(context.Context, account.Identity, bringin.Thing) (bringin.Standing, error) {
		return bringin.Standing{}, errBringInNotReady
	},
	Pack: func(context.Context, bringin.Packing) (bringin.Packed, error) {
		return bringin.Packed{}, errBringInNotReady
	},
	Places: func(context.Context, account.Identity, string, string) ([]bringin.Place, error) {
		return nil, errBringInNotReady
	},
	Look: func(context.Context, bringin.Looking) (bringin.Contents, error) {
		return bringin.Contents{}, errBringInNotReady
	},
	Bring: func(context.Context, bringin.Bringing) (bringin.Turn, error) {
		return bringin.Turn{}, errBringInNotReady
	},
	Held: func(context.Context, account.Identity, string, bringin.Brought) ([]bringin.Held, error) {
		return nil, errBringInNotReady
	},
	Open: func(context.Context, account.Identity, string, bringin.Brought, []string) error {
		return errBringInNotReady
	},
	Close: func(context.Context, account.Identity, string, bringin.Brought, []string) error {
		return errBringInNotReady
	},
	Undo: func(context.Context, string, string, bringin.Brought, json.RawMessage) (bringin.Turn, error) {
		return bringin.Turn{}, errBringInNotReady
	},
	Came: func(context.Context, account.Identity, []bringin.PartIn, bringin.Asked) ([]bringin.Came, error) {
		return nil, errBringInNotReady
	},
}

// bringInFiller is who has a kind.
type bringInFiller struct {
	bringin.Service
	// Kind is the kind asked for, at the version this server has it.
	Kind bringin.Kind
	// Name is the service's, "" for the pages.
	Name string
	// On says it is on now; a part of one that is off waits for its
	// administrator to turn it on (bringin.Need).
	On bool
}

// reads says whether it brings in a part of its kind at a version.
func (filler bringInFiller) reads(version int) bool {
	return version == filler.Kind.Version || slices.Contains(filler.Kind.Reads, version)
}

// bringInOf finds who has a kind, among the pages and every service the
// program mounted, on or off. No one has a kind only a later Leafen knows.
func bringInOf(kind string) (bringInFiller, bool) {
	if at := bringInKindAt(pagesBringIn, kind); at >= 0 {
		return bringInFiller{Service: looksAsSaid(pagesBringIn), Kind: pagesBringIn.Kinds[at], On: true}, true
	}
	for _, service := range mountedServices {
		if at := bringInKindAt(service.BringIn, kind); at >= 0 {
			return bringInFiller{Service: looksAsSaid(service.BringIn), Kind: service.BringIn.Kinds[at], Name: service.Name, On: ServiceOn(service.Name)}, true
		}
	}
	return bringInFiller{}, false
}

// looksAsSaid has what a part is found to hold said as its About says it: what
// someone chose of it is known again by what they were shown.
func looksAsSaid(service bringin.Service) bringin.Service {
	look := service.Look
	service.Look = func(ctx context.Context, looking bringin.Looking) (bringin.Contents, error) {
		holds, err := look(ctx, looking)
		return holds.Short(), err
	}
	return service
}

func bringInKindAt(service bringin.Service, kind string) int {
	return slices.IndexFunc(service.Kinds, func(one bringin.Kind) bool { return one.ID == kind })
}

// bringInKindPattern is how a kind is written: who has it, and what it is.
var bringInKindPattern = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9-]*$`)

// checkServiceBringIn holds a service to the promise as it is mounted: one
// that names kinds fills all of it, one that names none fills none, and no
// two have the same kind.
func checkServiceBringIn(service Service) {
	filled := bringInFilled(service.BringIn)
	if len(service.BringIn.Kinds) == 0 {
		if len(filled) > 0 {
			panic(fmt.Sprintf("leafen: service %q fills %v of what goes to other Leafens, and names no kind (BringIn.Kinds)", service.Name, filled))
		}
		return
	}
	if missing := bringInMissing(service.BringIn); len(missing) > 0 {
		panic(fmt.Sprintf("leafen: service %q names kinds that go to other Leafens, and lacks %v (BringIn)", service.Name, missing))
	}
	for index, kind := range service.BringIn.Kinds {
		if !bringInKindPattern.MatchString(kind.ID) || kind.Version < 1 {
			panic(fmt.Sprintf("leafen: service %q can't have the kind %q at version %d: a kind is named \"<service>.<what>\", from version 1", service.Name, kind.ID, kind.Version))
		}
		if slices.ContainsFunc(kind.Reads, func(version int) bool { return version < 1 || version >= kind.Version }) {
			panic(fmt.Sprintf("leafen: service %q reads %v of the kind %q: those are versions before its own, %d", service.Name, kind.Reads, kind.ID, kind.Version))
		}
		if _, taken := bringInOf(kind.ID); taken || bringInKindAt(service.BringIn, kind.ID) != index {
			panic(fmt.Sprintf("leafen: service %q has the kind %q, which is had already", service.Name, kind.ID))
		}
	}
}

// bringInParts are what a service with kinds fills, by the field's name.
func bringInParts(service bringin.Service) map[string]bool {
	return map[string]bool{
		"Offer": service.Offer != nil, "Stands": service.Stands != nil, "Pack": service.Pack != nil, "Places": service.Places != nil, "Look": service.Look != nil,
		"Bring": service.Bring != nil, "Held": service.Held != nil, "Open": service.Open != nil, "Close": service.Close != nil, "Undo": service.Undo != nil, "Came": service.Came != nil,
	}
}

func bringInFilled(service bringin.Service) []string { return bringInNamed(service, true) }

func bringInMissing(service bringin.Service) []string { return bringInNamed(service, false) }

func bringInNamed(service bringin.Service, filled bool) []string {
	names := []string{}
	for name, has := range bringInParts(service) {
		if has == filled {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
