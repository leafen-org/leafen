package messenger

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Leafen servers sharing channels with each other (shared channels between two
// organizations): each has an Ed25519 key pair made the first time, its public
// half told at /messenger/.well-known/leafen-messenger; every request one sends
// another is signed over its method, path, time, a nonce, its body's digest,
// the server it is for and the address it comes from, and a signature is taken
// once: the digest goes in a header, so the signature is checked before any of
// the body is read. Answers are signed too (federation_answers.go). A server is
// known by its key: an address that changes (a quick tunnel restarted) changes
// nothing else.

const (
	federationPath = "federation/"
	signatureLasts = 5 * time.Minute
	// federationMost is the most any request or answer may hold: what a
	// canvas or a list's page does. What has no end goes in pages, and what
	// holds less has a smaller size (federationSizes).
	federationMost = 32 << 20
	// askWait is how long a server is given to answer at all, and a little
	// more for what is sent it (askPace bytes a second) or read of it.
	askWait = 30 * time.Second
	askPace = 64 << 10
)

var (
	errBadSignature = errors.New("messenger: a request not signed by the server it says")
	errTooLarge     = errors.New("messenger: more than one request of a server's may hold")
	errTooMany      = errors.New("messenger: more requests than a server may make a minute")
)

// fingerprint is a key's short name, which an invitation carries so the one
// accepting it knows the key it fetches is the inviting server's.
func fingerprint(public ed25519.PublicKey) string {
	sum := sha256.Sum256(public)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:])[:20])
}

// identity is the server's key pair, made the first time it is asked for.
func (w *web) identity(ctx context.Context, data *store.Store) (ed25519.PrivateKey, error) {
	private, err := data.ServerIdentity(ctx)
	if errors.Is(err, store.ErrNotFound) {
		public, made, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		sealed, err := data.Seal(base64.StdEncoding.EncodeToString(made))
		if err != nil {
			return nil, err
		}
		if err := data.Write(ctx, func(writer *store.Writer) error {
			return writer.KeepServerIdentity(sealed, base64.StdEncoding.EncodeToString(public), w.now())
		}); err != nil {
			return nil, err
		}
		private, err = data.ServerIdentity(ctx)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(private)
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, errors.New("messenger: the server's key is unreadable")
	}
	return ed25519.PrivateKey(raw), nil
}

// serveIdentity is the server's well-known name tag: where it is and the key
// it signs with.
func (w *web) serveIdentity(response http.ResponseWriter, request *http.Request) {
	data := w.service.Data()
	if data == nil {
		http.Error(response, "not ready", http.StatusServiceUnavailable)
		return
	}
	private, err := w.identity(request.Context(), data)
	if err != nil {
		guard.Failed("server key", err)
		http.Error(response, "no key", http.StatusInternalServerError)
		return
	}
	public := private.Public().(ed25519.PublicKey)
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(map[string]any{"address": w.issuer(), "public_key": base64.StdEncoding.EncodeToString(public),
		"fingerprint": fingerprint(public), "version": 1})
}

// digestOf is a body's digest as a signed request carries it.
func digestOf(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// signed is what a request's signature covers — its method, path, time,
// nonce, digest and the server it is for —, and with the address it is from,
// what its second signature does (Leafen-From-Signature), which servers from
// before it neither send nor read: a nonce of its own makes two alike
// requests in a second two signatures.
func signed(fields ...string) []byte {
	return []byte(strings.Join(fields, "\n"))
}

// signedRequest is a request to another server, signed as this one.
func (w *web) signedRequest(ctx context.Context, data *store.Store, method, to, op string, body []byte) (*http.Request, error) {
	private, err := w.identity(ctx, data)
	if err != nil {
		return nil, err
	}
	to = strings.TrimRight(to, "/")
	request, err := http.NewRequestWithContext(ctx, method, to+"/"+federationPath+op, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	at, nonce, digest := strconv.FormatInt(w.now().Unix(), 10), newSecret("", 12), digestOf(body)
	request.Header.Set("Leafen-From", w.issuer())
	request.Header.Set("Leafen-Key", fingerprint(private.Public().(ed25519.PublicKey)))
	request.Header.Set("Leafen-Date", at)
	request.Header.Set("Leafen-Nonce", nonce)
	request.Header.Set("Leafen-Digest", digest)
	request.Header.Set("Leafen-Signature", base64.StdEncoding.EncodeToString(ed25519.Sign(private, signed(method, request.URL.Path, at, nonce, digest, to))))
	request.Header.Set("Leafen-From-Signature", base64.StdEncoding.EncodeToString(ed25519.Sign(private, signed(method, request.URL.Path, at, nonce, digest, to,
		w.issuer()))))
	return request, nil
}

// fetchIdentity reads another server's name tag at its address.
func (w *web) fetchIdentity(ctx context.Context, address string) (ed25519.PublicKey, error) {
	address, ok := federationAddress(address)
	if !ok {
		return nil, errBadSignature
	}
	if code := w.plainWith(address); code != "" {
		return nil, plainRefusal(code)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/.well-known/leafen-messenger", nil)
	if err != nil {
		return nil, err
	}
	response, err := w.clientFor(ctx, w.service.Data(), address).Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var told struct {
		Address   string `json:"address"`
		PublicKey string `json:"public_key"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, strangerBody)).Decode(&told); err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(told.PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize || strings.TrimRight(told.Address, "/") != strings.TrimRight(address, "/") {
		return nil, errBadSignature
	}
	return ed25519.PublicKey(raw), nil
}

// signatures are the signatures taken in the last minutes, each taken once.
type signatures struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (seen *signatures) once(signature string, now time.Time) bool {
	seen.mu.Lock()
	defer seen.mu.Unlock()
	if seen.seen == nil {
		seen.seen = map[string]time.Time{}
	}
	for one, at := range seen.seen {
		if now.Sub(at) > 2*signatureLasts {
			delete(seen.seen, one)
		}
	}
	if _, was := seen.seen[signature]; was {
		return false
	}
	seen.seen[signature] = now
	return true
}

// verify reads a signed request from another server: its body, the address
// it came from, and the key it was checked with. A server known here — by
// its address, or by the fingerprint it names when its address moved — is
// checked by the key it is known by before its body is read, and counted
// only once its signature is right, so requests anyone sends in its name
// neither fill its minute nor stop it. One not known goes on only where
// unknown lets it, by the body, and only then is it fetched: all such are
// counted together, and nothing of one alone is kept (federation_guard.go).
// The body is at most most bytes, the room it takes held by whoever asks.
// The address a request says it is from is taken where it was signed, or
// where this server is reached over https alone, so none on the way can say
// another: one from before addresses were signed is otherwise taken by the
// address it is known at, and as a server not known yet, not at all.
func (w *web) verify(request *http.Request, held *heldBody, most int64, unknown func(context.Context, []byte) (tailnet, ok bool)) (body []byte, from string, key ed25519.PublicKey, err error) {
	ctx := request.Context()
	from, fine := federationAddress(request.Header.Get("Leafen-From"))
	at, digest := request.Header.Get("Leafen-Date"), request.Header.Get("Leafen-Digest")
	signature, undecoded := base64.StdEncoding.DecodeString(request.Header.Get("Leafen-Signature"))
	seconds, undated := strconv.ParseInt(at, 10, 64)
	if !fine || undecoded != nil || undated != nil || w.now().Sub(time.Unix(seconds, 0)).Abs() > signatureLasts {
		return nil, "", nil, errBadSignature
	}
	data := w.service.Data()
	if data == nil {
		return nil, "", nil, errors.New("messenger: not ready")
	}
	fromTaken := strings.HasPrefix(w.issuer(), "https://")
	right := func(key ed25519.PublicKey) bool {
		if len(key) != ed25519.PublicKeySize {
			return false
		}
		nonce := request.Header.Get("Leafen-Nonce")
		if !ed25519.Verify(key, signed(request.Method, request.URL.Path, at, nonce, digest, w.issuer()), signature) {
			return false
		}
		if withFrom, err := base64.StdEncoding.DecodeString(request.Header.Get("Leafen-From-Signature")); err == nil && len(withFrom) > 0 &&
			ed25519.Verify(key, signed(request.Method, request.URL.Path, at, nonce, digest, w.issuer(), request.Header.Get("Leafen-From")), withFrom) {
			fromTaken = true
		}
		return w.signaturesSeen.once(string(signature), w.now())
	}
	// One at a known address naming another key than the one known there —
	// started over with a new key, or another installed in its place — is
	// one not known yet, its key fetched there.
	known, err := data.RemoteServerAt(ctx, from)
	switch named := request.Header.Get("Leafen-Key"); {
	case err == nil && named != "" && known.ID != "S"+strings.ToUpper(named):
		known, err = store.RemoteServer{}, store.ErrNotFound
	case errors.Is(err, store.ErrNotFound) && named != "":
		known, err = data.RemoteServerByID(ctx, "S"+strings.ToUpper(named))
	}
	switch {
	case err == nil:
		raw, _ := base64.StdEncoding.DecodeString(known.PublicKey)
		key = ed25519.PublicKey(raw)
		if known.Trust == "blocked" || !right(key) {
			return nil, "", nil, errBadSignature
		}
		if !fromTaken {
			from = known.Address
		}
		if !w.federationRates.allow("server:"+known.ID, requestsPerServer, w.now()) {
			return nil, "", nil, errTooMany
		}
		held.as(known.ID)
		if body, err = bodyOf(request, held, digest, most); err != nil {
			return nil, "", nil, err
		}
	case !errors.Is(err, store.ErrNotFound):
		return nil, "", nil, err
	default:
		if unknown == nil || !w.federationRates.allow("strangers", strangersPerMinute, w.now()) {
			return nil, "", nil, errBadSignature
		}
		held.as("strangers")
		if body, err = bodyOf(request, held, digest, strangerBody); err != nil {
			return nil, "", nil, err
		}
		tailnet, ok := unknown(ctx, body)
		if !ok || !w.federationRates.allow("fetch:"+from, unknownPerAddress, w.now()) || !w.federationRates.allow("fetch", unknownPerMinute, w.now()) {
			return nil, "", nil, errBadSignature
		}
		if key, err = w.fetchIdentity(withTailnet(ctx, tailnet), from); err != nil || !right(key) || !fromTaken {
			return nil, "", nil, errBadSignature
		}
	}
	return body, from, key, nil
}

// bodyOf is a request's body, as its signed digest says it is, with room
// taken for it read as JSON.
func bodyOf(request *http.Request, held *heldBody, digest string, most int64) ([]byte, error) {
	body, err := held.read(request.Context(), request.Body, request.ContentLength, most)
	if err != nil {
		return nil, err
	}
	if digestOf(body) != digest {
		return nil, errBadSignature
	}
	return body, held.toDecode(request.Context(), body)
}

// federationOp is what another server asks of this one, as the signed
// request's body; from is its address and key the key it signed with.
type federationOp func(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey, body []byte) (map[string]any, error)

// fromCutOff is what a server an administrator cut off may still say.
var fromCutOff = map[string]bool{"hello": true, "server.moved": true, "invite.look": true, "invite.accept": true, "channel.unshared": true, "channel.left": true,
	"team.disconnected": true}

// federationOps are what other servers may ask (federation_*.go).
func (w *web) federationOps() map[string]federationOp {
	return map[string]federationOp{
		"hello": func(context.Context, *store.Store, string, ed25519.PublicKey, []byte) (map[string]any, error) {
			return map[string]any{"address": w.issuer()}, nil
		},
		"invite.look":       w.takeLook,
		"invite.accept":     w.takeAccepted,
		"channel.event":     w.takeChannelEvent,
		"channel.history":   w.takeHistory,
		"server.moved":      w.takeMoved,
		"dm.open":           w.takeDMOpen,
		"group.check":       w.takeGroupCheck,
		"group.open":        w.takeGroupOpen,
		"people.lookup":     w.takePeopleLookup,
		"people.home":       w.takePeopleHome,
		"people.introduce":  w.takeIntroduce,
		"featured.set":      w.takeListElsewhere,
		"api.call":          w.takeCall,
		"workflow.call":     w.takeWorkflowCall,
		"workflow.run":      w.takeWorkflowRun,
		"file.event":        w.takeFileEvent,
		"people.profile":    w.takeProfile,
		"message.post":      w.takePost,
		"message.update":    w.takeChange(false),
		"message.delete":    w.takeChange(true),
		"reaction.set":      w.takeReaction,
		"invite.approved":   w.takeApproved,
		"invite.declined":   w.takeDeclined,
		"channel.unshared":  w.takeUnshared,
		"channel.left":      w.takeLeft,
		"team.disconnected": w.takeTeamCut,
		"member.joined":     w.takeMemberJoined,
		"member.left":       w.takeMemberLeft,
		"invite.direct":     w.takeDirect,
		"file.upload":       w.takeUpload,
		"file.complete":     w.takeFiles,
	}
}

// serveFederation answers another server's signed request.
func (w *web) serveFederation(response http.ResponseWriter, request *http.Request) {
	answer := func(status int, body map[string]any) { w.writeAnswer(response, request, status, body) }
	op, known := w.federationOps()[request.PathValue("op")]
	if !known {
		answer(http.StatusNotFound, map[string]any{"ok": false, "error": "unknown_method"})
		return
	}
	// A server not known yet may only take an invitation it holds the secret
	// of, and see first what it is to.
	var unknown func(context.Context, []byte) (bool, bool)
	if named := request.PathValue("op"); named == "invite.accept" || named == "invite.look" {
		unknown = func(ctx context.Context, body []byte) (bool, bool) { return inviteWaits(ctx, w.service.Data(), body) }
	}
	// A server at an address read on the way answers nothing but that, and
	// where it is (federation_plain.go).
	if w.plainWith("") == plainHere {
		answer(http.StatusOK, w.plainAnswer(request.Context(), plainHere))
		return
	}
	held := w.requestsRooms.hold("")
	defer held.letGo()
	body, from, key, err := w.verify(request, held, sizeOf(request.PathValue("op")).asked, unknown)
	switch {
	case errors.Is(err, errTooLarge):
		answer(http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too_large"})
		return
	case errors.Is(err, errTooMany):
		answer(http.StatusTooManyRequests, map[string]any{"ok": false, "error": "ratelimited"})
		return
	case err != nil:
		answer(http.StatusUnauthorized, map[string]any{"ok": false, "error": "invalid_signature"})
		return
	}
	w.noteAddress(request.Context(), w.service.Data(), from, key)
	if w.plainWith(from) == plainThere {
		answer(http.StatusOK, w.plainAnswer(request.Context(), plainThere))
		return
	}
	// One an administrator here cut off asks for nothing more: it may take
	// an invitation sent it since, and say what it ends itself.
	if known, err := w.service.Data().RemoteServerByID(request.Context(), "S"+strings.ToUpper(fingerprint(key))); err == nil && known.Ended && !fromCutOff[request.PathValue("op")] {
		answer(http.StatusOK, map[string]any{"ok": false, "error": "not_connected"})
		return
	}
	said, err := op(request.Context(), w.service.Data(), from, key, body)
	if err != nil {
		code := "internal_error"
		var refusal *slackapi.Error
		if errors.As(err, &refusal) {
			code = refusal.Code
		} else {
			guard.Failed("shared channel "+request.PathValue("op"), err)
		}
		answer(http.StatusOK, map[string]any{"ok": false, "error": code})
		return
	}
	if said == nil {
		said = map[string]any{}
	}
	said["ok"] = true
	answer(http.StatusOK, said)
}
