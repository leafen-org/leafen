package app

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"unicode"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A server's name, which tells servers apart wherever a person or an agent
// meets more than one: every server gets a friendly alias when it is made
// (a plant, shown in the person's language and in English), and its
// administrators may name it anything later. Names already made from it —
// an agent's connection name, the Tailscale device's — are kept when it is
// renamed; only what the screens show changes.

// serverAliases are the default names, as their English words; every screen
// shows each in the person's language (common:serverAliases), the server too
// (serverAliasWords, generated from the web's words by
// scripts/generate-server-aliases.mjs). Their order picks a server's alias:
// a new one goes at the end, and in common:serverAliases.
var serverAliases = []string{
	"maple", "clover", "acorn", "sprout", "fern", "moss", "willow", "birch",
	"pinecone", "ginkgo", "bamboo", "petal", "dewdrop", "mint", "basil", "olive",
	"tulip", "dandelion", "sunflower", "camellia", "lavender", "daisy", "blossom", "hazel",
}

// serverNameRunes is how long an administrator's name for the server may be.
const serverNameRunes = 40

var errServerNameInvalid = administratorSettingsInvalid("serverName is at most %d characters on one line", serverNameRunes)

// renewServerAlias picks the server's alias from its own number: when the
// migration runs, and for a server made from the fresh schema snapshot.
func renewServerAlias(app core.App) error {
	serverID, err := loadServerID(app)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_server_identity}} SET [[alias]] = {:alias} WHERE [[id]] = 'current'
	`).Bind(map[string]any{"alias": serverAliasFor(serverID)}).Execute()
	return err
}

// serverAliasFor picks the alias a server keeps, from its own number.
func serverAliasFor(serverID string) string {
	digest := sha256.Sum256([]byte(serverID))
	return serverAliases[binary.BigEndian.Uint32(digest[:4])%uint32(len(serverAliases))]
}

// normalizeServerName keeps a name to one line of at most serverNameRunes.
func normalizeServerName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > serverNameRunes || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", errServerNameInvalid
	}
	return name, nil
}

// serverDisplayName is the server's name as an agent reads it: its
// administrators' name, or its alias in English.
func serverDisplayName(name, alias string) string {
	if name != "" {
		return name
	}
	if alias == "" {
		return "Leafen"
	}
	return strings.ToUpper(alias[:1]) + alias[1:]
}

// serverDisplayNameIn is the server's name as a person reads it in a
// language: its administrators' name, or its alias as every screen says it in
// that language — its own words, its base language's (pt for pt-BR), else
// English.
func serverDisplayNameIn(language, name, alias string) string {
	if name == "" {
		if word := serverAliasIn(language, alias); word != "" {
			return word
		}
	}
	return serverDisplayName(name, alias)
}

// serverAliasIn is an alias in a language, as the web says it; "" where
// neither that language nor its base has a word for it.
func serverAliasIn(language, alias string) string {
	if word := serverAliasWords[language][alias]; word != "" {
		return word
	}
	base, _, _ := strings.Cut(language, "-")
	return serverAliasWords[base][alias]
}

// serverNameTyped says whether what a person typed is the server's name: the
// name its administrators gave it, or, where it has none, its alias in
// English or Korean (a screen showing the alias in another language sends
// the alias itself).
func serverNameTyped(app core.App, typed string) (bool, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return false, err
	}
	typed = strings.Join(strings.Fields(typed), " ")
	if typed == "" {
		return false, nil
	}
	if settings.ServerName != "" {
		return typed == settings.ServerName, nil
	}
	alias := settings.ServerAlias
	return alias != "" && (strings.EqualFold(typed, alias) || typed == serverAliasIn(accountLanguageKo, alias)), nil
}

// serverLatinName is the name in plain letters, for names made from it — a
// device's or a connection's: the administrators' name where it has such
// letters, otherwise the alias.
func serverLatinName(name, alias string) string {
	var built strings.Builder
	dash := false
	for _, letter := range strings.ToLower(name) {
		switch {
		case letter >= 'a' && letter <= 'z', letter >= '0' && letter <= '9':
			built.WriteRune(letter)
			dash = false
		case built.Len() > 0 && !dash:
			built.WriteByte('-')
			dash = true
		}
	}
	slug := strings.Trim(built.String(), "-")
	if len(slug) > 30 {
		slug = strings.Trim(slug[:30], "-")
	}
	if slug == "" {
		return alias
	}
	return slug
}
