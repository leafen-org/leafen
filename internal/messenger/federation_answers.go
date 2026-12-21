package messenger

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/store"
)

// What one server answers another's signed request is signed as well: over
// the request it answers — its path and nonce — and the answer's digest, so
// none on the way makes one up or changes it, nor passes off the answer to
// another request as this one's. The server asking checks it by the key it
// knows the other by at that address, or by the one the call expects of an
// address it is yet to know (a link's fingerprint names it, or a third server
// introduced it). A server from before answers were signed sends none: an
// answer without a signature is taken only over https, whose connection
// vouches where it came from, and never where the call has to know who
// answered.

var errBadAnswer = errors.New("messenger: an answer not signed by the server asked")

type answerKeyed struct{}

// expectedAnswer is the key a call's answers are checked by, and whether
// only one it signed is taken.
type expectedAnswer struct {
	key      ed25519.PublicKey
	required bool
}

// expectingAnswer has a call check its answers by a key.
func expectingAnswer(ctx context.Context, key ed25519.PublicKey, required bool) context.Context {
	return context.WithValue(ctx, answerKeyed{}, expectedAnswer{key: key, required: required})
}

// answerSigned is what an answer's signature covers.
func answerSigned(path, nonce, digest string) []byte {
	return signed("answer", path, nonce, digest)
}

// writeAnswer writes this server's JSON answer to another's request, signed
// once its key is there to sign with, and saying how long it is: the server
// that asked reads it into just that much (federation_sizes.go).
func (w *web) writeAnswer(response http.ResponseWriter, request *http.Request, status int, body map[string]any) {
	said := bytes.Buffer{}
	_ = json.NewEncoder(&said).Encode(body)
	if data := w.service.Data(); data != nil {
		if private, err := w.identity(request.Context(), data); err == nil {
			signature := ed25519.Sign(private, answerSigned(request.URL.Path, request.Header.Get("Leafen-Nonce"), digestOf(said.Bytes())))
			response.Header().Set("Leafen-Answer-Signature", base64.StdEncoding.EncodeToString(signature))
		}
	}
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Content-Length", strconv.Itoa(said.Len()))
	response.WriteHeader(status)
	_, _ = response.Write(said.Bytes())
}

// checkAnswer refuses an answer to a request that the server asked didn't
// sign.
func (w *web) checkAnswer(ctx context.Context, data *store.Store, to string, request *http.Request, header http.Header, body []byte) error {
	expected, _ := ctx.Value(answerKeyed{}).(expectedAnswer)
	if expected.key == nil && data != nil {
		if known, err := data.RemoteServerAt(ctx, strings.TrimRight(to, "/")); err == nil {
			if raw, err := base64.StdEncoding.DecodeString(known.PublicKey); err == nil && len(raw) == ed25519.PublicKeySize {
				expected.key = ed25519.PublicKey(raw)
			}
		}
	}
	said := header.Get("Leafen-Answer-Signature")
	if said == "" || expected.key == nil {
		// No signature, or no key to check it by: as far as https vouches.
		if !expected.required && strings.HasPrefix(to, "https://") {
			return nil
		}
		return errBadAnswer
	}
	signature, err := base64.StdEncoding.DecodeString(said)
	if err != nil || !ed25519.Verify(expected.key, answerSigned(request.URL.Path, request.Header.Get("Leafen-Nonce"), digestOf(body)), signature) {
		return errBadAnswer
	}
	return nil
}

// proveIntroduced asks a server a third introduced, at the address it was
// introduced at, for an answer signed by the key it was introduced by: any
// it signs — a refusal too, as one that doesn't know this server yet gives —
// shows the key is held there, before anything is sent to it.
func (w *web) proveIntroduced(ctx context.Context, data *store.Store, address string, key ed25519.PublicKey) error {
	answer, err := w.federate(expectingAnswer(withTailnet(ctx, true), key, true), data, address, "hello", map[string]any{})
	if err != nil && answer == nil {
		return err
	}
	return nil
}
