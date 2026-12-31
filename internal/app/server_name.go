package app

import (
	"crypto/sha256"
	"encoding/binary"
	"slices"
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
	"rose", "lily", "violet", "orchid", "lotus", "jasmine", "magnolia", "peony",
	"azalea", "rhododendron", "lilac", "marigold", "cosmos", "zinnia", "begonia",
	"dahlia", "freesia", "gardenia", "hibiscus", "hydrangea", "primrose", "snowdrop",
	"carnation", "chrysanthemum", "crocus", "cyclamen", "gerbera", "gladiolus",
	"hyacinth", "iris", "lupine", "pansy", "petunia", "poinsettia", "chamomile",
	"edelweiss", "forsythia", "anemone", "aster", "mimosa", "nasturtium", "wisteria",
	"plumeria", "cornflower", "clematis", "geranium", "amaryllis", "daffodil",
	"snapdragon", "bellflower", "balsam", "canola", "buckwheat", "reed", "mugwort",
	"thistle", "cattail", "foxtail", "daylily", "hosta", "hollyhock", "celosia",
	"portulaca", "dianthus", "gypsophila", "honeysuckle", "osmanthus", "daphne",
	"yarrow", "echinacea", "verbena", "ranunculus", "lisianthus", "statice",
	"alstroemeria", "protea", "bougainvillea", "gentian", "anthurium", "calla",
	"marguerite", "fuchsia", "allium", "delphinium", "phlox", "safflower", "wildflower",
	"bouquet", "oak", "pine", "cedar", "spruce", "fir", "cypress", "larch", "yew",
	"elm", "beech", "chestnut", "walnut", "poplar", "aspen", "alder", "linden",
	"sycamore", "metasequoia", "baobab", "acacia", "eucalyptus", "banyan", "palm",
	"mangrove", "holly", "laurel", "boxwood", "hawthorn", "rowan", "juniper",
	"camphor", "teak", "mahogany", "ebony", "sandalwood", "jacaranda", "zelkova",
	"paulownia", "mulberry", "tamarind", "cherry", "plum", "apricot", "peach",
	"pear", "persimmon", "quince", "jujube", "pomegranate", "yuzu", "tangerine",
	"lemon", "lime", "grapefruit", "grape", "kiwi", "melon", "watermelon", "strawberry",
	"blueberry", "cranberry", "banana", "coconut", "pineapple", "papaya", "mango",
	"avocado", "guava", "lychee", "kumquat", "fig", "loquat", "durian", "dragonfruit",
	"mangosteen", "nectarine", "jackfruit", "rambutan", "pomelo", "goji", "schisandra",
	"almond", "pistachio", "pecan", "cashew", "macadamia", "peanut", "vanilla",
	"cinnamon", "nutmeg", "pepper", "ginger", "garlic", "saffron", "cardamom",
	"cumin", "paprika", "chili", "mustard", "wasabi", "sesame", "perilla", "licorice",
	"ginseng", "stevia", "catnip", "fennel", "tarragon", "marjoram", "oregano",
	"thyme", "sage", "parsley", "cilantro", "dill", "lemongrass", "chive", "onion",
	"herb", "rosemary", "carrot", "potato", "pumpkin", "cucumber", "eggplant",
	"tomato", "lettuce", "cabbage", "spinach", "celery", "broccoli", "kale",
	"turnip", "beet", "artichoke", "asparagus", "okra", "zucchini", "burdock",
	"arugula", "watercress", "kohlrabi", "pea", "bean", "lentil", "chickpea",
	"corn", "wheat", "barley", "rice", "oat", "sorghum", "rye", "quinoa", "cotton",
	"cactus", "aloe", "agave", "yucca", "mistletoe", "papyrus", "ivy", "vine",
	"grass", "bud", "seedling", "sapling", "twig", "tendril", "catkin", "nectar",
	"seed", "sepal", "resin", "bulb", "stem", "orange", "coffee", "shallot",
	"angelica", "kudzu", "bonsai", "sedum", "purslane", "chicory", "taro", "cassava",
	"sugarcane", "anise", "allspice", "turmeric", "rooibos", "lobelia", "agapanthus",
	"lantana", "kalanchoe", "strelitzia",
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
	`).Bind(map[string]any{"alias": serverAliasFor(serverID, nil)}).Execute()
	return err
}

// serverAliasFor picks the alias a server keeps, from its own number: one of
// the default names but those in avoid, while any is left.
func serverAliasFor(serverID string, avoid map[string]bool) string {
	candidates := slices.DeleteFunc(slices.Clone(serverAliases), func(alias string) bool { return avoid[alias] })
	if len(candidates) == 0 {
		candidates = serverAliases
	}
	digest := sha256.Sum256([]byte(serverID))
	return candidates[binary.BigEndian.Uint32(digest[:4])%uint32(len(candidates))]
}

// maxKnownServerAliases is as many known servers' aliases as a first setup
// reads: more than there are, and bounded.
const maxKnownServerAliases = 1024

// avoidKnownServerAliases picks the server's alias again as its first
// administrator is made, where the device setting it up already shows
// another server it knows by that alias (known: the aliases of the servers
// it knows), so two servers one person uses aren't called the same in its
// switcher and server lists. A name its administrators gave it stays, and so
// does an alias the device doesn't know; the setup screens before don't show
// it, and once the server is set up its alias stays — people know it by it.
func avoidKnownServerAliases(txApp core.App, known []string) error {
	if len(known) == 0 {
		return nil
	}
	settings, err := loadAdministratorSettings(txApp)
	if err != nil {
		return err
	}
	avoid := map[string]bool{}
	for _, alias := range known[:min(len(known), maxKnownServerAliases)] {
		avoid[alias] = true
	}
	if settings.ServerName != "" || !avoid[settings.ServerAlias] {
		return nil
	}
	serverID, err := loadServerID(txApp)
	if err != nil {
		return err
	}
	alias := serverAliasFor(serverID, avoid)
	if alias == settings.ServerAlias {
		return nil
	}
	_, err = txApp.DB().NewQuery(`
		UPDATE {{leafen_server_identity}} SET [[alias]] = {:alias} WHERE [[id]] = 'current'
	`).Bind(map[string]any{"alias": alias}).Execute()
	return err
}

// normalizeServerName keeps a name to one line of at most serverNameRunes.
func normalizeServerName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > serverNameRunes || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", errServerNameInvalid
	}
	return name, nil
}

// serverDisplayName is the server's name with no reader's language known: its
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
	// As a keyboard types it (typed_name.go).
	if settings.ServerName != "" {
		return typedNameMatches(typed, settings.ServerName), nil
	}
	alias := settings.ServerAlias
	return alias != "" && (typedNameMatches(typed, alias) || typedNameMatches(typed, serverAliasIn(accountLanguageKo, alias))), nil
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
