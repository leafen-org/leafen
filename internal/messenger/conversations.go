package messenger

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/huddle"
	"leafen.org/leafen/internal/messenger/huddle/media"
	"leafen.org/leafen/internal/messenger/nameform"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/signinreturn"
)

// web is the messenger's Web API methods on one server, over its file
// (Service.Data) and its live line.
type web struct {
	service *Service
	live    *realtime.Hub
	loops   loops
	// typing is when each person's typing in each place was last told.
	typing typingTold
	checks account.Checks
	people *people
	now    func() time.Time
	// canvases is where people edit canvases together.
	canvases *canvasRooms
	// lists keeps the lists' versions.
	lists *listKeeper
	// api answers the calls the messenger makes itself, for a workflow's step.
	api *slackapi.API
	// workflows runs the workflows.
	workflows *workflowEngine
	// apps tells the apps what happens, asked at their addresses by appClient.
	apps      *apps
	appClient *http.Client
	// hostedClient is what the code of an app run on the server reaches its
	// outgoing_domains with, and inside the messenger's own handler, which
	// answers what that code asks of the messenger (hosted_fetch.go).
	hostedClient *http.Client
	inside       http.Handler
	insideCounts insideCounts
	// bundles are the places apps' bundles are sent to as they deploy, and
	// cliTickets the Slack CLI's tickets to log in with.
	bundles    uploads
	cliTickets authTickets
	// handed are the windows on their way to a browser window of their own.
	handed handedWindows
	// asking are the people sent to sign in to a service an app works with,
	// and refreshing has each of those tokens got anew by one call at a
	// time, any number of them at once (app_auth_exchange.go).
	asking     authAsking
	returns    *signinreturn.Returns
	refreshing eachInTurn
	// sentWords are what people here said through other servers lately
	// (federation_words.go).
	sentWords sentWords
	// sending are the scheduled messages on their way to other servers.
	sending underway
	// settingMu has a workspace's settings changed one at a time: what is
	// kept is whole, so two at once would put each other's back.
	settingMu sync.Mutex
	// companyGroups keeps up with the server's company groups (idp_groups.go).
	companyGroups *companyGroups
	// signaturesSeen are other servers' signatures taken lately (federation.go).
	signaturesSeen signatures
	// federation sends what happens in channels shared with other servers (federation_sync.go).
	federation *federation
	// previews are the pages read for links' previews lately.
	previews previewsRead
	// profiles are when the profiles of other servers' people were last asked.
	profiles profilesAsked
	// federationRates count the federation's callers by the minute, and
	// tailnetClient reaches a tailnet's shared addresses too, for servers
	// known (federation_guard.go).
	federationRates rates
	tailnetClient   *http.Client
	// requestsRooms and answersRooms are the room other servers' requests and
	// their answers are held in (federation_sizes.go).
	requestsRooms, answersRooms federationRooms
	// imports brings workspaces over from Slack.
	imports *importer
	// dlp looks messages over by the administrators' rules.
	dlp dlpLooking
	// looks looks files and canvases over by them, beside the requests.
	looks *fileLooks
	// bridges join channels to ones on Slack.
	bridges *bridges
	// huddles carries the huddles' sound; one at a time begins or ends (huddleMu).
	huddles  *huddle.Relay
	media    *media.Server
	huddleMu sync.Mutex
	// seenOrigin is the server's address as its last request named it, while
	// the server's own settings name none.
	seenOrigin atomic.Value
	// outbox writes down what goes out to apps and bridges as it comes.
	outbox *outbox
	// autos are the workspaces' automated messages by their keywords.
	autos autoIndexes
	// keeping is whether the hourly clean-up runs; holdsSettled whether what
	// released holds kept was let go of since a hold last changed.
	keeping, holdsSettled atomic.Bool
	// useDays are the days' use the analytics pages put together.
	useDays useDays
}

// reading is a method of a signed-in person that changes nothing the
// messenger keeps, changing one that does.
func reading(run func(context.Context, *slackapi.Call) (slackapi.Result, error)) slackapi.Method {
	return slackapi.Method{Authed: true, Effect: slackapi.Reading, Run: saysWhy(run)}
}

func changing(run func(context.Context, *slackapi.Call) (slackapi.Result, error)) slackapi.Method {
	return slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: saysWhy(run)}
}

// register adds the messenger's methods to its Web API.
func (w *web) register(api *slackapi.API) {
	api.Handle(teamInfoMethod, reading(w.teamInfo))
	api.Handle(teamBillingInfoMethod, reading(w.teamBilling))
	api.Handle("admin.teams.create", changing(w.teamsCreate))
	api.Handle(usersListMethod, reading(w.usersList))
	api.Handle(usersInfoMethod, reading(w.usersInfo))
	api.Handle(usersInfosMethod, reading(w.usersInfos))
	api.Handle(conversationsListMethod, reading(w.conversationsList))
	api.Handle(conversationsInfoMethod, reading(w.conversationsInfo))
	api.Handle(conversationsCreateMethod, changing(w.conversationsCreate))
	api.Handle(conversationsJoinMethod, changing(w.conversationsJoin))
	api.Handle(conversationsMembersMethod, reading(w.conversationsMembers))
	api.Handle(conversationsOpenMethod, changing(w.conversationsOpen))
	api.Handle(conversationsHistoryMethod, reading(w.conversationsHistory))
	api.Handle(conversationsMarkMethod, changing(w.conversationsMark))
	api.Handle(conversationsMarkAllMethod, changing(w.markAll))
	api.Handle(chatPostMessageMethod, changing(w.chatPostMessage))
	api.Handle(clientCountsMethod, reading(w.clientCounts))
	w.registerMore(api)
	w.registerMembers(api)
	w.registerPins(api)
	w.registerScheduled(api)
	w.registerChannels(api)
	w.registerDrafts(api)
	w.registerTodos(api)
	w.registerShare(api)
	w.registerContacts(api)
	w.registerArchive(api)
	w.registerAddToDirect(api)
	w.registerOwnWindows(api)
	w.registerSections(api)
	w.registerActivity(api)
	w.registerDND(api)
	w.registerFiles(api)
	w.registerPublicFiles(api)
	w.registerCanvases(api)
	w.registerLists(api)
	w.registerWorkflows(api)
	w.registerInvites(api)
	w.registerComments(api)
	w.registerItemNotes(api)
	w.registerCanvasReactions(api)
	w.registerApps(api)
	w.registerInteractions(api)
	w.registerAssist(api)
	w.registerOlder(api)
	w.registerHuddles(api)
	w.registerCalls(api)
	w.registerEntities(api)
	w.registerConnections(api)
	w.registerDialogs(api)
	w.registerBridges(api)
	w.registerAppSteps(api)
	w.registerAdminChannels(api)
	w.registerHolds(api)
	w.registerBarriers(api)
	w.registerDLP(api)
	w.registerDiscovery(api)
	w.registerInviteRequests(api)
	w.registerAppApprovals(api)
	w.registerBots(api)
	w.registerEmoji(api)
	w.registerImports(api)
	w.registerAdmin(api)
	w.registerExport(api)
	w.registerTabs(api)
	w.registerSearch(api)
	w.registerProfiles(api)
	w.registerPresence(api)
	w.registerStatuses(api)
	w.registerUsergroups(api)
	w.registerIdPGroups(api)
	w.registerFocus(api)
	api.Handle(chatNotifyAnywayMethod, changing(w.chatNotifyAnyway))
	api.Handle(clientDMsMethod, reading(w.clientDMs))
	api.Handle(usersPrefsGetMethod, reading(w.usersPrefsGet))
	api.Handle(usersThemeGetMethod, reading(w.usersThemeGet))
	api.Handle(usersPrefsSetMethod, changing(w.usersPrefsSet))
	api.Handle(usersPrefsSetNotificationsMethod, changing(w.usersPrefsSetNotifications))
	w.registerPermalink(api)
	w.registerLinks(api)
	w.registerAnalytics(api)
	w.registerAdvisor(api)
	w.registerAnalyticsActivity(api)
	w.registerAnalyticsMetadata(api)
	w.registerAdminAppACL(api)
	w.registerAdminAppConfig(api)
	w.registerAgentSessions(api)
	w.registerAgentChannels(api)
	w.registerAgentViews(api)
	w.registerConnect(api)
	w.registerAppHosting(api)
	w.registerWorkflowPermissions(api)
	w.registerSheets(api)
	w.registerSignIns(api)
	w.registerAccessGroups(api)
	w.registerAutomated(api)
	w.registerSharedCanvases(api)
	w.registerOutsideWorkflows(api)
}

// arg is an argument as words: a number or a yes given as one, as a call in
// JSON gives them, too.
func arg(call *slackapi.Call, name string) string {
	switch value := call.Args[name].(type) {
	case string:
		return strings.TrimSpace(value)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	}
	return ""
}

func flag(call *slackapi.Call, name string) bool {
	switch value := call.Args[name].(type) {
	case bool:
		return value
	case string:
		return value == "true" || value == "1"
	}
	return false
}

// channelType is the Events API's name of a conversation's kind for events.
func channelType(kind string) string {
	return map[string]string{"public": "channel", "private": "group", "im": "im", "mpim": "mpim"}[kind]
}

// conversation is the conversation a call names in its "channel", as its
// caller sees it.
func (w *web) conversation(ctx context.Context, me caller, call *slackapi.Call) (store.Channel, error) {
	id := arg(call, "channel")
	if id == "" {
		return store.Channel{}, slackapi.Refuse("channel_not_found")
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if errors.Is(err, store.ErrNotFound) {
		return channel, slackapi.Refuse("channel_not_found")
	}
	if err == nil && !call.MayIn(channel.Kind) {
		return channel, slackapi.Refuse("missing_scope")
	}
	return channel, err
}

// mostChannelName is how long a channel's name may be.
const mostChannelName = 80

// channelNameRule is what a channel's name may hold: lower-case letters of any
// script, digits, hyphens and underscores, at most 80.
var channelNameRule = regexp.MustCompile(`^[` + nameform.Lower + `_-]+$`)

// channelName is the name a call gives a channel.
func channelName(call *slackapi.Call) (string, error) {
	name := arg(call, "name")
	switch {
	case name == "":
		return "", slackapi.Refuse("invalid_name_required")
	case utf8.RuneCountInString(name) > mostChannelName:
		return "", slackapi.Refuse("invalid_name_maxlength")
	case !channelNameRule.MatchString(name):
		return "", slackapi.Refuse("invalid_name_specials")
	}
	return name, nil
}

// conversationsCreate makes a channel as its caller may: a public one only
// where their kind of account may make one — by this method or any way that
// makes one through it, as a code channel started from a public channel's
// message.
func (w *web) conversationsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.makeConversation(ctx, call, true, false)
}

// makeConversation makes a channel; byKind asks the caller's kind of
// account whether they may make a public one, which an administrator's own
// tool (admin.conversations.create) doesn't. A code channel (code) is named
// as its session is (agent_channel_name.go), beside others of the same
// name, and begins with no line of its maker coming in. That tool's org_wide
// makes it the whole organization's, whose people are told of it once.
func (w *web) makeConversation(ctx context.Context, call *slackapi.Call, byKind, code bool) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// team_id is the workspace to make it in, one the caller is in (the
	// first when none is given, and an app's token makes it where the app is
	// installed).
	place := me.workspace
	if team := arg(call, "team_id"); team != "" && me.app == "" && me.bot == "" {
		found, ok := me.in(team)
		if !ok {
			return nil, slackapi.Refuse("team_access_not_granted")
		}
		place = found
	}
	kind := "public"
	if flag(call, "is_private") {
		kind = "private"
	} else if byKind {
		there := me
		there.workspace = place
		if err := w.accountMay(ctx, there, "create_public_channel"); err != nil {
			return nil, err
		}
	}
	name := arg(call, "name")
	if !code {
		if name, err = channelName(call); err != nil {
			return nil, err
		}
		if taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, name, []string{place.ID}, 0); err != nil {
			return nil, err
		} else if taken {
			return nil, slackapi.Refuse("name_taken")
		}
	}
	now := w.now()
	var made store.Made
	var joined int64
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		made, err = writer.Conversation(store.Conversation{
			Kind: kind, Org: me.workspace.Org, Workspaces: []string{place.ID}, Name: name,
			CreatedBy: me.user.PK, At: now, Members: []int64{me.user.PK},
		})
		if err != nil {
			return err
		}
		if !byKind && !code && flag(call, "org_wide") {
			if err := writer.PlaceChannel(made.PK, nil, true); err != nil {
				return err
			}
		}
		// Who makes a channel manages it.
		if err := writer.SetManager(made.PK, me.user.PK, true, now.Unix()); err != nil || code {
			return err
		}
		joined, err = writer.Post(store.Message{Conversation: made.PK, User: me.user.PK, Subtype: "channel_join", At: now})
		if err != nil {
			return err
		}
		return writer.ReadUpTo([]store.ReadPosition{{Conversation: made.PK, User: me.user.PK, TS: joined}})
	})
	if err != nil {
		return nil, err
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, made.ID)
	if err != nil {
		return nil, err
	}
	object := conversationObject(me, channel, nil)
	if kind == "public" {
		w.tellChannel(ctx, me, channel, realtime.Event{"type": "channel_created", "channel": map[string]any{
			"id": made.ID, "name": name, "created": channel.CreatedAt, "creator": me.user.ID, "context_team_id": place.ID,
		}})
	}
	if !code {
		w.sendMessage(ctx, me, channel, joinMessage(me.user.ID, joined))
	}
	return slackapi.Answer(conversationsChannelAnswer{Channel: object}), nil
}

func joinMessage(user string, ts int64) map[string]any {
	return map[string]any{"type": "message", "subtype": "channel_join", "user": user, "text": "", "ts": store.TS(ts)}
}

func (w *web) conversationsJoin(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind != "public" {
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	}
	if channel.Archived {
		return nil, slackapi.Refuse("is_archived")
	}
	now := w.now()
	until, err := joinUntil(call, now)
	if err != nil {
		return nil, err
	}
	if channel.IsMember {
		if channel.TemporaryUntil > 0 && until == 0 {
			return w.keepMembership(ctx, me, channel)
		}
		return w.joinedAnswer(ctx, me, channel, true)
	}
	// A frontline member joins none — one shared with another organization
	// neither — an administrator adds them.
	if err := w.frontlineKept(ctx, me, "user_is_restricted"); err != nil {
		return nil, err
	}
	if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		if channel, err = w.addPeople(ctx, me, channel, []store.Person{{PK: me.user.PK, ID: me.user.ID, RealName: me.account.Name}}); err != nil {
			return nil, err
		}
		return w.joinedAnswer(ctx, me, channel, false)
	}
	var joined int64
	shown, err := joinLinesShown(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.Join(channel.PK, me.user.PK, now); err != nil {
			return restrictedRefusal(err)
		}
		if until > 0 {
			// Joined for a while: no line in the channel.
			return writer.SetLeaveAt(channel.PK, me.user.PK, until)
		}
		if said, err := writer.JoinLineSaid(channel.PK, true, shown); err != nil || !said {
			return err
		}
		joined, err = writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, Subtype: "channel_join", At: now})
		if err != nil {
			return err
		}
		return writer.ReadUpTo([]store.ReadPosition{{Conversation: channel.PK, User: me.user.PK, TS: joined}})
	})
	if err != nil {
		return nil, err
	}
	channel, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID)
	if err != nil {
		return nil, err
	}
	if joined > 0 {
		w.sendMessage(ctx, me, channel, joinMessage(me.user.ID, joined))
	}
	w.canvases.recheckPerson(me.user.PK)
	w.personJoined(ctx, me, me.user.ID, channel)
	// Its members hear who joined, the joiner's other windows among them,
	// as when someone is added.
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "member_joined_channel", "user": me.user.ID, "channel": channel.ID,
			"channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID})
	}
	return w.joinedAnswer(ctx, me, channel, false)
}
