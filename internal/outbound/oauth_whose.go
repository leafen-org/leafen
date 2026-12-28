package outbound

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// Account is whose a login is at its service, as the service said it beside
// the tokens: a name to show its person, and what tells two apart.
type Account struct {
	Name    string `json:"name,omitempty"`
	Subject string `json:"subject,omitempty"`
}

// Whose reads it of an ID token, nothing where there is none. The token came
// from the token address itself, by TLS, so who made it needs no other proof
// (OpenID Connect 3.1.3.7), and it opens nothing: it is said to the person who
// logged in, and tells their login from another account's.
func (tokens Tokens) Whose() Account {
	parts, said := strings.Split(tokens.IDToken, "."), struct {
		Issuer   string `json:"iss"`
		Subject  string `json:"sub"`
		Email    string `json:"email"`
		Username string `json:"preferred_username"`
		Name     string `json:"name"`
	}{}
	if len(parts) != 3 {
		return Account{}
	}
	if raw, err := base64.RawURLEncoding.DecodeString(parts[1]); err != nil || json.Unmarshal(raw, &said) != nil {
		return Account{}
	}
	who := Account{Name: meant.OneLine(cmp.Or(said.Email, said.Username, said.Name), 120)}
	if said.Subject != "" {
		digest := sha256.Sum256([]byte(said.Issuer + "\x00" + said.Subject))
		who.Subject = hex.EncodeToString(digest[:])
	}
	return who
}

// Another says two accounts are known, and not the same one.
func (who Account) Another(than Account) bool {
	return who.Subject != "" && than.Subject != "" && who.Subject != than.Subject
}
