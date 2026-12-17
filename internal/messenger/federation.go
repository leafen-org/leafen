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
	"fmt"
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

// Leafen servers sharing channels with each other (Slack Connect between
// two Leafen servers): each has an Ed25519 key pair made the first time,
// its public half told at /messenger/.well-known/leafen-messenger; every
// request one sends another is signed over its method, path, time, a nonce,
// its body's digest and the server it is for, and a signature is taken once:
// the digest goes in a header, so the signature is checked before any of the
// body is read. A server is known by its key: an address that changes (a
// quick tunnel restarted) changes nothing else.

const (
	federationPath = "federation/"
	signatureLasts = 5 * time.Minute
	// federationMost is the most one request or its answer may hold: what a
	// canvas or a list's page does. What has no end goes in pages.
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
	private, _, err := data.ServerIdentity(ctx)
	if errors.Is(err, store.ErrNotFound) {
		public, made, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		if err := data.Write(ctx, func(writer *store.Writer) error {
			return writer.KeepServerIdentity(base64.StdEncoding.EncodeToString(made), base64.StdEncoding.EncodeToString(public), w.now())
		}); err != nil {
			return nil, err
		}
		private, _, err = data.ServerIdentity(ctx)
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

// signed is what a request's signature covers: a nonce of its own makes two
// alike requests in a second two signatures.
func signed(method, path, at, nonce, digest, to string) []byte {
	return []byte(strings.Join([]string{method, path, at, nonce, digest, to}, "\n"))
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
	return request, nil
}

// federate sends another server a signed request and reads its JSON answer.
func (w *web) federate(ctx context.Context, data *store.Store, to, op string, job any) (map[string]any, error) {
	body, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	if len(body) > federationMost {
		return nil, slackapi.Refuse("too_large")
	}
	// One that takes the request and never answers isn't waited for longer.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	waiting := time.AfterFunc(askWait+time.Duration(len(body)/askPace)*time.Second, cancel)
	defer waiting.Stop()
	request, err := w.signedRequest(ctx, data, http.MethodPost, to, op, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := w.clientFor(ctx, data, to).Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	waiting.Reset(askWait + time.Duration(max(response.ContentLength, 1<<20)/askPace)*time.Second)
	read, err := io.ReadAll(io.LimitReader(response.Body, federationMost+1))
	if err != nil {
		return nil, err
	}
	if len(read) > federationMost {
		return nil, slackapi.Refuse("too_large")
	}
	answer := map[string]any{}
	if err := json.Unmarshal(read, &answer); err != nil {
		return nil, fmt.Errorf("messenger: %s answered %d, not JSON", to, response.StatusCode)
	}
	if ok, _ := answer["ok"].(bool); !ok {
		code, _ := answer["error"].(string)
		return answer, &slackapi.Error{Code: code}
	}
	return answer, nil
}

// fetchIdentity reads another server's name tag at its address.
func (w *web) fetchIdentity(ctx context.Context, address string) (ed25519.PublicKey, error) {
	address, ok := federationAddress(address)
	if !ok {
		return nil, errBadSignature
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
func (w *web) verify(request *http.Request, unknown func(context.Context, []byte) (tailnet, ok bool)) (body []byte, from string, key ed25519.PublicKey, err error) {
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
	right := func(key ed25519.PublicKey) bool {
		return len(key) == ed25519.PublicKeySize &&
			ed25519.Verify(key, signed(request.Method, request.URL.Path, at, request.Header.Get("Leafen-Nonce"), digest, w.issuer()), signature) &&
			w.signaturesSeen.once(string(signature), w.now())
	}
	known, err := data.RemoteServerAt(ctx, from)
	if errors.Is(err, store.ErrNotFound) {
		if named := request.Header.Get("Leafen-Key"); named != "" {
			known, err = data.RemoteServerByID(ctx, "S"+strings.ToUpper(named))
		}
	}
	switch {
	case err == nil:
		raw, _ := base64.StdEncoding.DecodeString(known.PublicKey)
		key = ed25519.PublicKey(raw)
		if known.Trust == "blocked" || !right(key) {
			return nil, "", nil, errBadSignature
		}
		if !w.federationRates.allow("server:"+known.ID, requestsPerServer, w.now()) {
			return nil, "", nil, errTooMany
		}
		if body, err = bodyOf(request, digest, federationMost); err != nil {
			return nil, "", nil, err
		}
	case !errors.Is(err, store.ErrNotFound):
		return nil, "", nil, err
	default:
		if unknown == nil || !w.federationRates.allow("strangers", strangersPerMinute, w.now()) {
			return nil, "", nil, errBadSignature
		}
		if body, err = bodyOf(request, digest, strangerBody); err != nil {
			return nil, "", nil, err
		}
		tailnet, ok := unknown(ctx, body)
		if !ok || !w.federationRates.allow("fetch:"+from, unknownPerAddress, w.now()) || !w.federationRates.allow("fetch", unknownPerMinute, w.now()) {
			return nil, "", nil, errBadSignature
		}
		if key, err = w.fetchIdentity(withTailnet(ctx, tailnet), from); err != nil || !right(key) {
			return nil, "", nil, errBadSignature
		}
	}
	return body, from, key, nil
}

// bodyOf is a request's body, as its signed digest says it is.
func bodyOf(request *http.Request, digest string, most int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(request.Body, most+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > most {
		return nil, errTooLarge
	}
	if digestOf(body) != digest {
		return nil, errBadSignature
	}
	return body, nil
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
		"people.lookup":     w.takePeopleLookup,
		"api.call":          w.takeCall,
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
	answer := func(status int, body map[string]any) {
		response.Header().Set("Content-Type", "application/json")
		response.WriteHeader(status)
		_ = json.NewEncoder(response).Encode(body)
	}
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
	body, from, key, err := w.verify(request, unknown)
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
