package messenger

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// What keeps the federation's door: a server's address is taken only as an
// address (http or https, a host and port, /messenger at most); a request is
// checked by the key of a server already known — by its address, or by the
// fingerprint it names when its address moved — and a server not known yet
// is fetched only to take an invitation whose secret it already holds, never
// before; a link's server known here by the key the link names is not
// fetched again; a server is counted by the minute as itself, once its
// signature is right, and those not known all together; and a server on a
// tailnet's shared addresses (100.64/10) is reached only once it is known,
// or for an administrator inviting or accepting it themselves.

const (
	// Requests a server known here may make a minute, and those of servers
	// not known, all together: an invitation's acceptance, all one may ask.
	requestsPerServer  = 600
	strangersPerMinute = 6000
	// The longest such acceptance: names and an email.
	strangerBody = 64 << 10
	// Fetches of servers not known yet, by one address and all together.
	unknownPerAddress = 5
	unknownPerMinute  = 30
	// Emails a connected server may look up a minute.
	lookupsPerServer = 30
)

// federationAddress is a server's address as it is taken: scheme and host,
// and /messenger after them or nothing; "", false for anything else.
func federationAddress(raw string) (string, bool) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" || strings.ContainsAny(raw, "?#@\\ ") {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" && parsed.Scheme != "http" || parsed.Host == "" || parsed.Opaque != "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Path != "" && parsed.Path != strings.TrimSuffix(Prefix, "/") {
		return "", false
	}
	return parsed.Scheme + "://" + parsed.Host + parsed.Path, true
}

// rates count by the minute.
type rates struct {
	mu      sync.Mutex
	minute  int64
	counted map[string]int
}

// allow counts one for a key, true while it is within most this minute.
func (r *rates) allow(key string, most int, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if minute := now.Unix() / 60; minute != r.minute || r.counted == nil {
		r.minute, r.counted = minute, map[string]int{}
	}
	r.counted[key]++
	return r.counted[key] <= most
}

// knownKeyAt is the key of the server known here at an address, when it is
// the one a link names by its fingerprint: taking another of its links — a
// share link many take within a minute — reaches it as a server known,
// neither fetched again nor counted among those not known yet. nil for an
// address not known, or known by another key, which is fetched and counted.
func knownKeyAt(ctx context.Context, data *store.Store, address, named string) ed25519.PublicKey {
	if named == "" {
		return nil
	}
	known, err := data.RemoteServerAt(ctx, address)
	if err != nil {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(known.PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize || fingerprint(ed25519.PublicKey(raw)) != named {
		return nil
	}
	return ed25519.PublicKey(raw)
}

// tailnetOK says a call may reach a tailnet's shared addresses: an
// administrator inviting or accepting another server themselves.
type tailnetOK struct{}

func withTailnet(ctx context.Context, allowed bool) context.Context {
	if !allowed {
		return ctx
	}
	return context.WithValue(ctx, tailnetOK{}, true)
}

// clientFor is the client another server is reached at: one that also
// reaches tailnet addresses for a server known here, or where the call says
// so; none at all while this server's address or that one's is read on the
// way (federation_plain.go).
func (w *web) clientFor(ctx context.Context, data *store.Store, address string) *http.Client {
	if w.plainWith(address) != "" {
		return plainClient
	}
	if w.tailnetClient == nil {
		return w.appClient
	}
	if allowed, _ := ctx.Value(tailnetOK{}).(bool); allowed {
		return w.tailnetClient
	}
	if data != nil {
		if _, err := data.RemoteServerAt(ctx, strings.TrimRight(address, "/")); err == nil {
			return w.tailnetClient
		}
	}
	return w.appClient
}

// inviteWaits says a request to take an invitation names one waiting here
// with its secret — the one thing a server not known yet may ask.
func inviteWaits(ctx context.Context, data *store.Store, body []byte) (admin bool, ok bool) {
	var asked struct {
		Invite string `json:"invite_id"`
		Secret string `json:"secret"`
	}
	if json.Unmarshal(body, &asked) != nil || asked.Invite == "" || asked.Secret == "" {
		return false, false
	}
	if invite, err := data.ConnectInviteByID(ctx, asked.Invite); err == nil {
		// A share link, open still, by the hash of its secret (connect_links.go).
		link := invite.ExpiresAt > 0 && linkOpen(invite, time.Now()) && subtle.ConstantTimeCompare([]byte(invite.SecretHash), []byte(store.ShareLinkHash(asked.Secret))) == 1
		if !link && (invite.Direction != "outgoing" || invite.Status != "pending" || !isSecret(data, invite.Secret, asked.Secret) || invite.Requested == 1 || invite.Requested == 3) {
			return false, false
		}
		return data.IsAdminPK(ctx, invite.InvitedBy), true
	}
	if invite, err := data.DMInviteByID(ctx, asked.Invite); err == nil && invite.Status == "pending" && isSecret(data, invite.Secret, asked.Secret) {
		return data.IsAdminPK(ctx, invite.InvitedBy), true
	}
	return false, false
}
