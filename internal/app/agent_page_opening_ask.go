package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/koreanparticles"
	"leafen.org/leafen/internal/meant"
)

// Where an agent's move asks its person what it opens a page to
// (agent_page_opening.go): a route's handler once it has checked the request
// (askBeforeOpening), as every route that asks does (user_key_acting_ask.go),
// and notion-move-pages once it has read what it moves where
// (askToolBeforeOpening). Both ask only when the connection asks before
// sharing and publishing; one that hands it all over goes on unasked.

// askedWhereItOpens marks a route whose handler asks, where a key's call
// opens a page to the web or to people outside its workspace, as sharing it
// would (askBeforeOpening); any other call of it goes on as before.
func (rule userKeyRule) askedWhereItOpens() userKeyRule {
	rule.asksWhereItOpens = true
	return rule
}

// userKeyOpeningPending is the pending ask a key's call to such a route
// carries: an agent's, or an installed app's that acts as its person; not a page plugin's (it asks its person its own way), nor
// one inside a tool call whose person said yes already.
func userKeyOpeningPending(rule userKeyRule, authority userKeyAuthority, body []byte) *userKeyPendingAsk {
	if !rule.asksWhereItOpens || authority.pagePlugin() || authority.MCP != nil && authority.MCP.OpeningAsked {
		return nil
	}
	return &userKeyPendingAsk{authority: authority, rule: rule, body: body, opening: true}
}

// askBeforeOpening is where a handler that checked its request is about to
// move a page: a key's call whose connection asks, its move opening the page
// to more people (opening, read only for such a call), waits for its person's
// yes here, answered with the 428 that says what to ask; any other call goes
// on (false).
func askBeforeOpening(event *core.RequestEvent, opening func() (pageOpening, error)) (bool, error) {
	pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk)
	if !ok || pending.asked || !pending.opening {
		return false, nil
	}
	pending.asked = true
	asks, _, err := mcpConnectionAsks(event.App, pending.authority.ConnectionID, "sharing")
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't check the key.", err)
	}
	if !asks && !pending.authority.personApp() {
		return false, nil
	}
	opened, err := opening()
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't check what the move opens.", err)
	}
	if !opened.opens() {
		return false, nil
	}
	if pending.way != "" {
		return true, refuseMadeWay(event, pending.way)
	}
	body := nativeBodyAsSent(event, pending.body)
	return requireMCPActionApprovalSaying(event, pending.authority, pending.rule, userKeyRequestHash(event, body), body, opened)
}

// mcpOpeningAskedKey marks a tool call whose person said yes to what its
// move opens, so the operations it runs for the move don't ask again.
type mcpOpeningAskedKey struct{}

// askToolBeforeOpening asks the person behind a tool call before its move
// opens pages (opening) — what (in their words) it does — unless the
// connection hands it all over or they said yes for the hour to such a move
// by the tool (pageOpening.does).
// It answers the context the move goes on with, or the error that says what
// to ask them, or that they said no.
func askToolBeforeOpening(
	ctx context.Context, app core.App, authority mcpAuthority, tool string, input any, passedOn string, what mcpWords, opening pageOpening,
) (context.Context, error) {
	if !opening.opens() {
		return ctx, nil
	}
	asks, outside, err := mcpConnectionAsks(app, authority.ConnectionID, "sharing")
	if err != nil {
		return ctx, failedBecause(errMCPToolFailed, err)
	}
	does := opening.does()
	if !opening.widens() {
		does = meant.PagesMovesPage
	}
	hour := meant.Hour(tool, does.Act(), false)
	if len(opening.Again) > 0 {
		hour = tool
	}
	if asks && !outside && len(opening.Again) == 0 && strings.TrimSpace(passedOn) == "" {
		allowed, err := mcpServiceAllowedForHour(app, authority, "", hour)
		if err != nil {
			return ctx, failedBecause(errMCPToolFailed, err)
		}
		asks = !allowed
	}
	if !asks {
		return context.WithValue(ctx, mcpOpeningAskedKey{}, true), nil
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return ctx, failedBecause(errMCPToolFailed, err)
	}
	digest := sha256.Sum256(append([]byte(tool+"\x00"+opening.againKey()), encoded...))
	language, err := serverTextLanguage(app, authority.owner(), nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	// What a move opens is sharing, which a move back sets back.
	ask := personAsk{Question: strings.Join(append([]string{mcpActionAskDo.in(language) + does.In(language) + " — " + what.in(language)}, sentences(opening.linesIn(language), language)...), "\n"),
		Effect: mcpActionAskEffect(tool, "sharing", nil, false, authority.Agent, language), Input: tool + " " + string(encoded),
		ForHour: mcpActionAskForHour.in(language), Language: language, counted: meantCounts(opening.linesIn(language))}
	if len(opening.Again) > 0 {
		ask.ForHour = ""
	}
	if outside {
		if ask, err = askedAfterOutside(app, authority, ask); err != nil {
			return ctx, failedBecause(errMCPToolFailed, err)
		}
	}
	if ask, err = sayToolPlaces(app, authority, ask, encoded); errors.Is(err, errTooManyPlaces) {
		return ctx, err
	} else if err != nil {
		return ctx, failedBecause(errMCPToolFailed, err)
	}
	outcome, err := askPerson(mcpApprovalRequests{app: app, authority: authority, tool: hour, inputHash: hex.EncodeToString(digest[:]),
		preview: ask.Input}, personAskCall{PassedOn: passedOn}, ask)
	switch {
	case err != nil:
		return ctx, err
	case outcome.Proceed:
		told, err := opening.tells(app)
		if err != nil {
			return ctx, failedBecause(errMCPToolFailed, err)
		}
		outsideTurnOf(ctx).tell(told...)
		return context.WithValue(ctx, mcpOpeningAskedKey{}, true), nil
	case outcome.Declined:
		return ctx, mcpDenied("your person declined this move, and nothing moved")
	}
	return ctx, mcpConfirmationNeeded("%s", personAskConversation(ask, mcpPassYesOn(ctx, tool, "confirmation", outcome.ID, true)))
}

var (
	pageMoveAskWords    = mcpWords{"%s을(를) ‘%s’ 아래로", "%s under “%s”"}
	pageMoveAskOneWords = mcpWords{"‘%s’", "“%s”"}
	pageMoveAskTeam     = mcpWords{"%s을(를) 팀스페이스 ‘%s’의 맨 위로", "%s to the top of the teamspace “%s”"}
	pageMoveAskPrivate  = mcpWords{"%s을(를) 개인 페이지로", "%s to your private pages"}
)

// pageMoveAskWhat says a move as its person reads it: the pages it moves and
// the page they go under, by title.
func pageMoveAskWhat(app core.App, parentID string, pageIDs []string) mcpWords {
	return pageMoveAskTo(app, pageIDs, func(moved, language string, title func(pageID, language string) string) string {
		said := pageMoveAskWords
		said[0] = koreanparticles.After(moved, said[0])
		return fmt.Sprintf(said.in(language), moved, title(parentID, language))
	})
}

// pageMoveAskTop is pageMoveAskWhat of a move to the top of a teamspace, or
// ("") of the person's private pages.
func pageMoveAskTop(app core.App, teamspaceID string, pageIDs []string) mcpWords {
	return pageMoveAskTo(app, pageIDs, func(moved, language string, _ func(pageID, language string) string) string {
		if teamspaceID == "" {
			said := pageMoveAskPrivate
			said[0] = koreanparticles.After(moved, said[0])
			return fmt.Sprintf(said.in(language), moved)
		}
		name := ""
		// dropped read: a name in the words only; unread, the teamspace is unnamed in them
		_ = app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_teamspaces}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": teamspaceID}).Row(&name)
		said := pageMoveAskTeam
		said[0] = koreanparticles.After(moved, said[0])
		return fmt.Sprintf(said.in(language), moved, cmp0(appOneLine(name, mcpHeldNameMost), mcpWordsUntitled.in(language)))
	})
}

func pageMoveAskTo(
	app core.App, pageIDs []string, says func(moved, language string, title func(pageID, language string) string) string,
) mcpWords {
	title := func(pageID string, language string) string {
		name := ""
		// dropped read: a title in the words only; unread, the page is untitled in them
		_ = app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": pageID}).Row(&name)
		return cmp0(appOneLine(name, mcpHeldNameMost), mcpWordsUntitled.in(language))
	}
	words := mcpWords{}
	for index, language := range []string{accountLanguageKo, accountLanguageEn} {
		moved := []string{}
		for _, pageID := range pageIDs {
			moved = append(moved, fmt.Sprintf(pageMoveAskOneWords.in(language), title(pageID, language)))
		}
		words[index] = says(strings.Join(moved, ", "), language, title)
	}
	return words
}
