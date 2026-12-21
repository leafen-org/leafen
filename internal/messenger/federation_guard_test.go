package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// know has one server know another, at its address, by its key.
func know(t *testing.T, on, other *Service, at string) {
	t.Helper()
	ctx := context.Background()
	private, err := other.web.identity(ctx, other.Data())
	if err != nil {
		t.Fatal(err)
	}
	public := private.Public().(ed25519.PublicKey)
	if err := on.Data().Write(ctx, func(writer *store.Writer) error {
		return writer.KnowServer(store.RemoteServer{ID: "S" + strings.ToUpper(fingerprint(public)), Name: "Other", Address: at,
			PublicKey: base64.StdEncoding.EncodeToString(public), Trust: "trusted", CreatedAt: time.Now().Unix()})
	}); err != nil {
		t.Fatal(err)
	}
}

// A server takes signed requests only from servers it knows, by their key;
// one it doesn't know is never reached before a signature is checked — only
// to take an invitation whose secret it holds — and an address is taken only
// as an address.
func TestFederationSignatures(t *testing.T) {
	a, b, atA, atB := twoServers(t)
	ctx := context.Background()
	// A third address counts what reaches it.
	reached := 0
	third := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached++ }))
	t.Cleanup(third.Close)
	// Its answer, signed by the key A expects of it, is a refusal.
	keyOfB, err := b.web.identity(ctx, b.Data())
	if err != nil {
		t.Fatal(err)
	}
	asB := expectingAnswer(ctx, keyOfB.Public().(ed25519.PublicKey), false)
	if _, err := a.web.federate(asB, a.Data(), atB, "hello", map[string]any{"synthetic": true}); err == nil || !strings.Contains(err.Error(), "invalid_signature") {
		t.Fatalf("hello to a server that doesn't know A: %v", err)
	}
	for _, from := range []string{third.URL + "/messenger", third.URL + "/messenger?x=/", third.URL + "/other", "ftp://" + strings.TrimPrefix(third.URL, "http://")} {
		for _, op := range []string{"hello", "invite.accept"} {
			request, _ := http.NewRequest(http.MethodPost, atB+"/federation/"+op, strings.NewReader(`{"invite_id":"Ixx","secret":"no"}`))
			request.Header.Set("Leafen-From", from)
			request.Header.Set("Leafen-Date", strconv.FormatInt(time.Now().Unix(), 10))
			request.Header.Set("Leafen-Signature", "AAAA")
			response, err := http.DefaultClient.Do(request)
			if err != nil || response.StatusCode != http.StatusUnauthorized {
				t.Fatalf("%s from %s: %v %v", op, from, response, err)
			}
		}
	}
	if reached != 0 {
		t.Fatalf("B reached out %d times before checking a signature", reached)
	}
	// Known to each other by their keys, they talk.
	know(t, b, a, atA)
	know(t, a, b, atB)
	said, err := a.web.federate(ctx, a.Data(), atB, "hello", map[string]any{"synthetic": true})
	if err != nil || said["address"] != atB {
		t.Fatalf("hello: %v %v", said, err)
	}
	if _, err := b.web.federate(ctx, b.Data(), atA, "nothing", nil); err == nil || !strings.Contains(err.Error(), "unknown_method") {
		t.Fatalf("an op of none: %v", err)
	}
	if _, err := a.web.federate(ctx, a.Data(), atA, "hello", nil); err == nil {
		t.Fatal("A took a request signed by itself as from a server it knows")
	}
}

// The minute's counts hold, each key on its own.
func TestFederationRates(t *testing.T) {
	var counted rates
	now := time.Unix(1_800_000_000, 0)
	for range 5 {
		if !counted.allow("one", 5, now) {
			t.Fatal("refused within the count")
		}
	}
	if counted.allow("one", 5, now) || !counted.allow("two", 5, now) {
		t.Fatal("the count isn't each key's")
	}
	if !counted.allow("one", 5, now.Add(time.Minute)) {
		t.Fatal("the next minute counts anew")
	}
	for _, address := range []string{"https://leafen.example", "https://leafen.example:8443/messenger", "http://127.0.0.1:4000/messenger/"} {
		if _, ok := federationAddress(address); !ok {
			t.Errorf("%s refused", address)
		}
	}
	for _, address := range []string{"https://leafen.example/messenger?x", "https://leafen.example/other", "https://user@leafen.example", "javascript:alert(1)", "https://leafen.example#x", ""} {
		if _, ok := federationAddress(address); ok {
			t.Errorf("%s taken", address)
		}
	}
}

// Requests anyone sends past the minute's count — each from another address
// it claims, or from a connected server's own address and key — neither stop
// the connected server's nor leave anything kept of each.
func TestFederationStrangersStopNoOne(t *testing.T) {
	a, b, atA, atB := twoServers(t)
	ctx := context.Background()
	know(t, b, a, atA)
	know(t, a, b, atB)
	private, err := a.web.identity(ctx, a.Data())
	if err != nil {
		t.Fatal(err)
	}
	send := func(op, from string) {
		request := httptest.NewRequest(http.MethodPost, "/messenger/federation/"+op, strings.NewReader(`{"invite_id":"Ixx","secret":"no"}`))
		request.SetPathValue("op", op)
		request.Header.Set("Leafen-From", from)
		request.Header.Set("Leafen-Key", fingerprint(private.Public().(ed25519.PublicKey)))
		if from != atA {
			request.Header.Set("Leafen-Key", "")
		}
		request.Header.Set("Leafen-Date", strconv.FormatInt(time.Now().Unix(), 10))
		request.Header.Set("Leafen-Digest", digestOf([]byte(`{"invite_id":"Ixx","secret":"no"}`)))
		request.Header.Set("Leafen-Signature", base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize)))
		response := httptest.NewRecorder()
		b.web.serveFederation(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("%s from %s: %d %s", op, from, response.Code, response.Body)
		}
	}
	for n := range strangersPerMinute + 20 {
		send([]string{"hello", "invite.accept"}[n%2], fmt.Sprintf("https://s%d.example/messenger", n))
		send("invite.accept", fmt.Sprintf("https://t%d.example/messenger", n))
		if n <= requestsPerServer {
			send("channel.event", atA)
		}
	}
	if kept := len(b.web.federationRates.counted); kept > 4 {
		t.Fatalf("%d counts kept of servers not known", kept)
	}
	if said, err := a.web.federate(ctx, a.Data(), atB, "hello", nil); err != nil || said["address"] != atB {
		t.Fatalf("hello from the server connected: %v %v", said, err)
	}
	// What it signed but another body doesn't go through as its own.
	request, err := a.web.signedRequest(ctx, a.Data(), http.MethodPost, atB, "hello", []byte(`{"one":1}`))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := http.NewRequest(http.MethodPost, request.URL.String(), strings.NewReader(`{"one":2}`))
	other.Header = request.Header
	if response, err := http.DefaultClient.Do(other); err != nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("another body under the same signature: %v %v", response, err)
	}
}
