package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// An ID token's signature, and that of a provider's signed userinfo, is
// checked by the provider's keys at its jwks_uri. They are read as every
// other request to the provider is (auth_provider_reach.go): at the places
// the provider may be reached, for a bounded time and size, following no
// redirect. The token's other claims are checked where its person is read
// (validateProfile).

// authProviderKey is one key of a provider's key set (RFC 7517): an RSA key
// (RFC 7518), or an Ed25519 one (RFC 8037).
type authProviderKey struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
}

// verifySignature checks a token's signature by the key its header names.
func (adapter *authProviderPlatformAdapter) verifySignature(token string) error {
	unverified, _, err := jwt.NewParser().ParseUnverified(token, jwt.MapClaims{})
	if err != nil {
		return err
	}
	kid, _ := unverified.Header["kid"].(string)
	if kid == "" {
		return errors.New("the token names no key")
	}
	key, err := readAuthProviderKey(adapter.ctx, adapter.client, adapter.jwksURL, kid)
	if err != nil {
		return err
	}
	verified, err := jwt.NewParser(jwt.WithValidMethods([]string{key.Alg})).Parse(token, func(*jwt.Token) (any, error) {
		return key.publicKey()
	})
	if err != nil {
		return err
	}
	if !verified.Valid {
		return errors.New("the token's signature doesn't hold")
	}
	return nil
}

// readAuthProviderKey is the key of a provider's key set with an id and the
// algorithm it signs with.
func readAuthProviderKey(ctx context.Context, client *http.Client, jwksURL, kid string) (authProviderKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
	if err != nil {
		return authProviderKey{}, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return authProviderKey{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return authProviderKey{}, fmt.Errorf("the provider's keys answered HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAuthProviderResponseBytes+1))
	if err != nil {
		return authProviderKey{}, err
	}
	if len(body) > maxAuthProviderResponseBytes {
		return authProviderKey{}, errors.New("the provider's keys are too large")
	}
	set := struct {
		Keys []authProviderKey `json:"keys"`
	}{}
	if err := json.Unmarshal(body, &set); err != nil {
		return authProviderKey{}, err
	}
	for _, key := range set.Keys {
		if key.Kid == kid && key.Alg != "" {
			return key, nil
		}
	}
	return authProviderKey{}, fmt.Errorf("the provider has no key %q with its algorithm", kid)
}

// publicKey is the key's public half.
func (key authProviderKey) publicKey() (any, error) {
	decode := func(value string) ([]byte, error) {
		return base64.RawURLEncoding.DecodeString(strings.TrimRight(value, "="))
	}
	switch key.Kty {
	case "RSA":
		modulus, err := decode(key.N)
		if err != nil {
			return nil, err
		}
		exponent, err := decode(key.E)
		if err != nil {
			return nil, err
		}
		e := new(big.Int).SetBytes(exponent)
		if len(modulus) == 0 || !e.IsInt64() || e.Int64() < 2 || e.Int64() > 1<<31-1 {
			return nil, errors.New("the RSA key is malformed")
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: int(e.Int64())}, nil
	case "OKP":
		if key.Crv != "Ed25519" {
			return nil, fmt.Errorf("the key's curve %q isn't Ed25519", key.Crv)
		}
		x, err := decode(key.X)
		if err != nil {
			return nil, err
		}
		if len(x) != ed25519.PublicKeySize {
			return nil, errors.New("the Ed25519 key is malformed")
		}
		return ed25519.PublicKey(x), nil
	}
	return nil, fmt.Errorf("the key's type %q is neither RSA nor OKP", key.Kty)
}
