package messenger

// The changes of administrators' an agent's person isn't asked about, each
// with why. Every other change of an administrator's method asks (AgentAsks):
// one made and not put here or in adminQuestions asks in plain words, so
// forgetting it opens nothing.
var adminUnasked = map[string]string{
	"admin.apps.restrict":                     "keeps an app out; approving it or lifting the restriction, both asked, lets it in again",
	"admin.advisor.archive":                   "puts a piece of advice away, brought back as easily; what it is about stays as it is",
	"admin.advisor.restore":                   "brings a piece of advice back",
	"admin.apps.requests.cancel":              "drops a member's request for an app; they may ask again",
	"admin.barriers.create":                   "keeps people apart; changing or taking the barrier away is asked",
	"admin.conversations.create":              "makes a channel, as any member does",
	"admin.customize.set":                     "the reactions and statuses a workspace suggests",
	"admin.emoji.addAlias":                    "another name for an emoji there is",
	"admin.emoji.rename":                      "an emoji's name, given back as easily",
	"admin.inviteRequests.deny":               "turns a request to invite someone down; nobody comes in",
	"admin.legalHolds.create":                 "keeps what would go; changing or releasing the hold is asked",
	"admin.teams.create":                      "a new, empty workspace of the caller's own",
	"admin.teams.settings.setName":            "how the workspace is named, changed back as easily",
	"admin.teams.settings.setDescription":     "how the workspace describes itself",
	"admin.teams.settings.setIcon":            "how the workspace looks",
	"admin.teams.settings.setDefaultChannels": "where newcomers start; nobody already in moves",
	"admin.settings.addDefaultChannels":       "one more place newcomers start; nobody already in moves",
	"admin.users.unsupportedVersions.export":  "a list of who uses old software, handed to the caller alone",
	// How people log in, and how long a login lasts, is the server's own
	// rule, set on its page: these are refused, whoever calls.
	"admin.auth.policy.assignEntities":  "refused: the server's login rules set it",
	"admin.auth.policy.removeEntities":  "refused: the server's login rules set it",
	"admin.users.session.setSettings":   "refused: the server's login rules set it",
	"admin.users.session.clearSettings": "refused: the server's login rules set it",
	// A channel's properties are an assistant's that reads channels, which the
	// messenger hasn't.
	"admin.conversations.bulkSetProperties":         "refused: a feature the messenger hasn't",
	"admin.conversations.bulkSetExcludeFromSlackAi": "refused: a feature the messenger hasn't",
}
