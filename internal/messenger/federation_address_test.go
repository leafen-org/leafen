package messenger

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"strings"
	"testing"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/store"
)

// A server whose address changed (a quick tunnel restarted) tells those it
// shares with once, and they keep the new one.
func TestFederationAddressMoves(t *testing.T) {
	a, b, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		ok(t, callAt(t, at, member, "mo@b.test", "team.info", nil), "team.info")
	}
	channel := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "partners"}), "create")["channel"].(map[string]any)["id"].(string)
	link := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")["url"].(string)
	ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	ctx := context.Background()
	private, err := b.web.identity(ctx, b.Data())
	if err != nil {
		t.Fatal(err)
	}
	idB := "S" + strings.ToUpper(fingerprint(private.Public().(ed25519.PublicKey)))
	// A knows B at an address B no longer answers at.
	if err := a.Data().Write(ctx, func(writer *store.Writer) error { return writer.MoveServer(idB, "http://127.0.0.1:9/messenger") }); err != nil {
		t.Fatal(err)
	}
	b.web.tellAddress(ctx)
	eventually(t, "A keeps B's new address", func() bool {
		known, err := a.Data().RemoteServerByID(ctx, idB)
		return err == nil && known.Address == atB
	})
	if told, _ := b.Data().ToldAddress(ctx); told != atB {
		t.Fatalf("told: %q", told)
	}
}

// With no outside access — no address another organization reaches — a
// channel isn't shared outside, by invitation or by taking one.
func TestOutsideAccessOff(t *testing.T) {
	a, _, atA, atB := twoServers(t)
	const admin = "admin00000000001"
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
	channel := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "partners"}), "create")["channel"].(map[string]any)["id"].(string)
	a.notices.subscribed = func(context.Context, string) (bool, error) { return true, nil }
	a.UseDelivery(delivery.New(delivery.Config{Push: &http.Client{}, LinkOrigin: func() string { return "" }}))
	for _, call := range []struct{ method, arg, value string }{
		{"conversations.inviteShared", "emails", "mo@b.test"},
		{"conversations.acceptSharedInvite", "link", atB + "/connect/I0000?s=x&fp=y"},
	} {
		answer := callAt(t, atA, admin, "ada@a.test", call.method, map[string]string{"channel": channel, call.arg: call.value})
		if answer["error"] != "outside_access_off" {
			t.Fatalf("%s: %v", call.method, answer)
		}
	}
	// Nor is a private channel put away for one that couldn't be shared.
	private := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "closed", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	if got := callAt(t, atA, admin, "ada@a.test", "conversations.startOver", map[string]string{"channel": private, "outside": "true"}); got["error"] != "outside_access_off" {
		t.Fatalf("started over for someone outside: %v", got)
	}
	if info := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.info", map[string]string{"channel": private}), "info")["channel"].(map[string]any); info["is_archived"] == true {
		t.Fatalf("put away all the same: %v", info)
	}
}
