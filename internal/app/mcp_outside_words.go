package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// For a day after an agent's connection read what came from outside
// (outside_reads.go), what a call of it would send outside — a web address
// read, an outside service's tool, a webhook, a button that sends, a message
// where people of elsewhere read along — waits for its person's yes, though
// they handed it everything without asking: the words it follows may be
// someone else's. The question says every place it goes to, whole, and a yes
// is to those places alone, for a day: the same place isn't asked again, and
// another, by one letter, is.
//
// Whatever sends outside says so where it is about to, once all else about
// the call is right (goesOutside). It is refused there with nothing done, and
// the one place every refusal is answered (writeAPIErrorWithReference), or
// every tool's answer goes through (mcpAsksBeforeOutside), says the question
// in the refusal's place. One that forgot to be asked about is refused, never
// sent.

// outsideAskDay is how long a yes to a place holds, from when it was given.
const outsideAskDay = 24 * time.Hour

// The kinds of place, each a name of its own.
const (
	outsideWebhook = "webhook"
	outsideWeb     = "web"
	outsideMail    = "mail"
	outsideTalk    = "talk"
	outsideTool    = "tool"
)

const outsideAskPrefix = "outside:"

// outsidePlace names one place outside for a day's yes: the call and every
// bit of where it goes, so a yes to one address is never one to another.
func outsidePlace(kind, tool string, places []string) string {
	canonical, _ := json.Marshal(slices.Sorted(slices.Values(places)))
	digest := sha256.Sum256([]byte(kind + "\x00" + tool + "\x00" + string(canonical)))
	return outsideAskPrefix + kind + ":" + hex.EncodeToString(digest[:])
}

// outsideGoing is one place a call sends to: the outside service it is of
// ("" for one of Leafen's own), what is called there, the place as it is
// matched, and as its person reads it, whole.
type outsideGoing struct {
	Kind, ServiceID, Tool string
	Places                []string
	Says                  mcpWords
	// named says no route told what goes there: only the address was read in
	// the request (goesWhereNamed), so a yes to send there any way is to it too.
	named bool
}

func outsideGoingTo(kind string, words mcpWords, address string) outsideGoing {
	return outsideGoing{Kind: kind, Places: []string{address}, Says: mcpWords{fmt.Sprintf(words[0], address), fmt.Sprintf(words[1], address)}}
}

// goesToWeb is an address the server asks: whoever keeps it reads all of it.
func goesToWeb(address string) outsideGoing {
	return outsideGoingTo(outsideWeb, outsideSaysWeb, address)
}

// goesToWebhook is an address events or a button's words are sent to.
func goesToWebhook(address string) outsideGoing {
	return outsideGoingTo(outsideWebhook, outsideSaysWebhook, address)
}

// goesToMail is a mail address, however its letters' case is.
func goesToMail(address string) outsideGoing {
	return outsideGoingTo(outsideMail, outsideSaysMail, strings.ToLower(strings.TrimSpace(address)))
}

// errGoesOutside is a call that would send outside and waits for its person.
var errGoesOutside = errors.New("goes outside, which its person is asked about first")

// outsideTurn is one call of an agent's connection that may be asked about:
// what a yes to it is bound to, and what it would send outside, once found.
type outsideTurn struct {
	app       core.App
	authority mcpAuthority
	// inputHash is the call's, and preview the call as it is kept.
	inputHash, preview string
	// tool is the tool called, "" for a request of its own, whose answer
	// says the question itself.
	tool string
	// passOn says how the agent passes a yes on.
	passOn func(id string) string
	// settled says all the call's jobs would send was asked about as it came
	// in (settleOutside).
	settled bool
	// way is what the call came by where that isn't the agent's connection:
	// there is no one to ask, so what would wait is refused (outside_made_ways.go).
	way madeWayKind

	mu     sync.Mutex
	goings []outsideGoing
	// gathers says the places the call would send to are kept as they are
	// found, in gathered, for one question of them all (gatherOutside).
	gathers  bool
	gathered []outsideGoing
	// told are the places a question of another kind told, said yes to by this
	// very call: its handler doesn't ask about them once more.
	told []outsideGoing
}

// tell keeps the places a question the call got its yes to told in full.
func (turn *outsideTurn) tell(goings ...outsideGoing) {
	if turn == nil {
		return
	}
	turn.mu.Lock()
	defer turn.mu.Unlock()
	turn.told = append(turn.told, goings...)
}

func (turn *outsideTurn) toldOf(going outsideGoing) bool {
	if turn == nil {
		return false
	}
	turn.mu.Lock()
	defer turn.mu.Unlock()
	if going.shows() && len(going.Places) > 0 && !slices.ContainsFunc(going.Places, func(place string) bool {
		return !slices.ContainsFunc(turn.told, func(told outsideGoing) bool { return told.shows() && slices.Contains(told.Places, place) })
	}) {
		return true
	}
	return slices.ContainsFunc(turn.told, func(told outsideGoing) bool {
		sends := func(kind string) bool { return kind == outsideWeb || kind == outsideWebhook }
		return told.ServiceID == going.ServiceID && told.Tool == going.Tool && (told.Kind == going.Kind || sends(told.Kind) && sends(going.Kind)) &&
			slices.Equal(slices.Sorted(slices.Values(told.Places)), slices.Sorted(slices.Values(going.Places)))
	})
}

// hold keeps what the call waits on; several of its reads may at once.
func (turn *outsideTurn) hold(goings []outsideGoing) {
	turn.mu.Lock()
	defer turn.mu.Unlock()
	turn.goings = goings
}

type outsideTurnKey struct{}

func outsideTurnOf(ctx context.Context) *outsideTurn {
	if ctx == nil {
		return nil
	}
	turn, _ := ctx.Value(outsideTurnKey{}).(*outsideTurn)
	return turn
}

// goesOutside is asked right before a call sends to these places: nil to go
// on, else the call goes back with it, nothing done. app is the call's own,
// or one of its transactions, by which its connection is known.
func goesOutside(app core.App, goings ...outsideGoing) error {
	connection := pageHistoryConnectionOf(app)
	if connection.agent == "" || len(goings) == 0 || connection.job && connection.settled {
		return nil
	}
	turn := connection.outside
	if turn == nil && connection.way != "" {
		turn = &outsideTurn{way: connection.way}
	}
	return heldOutside(app, connection.agent, turn, goings)
}

// settleOutside is goesOutside for a call that has a job do what it asks: said
// yes to, the job isn't stopped where it does it, long after the call that
// could have asked was answered.
func settleOutside(app core.App, goings ...outsideGoing) error {
	if err := goesOutside(app, goings...); err != nil {
		return err
	}
	if turn := pageHistoryConnectionOf(app).outside; turn != nil {
		turn.settled = true
	}
	return nil
}

// readsOutsideHeld says whether what app's call sends outside is asked about:
// an agent's, within a day of reading what came from outside.
func readsOutsideHeld(app core.App) (bool, error) {
	connection := pageHistoryConnectionOf(app)
	if connection.agent == "" || connection.job && connection.settled {
		return false, nil
	}
	_, holds, err := outsideReadOf(app, connection.agent)
	return holds, err
}

// toolGoesOutside is goesOutside for a tool that sends by itself.
func toolGoesOutside(ctx context.Context, app core.App, authority mcpAuthority, goings ...outsideGoing) error {
	if len(goings) == 0 {
		return nil
	}
	return heldOutside(app, authority.ConnectionID, outsideTurnOf(ctx), goings)
}

func heldOutside(app core.App, connectionID string, turn *outsideTurn, goings []outsideGoing) error {
	asked, _, err := askedOutside(app, connectionID, turn, goings)
	if err != nil || len(asked) == 0 {
		return err
	}
	if turn != nil && turn.way != "" {
		return turn.way.refusesSending()
	} else if turn != nil {
		turn.hold(asked)
	}
	return errGoesOutside
}

// askedOutside are those of the places the connection is to be asked about,
// and those it has a yes to: neither for one that read nothing from outside.
func askedOutside(app core.App, connectionID string, turn *outsideTurn, goings []outsideGoing) (asked, allows []outsideGoing, err error) {
	if _, holds, err := outsideReadOf(app, connectionID); err != nil || !holds {
		return nil, nil, err
	}
	reach, err := connectionReachName(app, connectionID)
	if err != nil {
		return nil, nil, err
	}
	for _, going := range goings {
		if turn.toldOf(going) {
			continue
		}
		allowed, err := goingAllowed(app, connectionID, reach, going)
		if err != nil {
			return nil, nil, err
		}
		same := func(other outsideGoing) bool {
			return other.ServiceID == going.ServiceID && other.name(reach) == going.name(reach)
		}
		if allowed {
			allows = append(allows, going)
			continue
		}
		at := slices.IndexFunc(asked, same)
		if at < 0 {
			asked = append(asked, going)
			continue
		}
		// One place, said for each thing that sends there: a button's own step and an automation it sets off.
		for language, says := range going.Says {
			if !strings.Contains(asked[at].Says[language], says) {
				asked[at].Says[language] += "\n" + says
			}
		}
	}
	return asked, allows, nil
}

// goingAllowed says whether a yes to a place, for the connection as far as it
// reaches now, still holds.
func goingAllowed(app core.App, connectionID, reach string, going outsideGoing) (bool, error) {
	names := []any{going.name(reach)}
	if going.named && going.Kind == outsideWeb {
		hook := going
		hook.Kind = outsideWebhook
		names = append(names, hook.name(reach))
	}
	allowed := 0
	err := app.DB().Select("COUNT(*)").From("leafen_mcp_service_approvals").Where(dbx.And(
		dbx.HashExp{"service_id": going.ServiceID, "connection_id": connectionID}, dbx.In("tool", names...),
		dbx.NewExp("[[allow_until]] > {:now}", dbx.Params{"now": time.Now().UnixMilli()}),
	)).Row(&allowed)
	return allowed > 0, err
}

// name is the place as a yes to it is kept: for the connection as far as it
// reaches now, so one given another reach asks again.
func (going outsideGoing) name(reach string) string {
	return outsidePlace(going.Kind, going.Tool, going.Places) + ":" + reach
}

// connectionReachName names what a connection may do and where, as it is now.
func connectionReachName(app core.App, connectionID string) (string, error) {
	reach := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[access_scope]] || '/' || [[all_workspaces]] || '/' || [[all_pages]] || '/' || [[page_ids]] || '/'
			|| CASE WHEN [[all_workspaces]] = 1 THEN '' ELSE COALESCE((SELECT group_concat([[workspace_id]]) FROM (SELECT [[workspace_id]]
				FROM {{leafen_mcp_connection_workspaces}} WHERE [[connection_id]] = {:id} ORDER BY [[workspace_id]])), '') END
		FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": connectionID}), &reach); err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(reach))
	return hex.EncodeToString(digest[:8]), nil
}

// outsideAskID is a question's: each of its places waits under it.
var outsideAskID = regexp.MustCompile(`^[A-Za-z0-9]{24}$`)

// ask is the question the call waits on, asked again with the same places by
// the same call as long as it waits: its ID and words.
func (turn *outsideTurn) ask(app core.App) (string, int64, personAsk, error) {
	reach, err := connectionReachName(app, turn.authority.ConnectionID)
	if err != nil {
		return "", 0, personAsk{}, err
	}
	question, err := turn.question(app)
	if err != nil {
		return "", 0, personAsk{}, err
	}
	names := []string{}
	for _, going := range turn.goings {
		names = append(names, going.ServiceID+"\x00"+going.name(reach))
	}
	slices.Sort(names)
	id, expiresAt := "", int64(0)
	err = app.RunInTransaction(func(txApp core.App) error {
		waiting := []struct {
			ID        string `db:"id"`
			ServiceID string `db:"service_id"`
			Tool      string `db:"tool"`
			ExpiresAt int64  `db:"expires_at"`
		}{}
		now := time.Now()
		if err := queryAll(txApp.DB().NewQuery(`SELECT [[id]], [[service_id]], [[tool]], [[expires_at]] FROM {{leafen_mcp_service_approvals}}
			WHERE [[person_id]] = {:person} AND [[connection_id]] = {:connection} AND [[input_hash]] = {:input} AND [[status]] = 'pending'
				AND [[expires_at]] > {:now} AND [[tool]] LIKE '`+outsideAskPrefix+`%' ORDER BY [[id]]`).Bind(turn.params(dbx.Params{"now": now.UnixMilli()})), &waiting); err != nil {
			return err
		}
		groups := map[string][]string{}
		for _, row := range waiting {
			group, _, _ := strings.Cut(row.ID, ".")
			groups[group] = append(groups[group], row.ServiceID+"\x00"+row.Tool)
		}
		for _, row := range waiting {
			group, _, _ := strings.Cut(row.ID, ".")
			if slices.Equal(slices.Sorted(slices.Values(groups[group])), names) {
				id, expiresAt = group, row.ExpiresAt
				return nil
			}
		}
		id, expiresAt = security.RandomString(24), now.Add(mcpServiceApprovalSeconds*time.Second).UnixMilli()
		for index, going := range turn.goings {
			if _, err := txApp.DB().Insert("leafen_mcp_service_approvals", dbx.Params{
				"id": fmt.Sprintf("%s.%d", id, index), "service_id": going.ServiceID, "person_id": turn.authority.owner(),
				"connection_id": turn.authority.ConnectionID, "tool": going.name(reach), "input_hash": turn.inputHash,
				"preview": appOneLine(turn.preview, 600), "status": "pending", "created": now.UnixMilli(), "expires_at": expiresAt,
			}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
	return id, expiresAt, question, err
}

func (turn *outsideTurn) params(extra dbx.Params) dbx.Params {
	extra["person"], extra["connection"], extra["input"] = turn.authority.owner(), turn.authority.ConnectionID, turn.inputHash
	return extra
}

// passYes takes a yes passed on with the call it was to: each place the
// question named is allowed for a day. false is no such question of this
// call waiting, which another asking may know.
func (turn *outsideTurn) passYes(app core.App, id string) (bool, error) {
	if id = strings.TrimSpace(id); !outsideAskID.MatchString(id) {
		return false, nil
	}
	now := time.Now()
	result, err := app.DB().NewQuery(`UPDATE {{leafen_mcp_service_approvals}} SET [[status]] = 'used', [[decided_at]] = {:now}, [[used_at]] = {:now},
			[[allow_until]] = {:until} WHERE [[id]] LIKE {:id} || '.%' AND [[person_id]] = {:person} AND [[connection_id]] = {:connection}
			AND [[input_hash]] = {:input} AND [[status]] = 'pending' AND [[expires_at]] > {:now} AND [[tool]] LIKE '` + outsideAskPrefix + `%'`).
		Bind(turn.params(dbx.Params{"id": id, "now": now.UnixMilli(), "until": now.Add(outsideAskDay).UnixMilli()})).Execute()
	if err != nil {
		return false, err
	}
	allowed, err := result.RowsAffected()
	return allowed > 0, err
}

// beginOutsideTurn is where a key's request comes in: one an agent's
// connection makes within a day of reading what came from outside is noted,
// with the yes it passes on taken. A request inside a tool's call is that
// call's.
func beginOutsideTurn(event *core.RequestEvent, key userKeyAuthority) (*outsideTurn, error) {
	if key.ofApp() || key.personApp() || key.pagePlugin() || key.AppAccount {
		return nil, nil
	}
	if turn := outsideTurnOf(event.Request.Context()); turn != nil {
		return turn, nil
	}
	if _, holds, err := outsideReadOf(event.App, key.ConnectionID); err != nil || !holds {
		return nil, err
	}
	var body []byte
	if media, _, _ := mime.ParseMediaType(event.Request.Header.Get("Content-Type")); media == "application/json" || media == "application/x-www-form-urlencoded" {
		read, err := readUserKeyBody(event.Request)
		if err != nil {
			return nil, err
		}
		body = nativeBodyAsSent(event, read)
	}
	passed := strings.TrimSpace(event.Request.Header.Get(userKeyConfirmationHeader))
	preview := event.Request.Method + " " + strings.TrimPrefix(event.Request.URL.RequestURI(), apiRoot)
	if len(body) > 0 {
		preview += "\n" + mcpActionHideSecrets(string(bytes.ToValidUTF8(body, nil)))
	}
	turn := &outsideTurn{app: event.App, authority: mcpActionAuthority(event, key), inputHash: userKeyRequestHash(event, body), preview: preview,
		passOn: func(id string) string {
			if key.MCP != nil {
				return "call leafen_call again with the same request and confirmation set to " + id + "."
			}
			return "send the same request again with the " + userKeyConfirmationHeader + " header set to " + id + "."
		}}
	if taken, err := turn.passYes(event.App, passed); err != nil {
		return nil, err
	} else if taken {
		// This question's yes, and no other's the route may ask.
		event.Request.Header.Del(userKeyConfirmationHeader)
	}
	return turn, nil
}

// answerGoesOutside answers a request refused where it would have sent
// outside with the question it waits on; false for any other refusal. One
// inside a tool's call is refused, and the tool's answer says the question.
func answerGoesOutside(event *core.RequestEvent) (bool, error) {
	if event == nil || event.Request == nil {
		return false, nil
	}
	turn := outsideTurnOf(event.Request.Context())
	if turn == nil || turn.tool != "" || len(turn.goings) == 0 {
		return false, nil
	}
	id, expiresAt, ask, err := turn.ask(event.App)
	turn.goings = nil
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't ask the person.", err)
	}
	message := personAskConversation(ask, turn.passOn(id))
	request, _, _ := strings.Cut(turn.preview, "\n")
	return true, event.JSON(http.StatusPreconditionRequired, mcpActionApprovalAnswer{
		Error: errorBody{Code: errorCodeUserKeyApprovalRequired, Message: message, Reference: newDiagnosticReference()},
		Approval: mcpActionApprovalPending{ApprovalID: id, ExpiresAt: expiresAt, Operation: request, Family: "outside",
			Request: request, Ask: ask, Message: message},
	})
}

// outsideKinds are the kinds of what a connection's switch asks about
// (mcpAskedKinds) that give people elsewhere what is here, or send it there:
// after reading what came from outside these are asked though the connection
// was handed everything, each time, with no hour.
var outsideKinds = map[string]bool{"sharing": true, "members": true, "organization": true, "move": true, "backups": true, "standby": true}

// mcpConnectionAsks says whether a connection waits for its person before an
// action of this kind, and whether that is for what it read from outside.
func mcpConnectionAsks(app core.App, connectionID, kind string) (asks, outside bool, err error) {
	if asks, err = mcpTokenAsksAction(app, connectionID); err != nil || !outsideKinds[kind] {
		return asks, false, err
	}
	_, outside, err = outsideReadOf(app, connectionID)
	return asks || outside, outside, err
}

// askedAfterOutside has a question that is asked anyway say what the
// connection read from outside, and not that it asks for how it is set: it
// would, handed everything too. One that can't say all of whom it is about isn't
// asked (refusesUntold).
func askedAfterOutside(app core.App, authority mcpAuthority, ask personAsk) (personAsk, error) {
	read, _, err := outsideReadOf(app, authority.ConnectionID)
	if err != nil {
		return ask, err
	}
	for _, why := range []mcpWords{mcpActionAskWhy, mcpActionAskWhyAgent} {
		ask.Effect = strings.TrimSpace(strings.TrimSuffix(ask.Effect, why.in(ask.Language)))
	}
	ask.ForHour = ""
	if ask.counted {
		return ask, refusesUntold()
	} else if err := untold(ask.Question); err != nil {
		return ask, err
	}
	ask.Question += "\n" + outsideReadSaid(app, read.ThingID, authority.owner(), ask.Language)
	return ask, nil
}

// outsideYesArguments are the arguments tools take a person's yes by.
var outsideYesArguments = []string{"confirmation", "approval"}

// mcpAsksBeforeOutside is every tool's call but leafen_call of an operation,
// whose request asks for itself: the yes it passes on taken, and its answer
// the question where it was held as it would have sent outside.
func mcpAsksBeforeOutside(app core.App, readOnly func() map[string]bool) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			call, isCall := request.(*mcp.CallToolRequest)
			if method != "tools/call" || !isCall || call.Params == nil || call.Params.Name == "leafen_call" {
				return next(ctx, method, request)
			}
			authority, err := mcpAuthorityFromContext(ctx)
			if err != nil {
				return next(ctx, method, request)
			}
			if _, holds, err := outsideReadOf(app, authority.ConnectionID); err != nil {
				return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err)), nil
			} else if !holds {
				return next(ctx, method, request)
			}
			turn, err := beginToolOutsideTurn(ctx, app, authority, call)
			if err != nil {
				return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err)), nil
			}
			result, err := mcp.Result(nil), error(nil)
			if named, namedErr := toolGoesWhereNamed(app, authority, call, readOnly()[call.Params.Name]); errors.Is(namedErr, errTooManyPlaces) {
				return serviceAgentToolRefusal(namedErr), nil
			} else if namedErr != nil {
				return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, namedErr)), nil
			} else if err = toolGoesOutside(context.WithValue(ctx, outsideTurnKey{}, turn), app, authority, named...); err == nil {
				result, err = next(context.WithValue(ctx, outsideTurnKey{}, turn), method, request)
			} else if !errors.Is(err, errGoesOutside) {
				return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err)), nil
			}
			if len(turn.goings) == 0 {
				return result, err
			}
			id, _, ask, err := turn.ask(app)
			if refused := mcpRefusalOf(err); refused != nil {
				return serviceAgentToolRefusal(refused), nil
			} else if err != nil {
				return serviceAgentToolRefusal(failedBecause(errMCPToolFailed, err)), nil
			}
			return serviceAgentToolRefusal(mcpConfirmationNeeded("%s", personAskConversation(ask, turn.passOn(id)))), nil
		}
	}
}

// mcpPassedYesKey holds the yes leafen_call passes on to the tool it runs.
type mcpPassedYesKey struct{}

// beginToolOutsideTurn is one tool's call as it comes in, any yes it passes
// on taken and out of its arguments.
func beginToolOutsideTurn(ctx context.Context, app core.App, authority mcpAuthority, call *mcp.CallToolRequest) (*outsideTurn, error) {
	tool, arguments := call.Params.Name, map[string]any{}
	// dropped read: arguments that aren't an object are the tool's to refuse
	_ = json.Unmarshal(call.Params.Arguments, &arguments)
	passed, argument := "", ""
	if given, _ := ctx.Value(mcpPassedYesKey{}).(string); given != "" {
		passed = given
	}
	for _, name := range outsideYesArguments {
		if given, _ := arguments[name].(string); given != "" && outsideAskID.MatchString(strings.TrimSpace(given)) {
			passed, argument = given, name
		}
	}
	turn := &outsideTurn{app: app, authority: authority, tool: tool}
	without := arguments
	if argument != "" {
		without = map[string]any{}
		for name, value := range arguments {
			if name != argument {
				without[name] = value
			}
		}
	}
	turn.inputHash, turn.preview = mcpServiceInputHash("", tool, without)
	turn.preview = tool + " " + turn.preview
	turn.passOn = func(id string) string {
		if tool == "leafen_service_call" {
			return mcpPassYesOn(ctx, tool, "approval", id, true)
		}
		return "call leafen_call with tool " + tool + ", arguments the same as before and confirmation set to " + id +
			" (or, without leafen_call on your list, " + tool + " again with the same input and confirmation set to " + id + ")."
	}
	taken, err := turn.passYes(app, passed)
	if err != nil || !taken || argument == "" {
		return turn, err
	}
	call.Params.Arguments, err = json.Marshal(without)
	return turn, err
}
