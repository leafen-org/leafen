package app

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// An API token connection's signing keys, as Notion's "프로그래밍 방식 토큰
// 교체" card (Notion's token rotation guide, read 2026-12-09): public keys —
// an ES256 key on P-256 or an RS256 key of 2,048 bits or more with the
// exponent 65537, pasted as a PEM public key or a JWK — that the client
// assertion of a token exchange is checked against
// (notion_internal_connection_token_exchange.go). Each has a key ID its
// assertions may name, the one given (up to 256 characters) or else one made
// from the key; a connection holds up to five that aren't revoked, and a
// revoked key, its key ID too, isn't added again. Only the public key is
// kept: the private one never leaves its person.

const (
	internalConnectionSigningKeysPath = internalConnectionItemPath + "/signing-keys"
	internalConnectionSigningKeyPath  = internalConnectionSigningKeysPath + "/{keyId}"
	internalConnectionMaxSigningKeys  = 5
	internalConnectionKeyIDMaxLength  = 256
	internalConnectionMinRSABits      = 2048
)

type internalConnectionSigningKey struct {
	ID         string `db:"id" json:"id"`
	KeyID      string `db:"key_id" json:"keyId"`
	Algorithm  string `db:"algorithm" json:"algorithm"`
	PublicKey  string `db:"public_key" json:"-"`
	CreatedAt  int64  `db:"created_at" json:"createdAt"`
	RevokedAt  int64  `db:"revoked_at" json:"revokedAt,omitzero"`
	LastUsedAt int64  `db:"last_used_at" json:"lastUsedAt,omitzero"`
}

func registerInternalConnectionSigningKeyRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+internalConnectionSigningKeysPath, addInternalConnectionSigningKey).Bind(requestBodyLimit(internalConnectionBodyBytes * 4))
	event.Router.DELETE(apiRoot+internalConnectionSigningKeyPath, revokeInternalConnectionSigningKey)
}

func loadInternalConnectionSigningKeys(app core.App, connectionID string, liveOnly bool) ([]internalConnectionSigningKey, error) {
	keys := []internalConnectionSigningKey{}
	err := app.DB().NewQuery(`SELECT [[id]], [[key_id]], [[algorithm]], [[public_key]], [[created_at]], [[revoked_at]], [[last_used_at]]
		FROM {{` + internalConnectionSigningKeysTable + `}} WHERE [[connection_id]] = {:id} AND (NOT {:live} OR [[revoked_at]] = 0)
		ORDER BY [[created_at]], [[id]]`).Bind(dbx.Params{"id": connectionID, "live": liveOnly}).All(&keys)
	return keys, err
}

// internalConnectionKeysAnswer answers a signing key's change with the
// connection, as its page reads it (internalConnectionAnswerOf).
func internalConnectionKeysAnswer(event *core.RequestEvent, stored storedInternalConnection, status int) error {
	updated, err := loadInternalConnection(event.App, stored.WorkspaceID, stored.ID)
	if err != nil {
		return internalConnectionError(event, err, "key-read")
	}
	answer, err := internalConnectionAnswerOf(event.App, updated)
	if err != nil {
		return internalConnectionError(event, err, "key-read")
	}
	return event.JSON(status, answer)
}

// addInternalConnectionSigningKey registers a public key, with the key ID
// given or one made from the key, while the connection has fewer than five.
func addInternalConnectionSigningKey(event *core.RequestEvent) error {
	stored, err := managedInternalConnection(event)
	if err != nil {
		return internalConnectionError(event, err, "key")
	}
	input := struct {
		PublicKey string `json:"publicKey"`
		KeyID     string `json:"keyId"`
	}{}
	if err := event.BindBody(&input); err != nil {
		return internalConnectionError(event, bodyRefusal(errInternalConnectionInvalid, "signing key", err), "key-bind")
	}
	algorithm, jwk, thumbprint, err := parseSigningPublicKey(input.PublicKey)
	if err != nil {
		return internalConnectionError(event, err, "key-validate")
	}
	keyID := strings.TrimSpace(input.KeyID)
	if keyID == "" {
		keyID = thumbprint
	}
	if utf8.RuneCountInString(keyID) > internalConnectionKeyIDMaxLength {
		return internalConnectionError(event, refuse(errInternalConnectionInvalid, "keyId is up to %d characters", internalConnectionKeyIDMaxLength), "key-validate")
	}
	now := time.Now().UTC().UnixMilli()
	err = event.App.RunInTransaction(func(txApp core.App) error {
		held := struct {
			Live      int `db:"live"`
			SameID    int `db:"same_id"`
			SameKey   int `db:"same_key"`
			RevokedOf int `db:"revoked_key"`
		}{}
		if err := txApp.DB().NewQuery(`SELECT COALESCE(SUM([[revoked_at]] = 0), 0) AS [[live]],
				COALESCE(SUM([[key_id]] = {:keyId}), 0) AS [[same_id]],
				COALESCE(SUM([[thumbprint]] = {:thumbprint} AND [[revoked_at]] = 0), 0) AS [[same_key]],
				COALESCE(SUM([[thumbprint]] = {:thumbprint} AND [[revoked_at]] > 0), 0) AS [[revoked_key]]
			FROM {{` + internalConnectionSigningKeysTable + `}} WHERE [[connection_id]] = {:id}`).
			Bind(dbx.Params{"id": stored.ID, "keyId": keyID, "thumbprint": thumbprint}).One(&held); err != nil {
			return err
		}
		switch {
		case held.RevokedOf > 0:
			return refuseConnection("signingKeyRevoked", "this key was revoked and can't be added again: make a new key pair")
		case held.SameKey > 0:
			return refuseConnection("signingKeyAdded", "this key is already one of the connection's signing keys")
		case held.SameID > 0:
			return refuseConnection("signingKeyIDUsed", "the connection already used the key ID %q: choose another", keyID)
		case held.Live >= internalConnectionMaxSigningKeys:
			return refuseConnection("signingKeysFull", "a connection has up to %d signing keys that aren't revoked: revoke one first", internalConnectionMaxSigningKeys)
		}
		_, err := txApp.DB().Insert(internalConnectionSigningKeysTable, dbx.Params{
			"id": security.RandomString(24), "connection_id": stored.ID, "key_id": keyID, "thumbprint": thumbprint,
			"algorithm": algorithm, "public_key": jwk, "created_at": now,
		}).Execute()
		return err
	})
	if err != nil {
		return internalConnectionError(event, err, "key")
	}
	return internalConnectionKeysAnswer(event, stored, http.StatusCreated)
}

// revokeInternalConnectionSigningKey stops a key at once: assertions signed
// with it are refused from then on, and it can't be added again.
func revokeInternalConnectionSigningKey(event *core.RequestEvent) error {
	stored, err := managedInternalConnection(event)
	if err != nil {
		return internalConnectionError(event, err, "key")
	}
	keyID, stands := strings.TrimSpace(event.Request.PathValue("keyId")), false
	if err := event.App.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{` + internalConnectionSigningKeysTable + `}}
		WHERE [[connection_id]] = {:id} AND [[id]] = {:keyId} AND [[revoked_at]] = 0)`).
		Bind(dbx.Params{"id": stored.ID, "keyId": keyID}).Row(&stands); err != nil {
		return internalConnectionError(event, err, "key")
	}
	if !stands {
		return internalConnectionError(event, errInternalConnectionNotFound, "key")
	}
	// A key's call asks its person once the key is found (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	result, err := event.App.DB().NewQuery(`UPDATE {{` + internalConnectionSigningKeysTable + `}} SET [[revoked_at]] = {:now}
		WHERE [[connection_id]] = {:id} AND [[id]] = {:keyId} AND [[revoked_at]] = 0`).Bind(dbx.Params{
		"now": time.Now().UTC().UnixMilli(), "id": stored.ID, "keyId": keyID,
	}).Execute()
	if err != nil {
		return internalConnectionError(event, err, "key")
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return internalConnectionError(event, errInternalConnectionNotFound, "key")
	}
	return internalConnectionKeysAnswer(event, stored, http.StatusOK)
}

// parseSigningPublicKey reads a PEM public key or a public JWK and gives its
// algorithm, its JWK as kept and its RFC 7638 thumbprint.
func parseSigningPublicKey(raw string) (string, string, string, error) {
	text := strings.TrimSpace(raw)
	var key crypto.PublicKey
	switch {
	case strings.Contains(text, "PRIVATE KEY-----"):
		return "", "", "", refuseConnection("signingKeyPrivate", "publicKey is a private key: paste the public key, and keep the private key to yourself")
	case text == "":
		return "", "", "", refuseConnection("signingKeyUnreadable", "publicKey is a PEM public key or a JWK")
	case strings.HasPrefix(text, "{"):
		parsed, err := publicKeyOfJWK(text)
		if err != nil {
			return "", "", "", err
		}
		key = parsed
	default:
		block, _ := pem.Decode([]byte(text))
		if block == nil {
			return "", "", "", refuseConnection("signingKeyUnreadable", "publicKey is a PEM public key or a JWK")
		}
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil && block.Type == "RSA PUBLIC KEY" {
			parsed, err = x509.ParsePKCS1PublicKey(block.Bytes)
		}
		if err != nil {
			return "", "", "", refuseConnection("signingKeyUnreadable", "publicKey is a PEM public key that can't be read")
		}
		key = parsed
	}
	return signingKeyJWK(key)
}

func publicKeyOfJWK(text string) (crypto.PublicKey, error) {
	jwk := map[string]any{}
	if err := json.Unmarshal([]byte(text), &jwk); err != nil {
		return nil, refuseConnection("signingKeyUnreadable", "publicKey is a JWK that can't be read")
	}
	if _, private := jwk["d"]; private {
		return nil, refuseConnection("signingKeyPrivate", "publicKey is a private key: paste the public key, and keep the private key to yourself")
	}
	number := func(name string) *big.Int {
		value, _ := jwk[name].(string)
		bytes, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(value, "="))
		if err != nil || len(bytes) == 0 {
			return nil
		}
		return new(big.Int).SetBytes(bytes)
	}
	switch kty, _ := jwk["kty"].(string); kty {
	case "EC":
		if crv, _ := jwk["crv"].(string); crv != "P-256" {
			return nil, refuseConnection("signingKeyKind", "an EC key is on the P-256 curve, for ES256")
		}
		x, y := number("x"), number("y")
		if x == nil || y == nil {
			return nil, refuseConnection("signingKeyUnreadable", "an EC JWK has x and y")
		}
		return &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, nil
	case "RSA":
		n, e := number("n"), number("e")
		if n == nil || e == nil || !e.IsInt64() {
			return nil, refuseConnection("signingKeyUnreadable", "an RSA JWK has n and e")
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
	}
	return nil, refuseConnection("signingKeyKind", "publicKey is an EC (P-256) or RSA key")
}

// signingKeyJWK checks a key is one an assertion may be signed with and
// gives its algorithm, its JWK and its thumbprint.
func signingKeyJWK(key crypto.PublicKey) (string, string, string, error) {
	encode := func(value *big.Int, size int) string {
		bytes := value.Bytes()
		if size > len(bytes) {
			bytes = append(make([]byte, size-len(bytes)), bytes...)
		}
		return base64.RawURLEncoding.EncodeToString(bytes)
	}
	var algorithm, canonical string
	switch public := key.(type) {
	case *ecdsa.PublicKey:
		if public.Curve != elliptic.P256() || !public.Curve.IsOnCurve(public.X, public.Y) {
			return "", "", "", refuseConnection("signingKeyKind", "an EC key is a point on the P-256 curve, for ES256")
		}
		// RFC 7638: the required members, in order, without spaces.
		algorithm = "ES256"
		canonical = `{"crv":"P-256","kty":"EC","x":"` + encode(public.X, 32) + `","y":"` + encode(public.Y, 32) + `"}`
	case *rsa.PublicKey:
		if public.N.BitLen() < internalConnectionMinRSABits || public.E != 65537 {
			return "", "", "", refuseConnection("signingKeyKind", "an RSA key has at least %d bits and the exponent 65537, for RS256", internalConnectionMinRSABits)
		}
		algorithm = "RS256"
		canonical = `{"e":"` + encode(big.NewInt(int64(public.E)), 0) + `","kty":"RSA","n":"` + encode(public.N, 0) + `"}`
	default:
		return "", "", "", refuseConnection("signingKeyKind", "publicKey is an EC (P-256) or RSA key")
	}
	digest := sha256.Sum256([]byte(canonical))
	return algorithm, canonical, base64.RawURLEncoding.EncodeToString(digest[:]), nil
}

// signingKeyPublic is a kept key's public key, for checking a signature.
func signingKeyPublic(key internalConnectionSigningKey) (crypto.PublicKey, error) {
	return publicKeyOfJWK(key.PublicKey)
}
