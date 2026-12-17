package messenger

import (
	"context"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servicelinks"
)

// A link to a thing of another of the server's services, put in a
// conversation: each person sees its card as that service lets them —
// what it is where they can open it, nothing of it where they can't, that
// it was deleted where it was; a link to the web has none. Whoever put it
// there hears who in the conversation can't open it and gives them access,
// which the holding service gives on a person's own yes and refuses to an
// app no one asked about.
func TestServiceLinks(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	opens := map[string]bool{admin: true}
	var given servicelinks.Share
	set := &servicelinks.Set{}
	set.UseOrigins(func(context.Context) []string { return []string{"https://leafen.test"} })
	set.Register(servicelinks.Provider{
		Service: "pages",
		Claims:  func(path string) bool { return strings.HasPrefix(path, "/p/") },
		Cards: func(_ context.Context, viewer account.Identity, paths []string) ([]servicelinks.Card, error) {
			cards := []servicelinks.Card{}
			for _, path := range paths {
				switch {
				case path == "/p/gone":
					cards = append(cards, servicelinks.Card{Gone: true})
				case opens[viewer.UserID]:
					cards = append(cards, servicelinks.Card{Kind: "page", ID: "p1", CanOpen: true, Role: servicelinks.Writer, CanShare: true, Title: "Plans"})
				default:
					cards = append(cards, servicelinks.Card{})
				}
			}
			return cards, nil
		},
		Reach: func(_ context.Context, _ account.Identity, _ string, people []string) ([]string, error) {
			cant := []string{}
			for _, one := range people {
				if !opens[one] {
					cant = append(cant, one)
				}
			}
			return cant, nil
		},
		Share: func(_ context.Context, share servicelinks.Share) (servicelinks.Shared, error) {
			if !share.Yes() {
				return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.Unasked}
			}
			given = share
			for _, one := range share.People {
				opens[one] = true
			}
			return servicelinks.Shared{Given: share.People}, nil
		},
	})
	set.UseAppAccess(func(context.Context, account.Identity, string) (account.AppMay, error) {
		return account.AppChanges, nil
	})
	service.UseServiceLinks(set)

	channel := channelOf(t, routes, admin, "page-talk")
	memberID := ids[member]
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	const page = "https://leafen.test/p/p1"

	cards := func(who string) []any {
		return ok(t, call(t, routes, who, "links.cards", map[string]string{"links": `["` + page + `","https://example.com/x","https://leafen.test/p/gone"]`}), "links.cards")["cards"].([]any)
	}
	if seen := cards(member); len(seen) != 2 || seen[0].(map[string]any)["can_open"] != false || seen[0].(map[string]any)["title"] != nil ||
		seen[1].(map[string]any)["gone"] != true {
		t.Fatalf("the cards of one who can't open it: %v", seen)
	}
	if seen := cards(admin); seen[0].(map[string]any)["title"] != "Plans" || seen[0].(map[string]any)["can_share"] != true {
		t.Fatalf("the cards of one who can: %v", seen)
	}

	reach := ok(t, call(t, routes, admin, "links.reach", map[string]string{"channel": channel, "link": page}), "links.reach")
	if cant := reach["cant"].([]any); len(cant) != 1 || cant[0] != memberID {
		t.Fatalf("who in the channel can't open it: %v", reach)
	}
	if got := call(t, routes, admin, "links.reach", map[string]string{"channel": channel, "link": "https://example.com/x"}); got["error"] != "link_not_found" {
		t.Fatalf("a link to the web: %v", got)
	}
	if got := call(t, routes, admin, "links.share", map[string]string{"channel": channel, "link": page, "role": "owner"}); got["error"] != "invalid_role" {
		t.Fatalf("a role no service shares by: %v", got)
	}
	if got := call(t, routes, admin+"@app:test.notes", "links.share", map[string]string{"channel": channel, "link": page, "role": "reader"}); got["error"] != "unasked" {
		t.Fatalf("an app's share its person wasn't asked about: %v", got)
	}

	shared := ok(t, call(t, routes, admin, "links.share", map[string]string{"channel": channel, "link": page, "role": "reader"}), "links.share")
	if got := shared["given"].([]any); len(got) != 1 || got[0] != memberID || given.Said != servicelinks.SaidByPerson || given.Role != servicelinks.Reader {
		t.Fatalf("a share on the person's own yes: %v %+v", shared, given)
	}
	if cant := ok(t, call(t, routes, admin, "links.reach", map[string]string{"channel": channel, "link": page}), "again")["cant"].([]any); len(cant) != 0 {
		t.Fatalf("everyone can open it now: %v", cant)
	}
}
