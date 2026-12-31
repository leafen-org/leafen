package servicelinks

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/account"
)

// Set is a server's providers and what it tells them: the addresses that are
// its own, whether an agent's connection is asked about what it does, and
// what an app may do in each service as its person.
// The server keeps one (Server); a service's own tests may make another.
type Set struct {
	mu        sync.RWMutex
	providers []Provider
	origins   func(ctx context.Context) []string
	asks      func(ctx context.Context, identity account.Identity) (bool, error)
	apps      func(ctx context.Context, identity account.Identity, service string) (account.AppMay, error)
	// hearers are told every request for access a holding service tells (requests.go).
	hearers []hearer
	// answerers are told every answer to one.
	answerers []answerer
	// on says whether a service is on at this start (UseOn).
	on func(service string) bool
}

var server = &Set{}

// Server is the server's set: the program's entry and the documents
// register their providers in it as the server starts, and a service that
// shows links reads them through it.
func Server() *Set { return server }

// Register adds a holding service's provider. One without a name or any of
// its four ways, or a second one by the same name, is refused, as a service
// mounted twice is.
func (set *Set) Register(provider Provider) {
	if provider.Service == "" || provider.Claims == nil || provider.Cards == nil || provider.Reach == nil || provider.Share == nil {
		panic(fmt.Sprintf("leafen: the links of %q need a name, Claims, Cards, Reach and Share", provider.Service))
	}
	set.mu.Lock()
	defer set.mu.Unlock()
	if slices.ContainsFunc(set.providers, func(each Provider) bool { return each.Service == provider.Service }) {
		panic(fmt.Sprintf("leafen: the links of %q are registered twice", provider.Service))
	}
	set.providers = append(set.providers, provider)
}

// UseOn tells the set which services are on at this start: one its
// administrator turned off has no links — they read as no service's, as on a
// server without it — and hears no requests, though its provider stays
// registered for a start that turns it on again.
func (set *Set) UseOn(on func(service string) bool) {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.on = on
}

// UseOrigins tells the set the addresses the server answers at, as the
// links people copy name it — its public address, its tunnel's —, each a
// scheme and a host with no path: a link at another origin is none of the
// server's, however its path reads. Until it is told, only links written as
// a path from the server's root are its own, and those at the address the
// request that asks came in at (CameAt).
func (set *Set) UseOrigins(origins func(ctx context.Context) []string) {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.origins = origins
}

// cameAtKey carries the address a request came in at.
type cameAtKey struct{}

// CameAt has what is done with ctx read links as the request it is done for
// does: one at the address that request came in at — a scheme and a host — is
// the server's own too, whether or not the server was told of the address
// (UseOrigins). It holds for that request alone: whoever has the server open
// there is led back to it by such a link, which says nothing of where it leads
// anyone else.
func CameAt(ctx context.Context, origin string) context.Context {
	if origin == "" {
		return ctx
	}
	return context.WithValue(ctx, cameAtKey{}, origin)
}

// CarryCameAt has what goes on after a request, with a context of its own, read
// links as the request did.
func CarryCameAt(ctx, request context.Context) context.Context {
	origin, _ := request.Value(cameAtKey{}).(string)
	return CameAt(ctx, origin)
}

// Here is an address as a path of the server's, when it is one of the server's
// own: written from its root, or at an address it answers at.
func (set *Set) Here(ctx context.Context, address string) (path string, ours bool) {
	_, here := set.read(ctx)
	return here(address)
}

// UseAsking tells the set whether the server asks an agent's person about
// what the agent's connection does (Share.Yes): false for a connection its
// person set to act unasked.
func (set *Set) UseAsking(asks func(ctx context.Context, identity account.Identity) (bool, error)) {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.asks = asks
}

// UseAppAccess tells the set what an installed app acting as its person
// (account.Identity.App) may do in a service, by the service's name: what
// the person let it do there (account.AppAccess), "" for nothing. Through a
// link an app reads a service's things only where it may read there and
// shares them only where it may change there, as the server holds its own
// requests to that service; until the set is told, it does neither.
func (set *Set) UseAppAccess(apps func(ctx context.Context, identity account.Identity, service string) (account.AppMay, error)) {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.apps = apps
}

// appMay says whether an identity may do as much in a service as a link
// asks: a person and an agent's key always — the service judges them as
// their own requests —, an app where its person let it (UseAppAccess).
func (set *Set) appMay(ctx context.Context, identity account.Identity, service string, wanted account.AppMay) (bool, error) {
	if identity.App.ID == "" {
		return true, nil
	}
	set.mu.RLock()
	apps := set.apps
	set.mu.RUnlock()
	if apps == nil {
		return false, nil
	}
	held, err := apps(ctx, identity, service)
	if err != nil {
		return false, err
	}
	return account.AppAccess{service: held}.Covers(account.AppAccess{service: wanted}), nil
}

// appRefusal is the refusal of an app its person didn't let do as much in a
// service as a link asks.
func appRefusal(service string, wanted account.AppMay) Refusal {
	if wanted == account.AppChanges {
		return Refusal{Reason: NotPermitted, Message: "The person hasn't let this app change what is in " + service + "."}
	}
	return Refusal{Reason: NotPermitted, Message: "The person hasn't let this app use " + service + "."}
}

// Cards is what links show the viewer — the request that asks, a person's,
// their agent's or an app's acting as them: a card for each of the
// addresses that names a thing of one of the server's services, in their
// order, each address once — links to elsewhere have none. A card for one
// who can't open the thing says no more of it than that, and whether it is
// gone where its service tells them (Card); an app its person didn't let use
// a service can open none of that service's things, and the service isn't
// asked.
func (set *Set) Cards(ctx context.Context, viewer account.Identity, addresses []string) ([]Card, error) {
	providers, here := set.read(ctx)
	type asked struct {
		at      int
		address string
	}
	groups := make([][]asked, len(providers))
	paths := make([][]string, len(providers))
	seen := map[string]bool{}
	for at, address := range addresses {
		if seen[address] {
			continue
		}
		seen[address] = true
		path, ours := here(address)
		if !ours {
			continue
		}
		if which := claimant(providers, path); which >= 0 {
			groups[which] = append(groups[which], asked{at, address})
			paths[which] = append(paths[which], path)
		}
	}
	found := make([]*Card, len(addresses))
	for which, group := range groups {
		if len(group) == 0 {
			continue
		}
		may, err := set.appMay(ctx, viewer, providers[which].Service, account.AppReads)
		if err != nil {
			return nil, err
		}
		cards := make([]Card, len(group))
		if may {
			if cards, err = providerCards(ctx, providers[which], viewer, paths[which]); err != nil {
				return nil, err
			}
		}
		for each, card := range cards {
			card.Address, card.Service = group[each].address, providers[which].Service
			if !card.CanOpen {
				card = Card{Address: card.Address, Service: card.Service, Gone: card.Gone}
			}
			found[group[each].at] = &card
		}
	}
	cards := []Card{}
	for _, card := range found {
		if card != nil {
			cards = append(cards, *card)
		}
	}
	return cards, nil
}

// Reach is those of the people, by their account IDs and in their order,
// who can't open what an address names; ours is false for an address that
// names no thing of the server's services. Who can or can't open a thing is
// a fact of it, so it is told only to one who asks who can open it
// themselves, as their card of it says (Cards — the request's own identity,
// judged by the holding service): anyone else, an app its person didn't let
// use that service among them, is refused (NotPermitted), and the service
// isn't asked about the people. With no one to ask about, nothing is told
// and its service isn't asked.
func (set *Set) Reach(ctx context.Context, asker account.Identity, address string, people []string) (cant []string, ours bool, err error) {
	provider, path, ours := set.provider(ctx, address)
	if !ours {
		return nil, false, nil
	}
	if len(people) == 0 {
		return []string{}, true, nil
	}
	if _, err := set.tells(ctx, asker, provider, path); err != nil {
		return nil, true, err
	}
	cant, err = provider.Reach(ctx, asker, path, people)
	return cant, true, err
}

// Guests is those of the people, by their account IDs and in their order, who
// can't open what an address names and would hold it as guests of its
// organization, once given access to it (Provider.Guests): told to whoever may
// give it, and none to someone who only opens it, whom it isn't theirs to know.
func (set *Set) Guests(ctx context.Context, asker account.Identity, address string, people []string) ([]string, error) {
	provider, path, ours := set.provider(ctx, address)
	if !ours || provider.Guests == nil || len(people) == 0 {
		return []string{}, nil
	}
	if own, err := set.tells(ctx, asker, provider, path); err != nil {
		return nil, err
	} else if !own.CanShare {
		return []string{}, nil
	}
	return provider.Guests(ctx, asker, path, people)
}

// tells is the asker's own card of what a path names, where they may be told
// who can open it: they can themselves, as it says.
func (set *Set) tells(ctx context.Context, asker account.Identity, provider Provider, path string) (Card, error) {
	if may, err := set.appMay(ctx, asker, provider.Service, account.AppReads); err != nil {
		return Card{}, err
	} else if !may {
		return Card{}, appRefusal(provider.Service, account.AppReads)
	}
	own, err := providerCards(ctx, provider, asker, []string{path})
	if err != nil {
		return Card{}, err
	}
	if !own[0].CanOpen {
		return Card{}, Refusal{Reason: NotPermitted, Message: "Who can't open it is told only to someone who can open it."}
	}
	return own[0], nil
}

// providerCards is a provider's cards of its paths for the viewer, a card for
// each in their order.
func providerCards(ctx context.Context, provider Provider, viewer account.Identity, paths []string) ([]Card, error) {
	cards, err := provider.Cards(ctx, viewer, paths)
	if err != nil {
		return nil, err
	}
	if len(cards) != len(paths) {
		return nil, fmt.Errorf("leafen: the links of %q gave %d cards for %d addresses", provider.Service, len(cards), len(paths))
	}
	return cards, nil
}

// Share has its actor give people access to what its address names, by the
// holding service's rules (Provider.Share); ours is false for an address
// that names no thing of the server's services. A role other than Reader,
// Commenter and Writer is refused, as is a share with no actor and one by an
// app its person didn't let change what is in that service.
func (set *Set) Share(ctx context.Context, share Share) (shared Shared, ours bool, err error) {
	provider, path, ours := set.provider(ctx, share.Address)
	if !ours {
		return Shared{}, false, nil
	}
	if share.Role.Rank() == 0 {
		return Shared{}, true, Refusal{Reason: NotPermitted, Message: "A link is shared as reader, commenter or writer."}
	}
	if share.Actor.UserID == "" {
		return Shared{}, true, Refusal{Reason: NotPermitted, Message: "A link is shared by the person who put it there."}
	}
	if may, err := set.appMay(ctx, share.Actor, provider.Service, account.AppChanges); err != nil {
		return Shared{}, true, err
	} else if !may {
		return Shared{}, true, appRefusal(provider.Service, account.AppChanges)
	}
	share.Address = path
	share.unasked = false
	set.mu.RLock()
	asks := set.asks
	set.mu.RUnlock()
	if share.Said == "" && share.Actor.Key() && share.Actor.App.ID == "" && asks != nil {
		asked, err := asks(ctx, share.Actor)
		if err != nil {
			return Shared{}, true, err
		}
		share.unasked = !asked
	}
	shared, err = provider.Share(ctx, share)
	if shared.Refused == nil {
		shared.Refused = map[string]Refusal{}
	}
	return shared, true, err
}

// provider is the provider whose thing an address names, and the address as
// a path of the server's.
func (set *Set) provider(ctx context.Context, address string) (Provider, string, bool) {
	providers, here := set.read(ctx)
	path, ours := here(address)
	if !ours {
		return Provider{}, "", false
	}
	if which := claimant(providers, path); which >= 0 {
		return providers[which], path, true
	}
	return Provider{}, "", false
}

// read is the providers registered, and the way an address is read as a
// path of the server's — its origins read once, only when an address names
// an origin.
func (set *Set) read(ctx context.Context) ([]Provider, func(string) (string, bool)) {
	set.mu.RLock()
	providers, origins, on := slices.Clone(set.providers), set.origins, set.on
	set.mu.RUnlock()
	if on != nil {
		providers = slices.DeleteFunc(providers, func(provider Provider) bool { return !on(provider.Service) })
	}
	var known []string
	read := false
	return providers, func(address string) (string, bool) {
		return localPath(address, func() []string {
			if !read {
				if origins != nil {
					known = origins(ctx)
				}
				if at, _ := ctx.Value(cameAtKey{}).(string); at != "" {
					known = append(slices.Clone(known), at)
				}
				read = true
			}
			return known
		})
	}
}

// claimant is the index of the provider claiming a path, -1 for none.
func claimant(providers []Provider, path string) int {
	return slices.IndexFunc(providers, func(provider Provider) bool { return provider.Claims(path) })
}

// localPath is an address as a path of the server's — its path, query and
// anchor as written — when it is one: a path from the root, or an http or
// https address at one of the server's origins, with no name or password
// in it.
func localPath(address string, origins func() []string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.User != nil || parsed.Opaque != "" {
		return "", false
	}
	switch {
	case parsed.Scheme == "" && parsed.Host == "":
		if !strings.HasPrefix(parsed.Path, "/") || strings.HasPrefix(parsed.Path, "//") {
			return "", false
		}
	case parsed.Scheme == "http" || parsed.Scheme == "https":
		origin := originOf(parsed.Scheme, parsed.Host)
		if !slices.ContainsFunc(origins(), func(known string) bool {
			at, err := url.Parse(strings.TrimSpace(known))
			return err == nil && at.Host != "" && originOf(at.Scheme, at.Host) == origin
		}) {
			return "", false
		}
	default:
		return "", false
	}
	path := parsed.EscapedPath()
	if path == "" {
		path = "/"
	}
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	return path, true
}

// originOf is a scheme and host as one origin, in lower case, without the
// scheme's own port.
func originOf(scheme, host string) string {
	scheme, host = strings.ToLower(scheme), strings.ToLower(host)
	if scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	} else if scheme == "http" {
		host = strings.TrimSuffix(host, ":80")
	}
	return scheme + "://" + host
}
