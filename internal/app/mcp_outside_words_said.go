package app

import (
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// What a person reads as an agent asks them before it sends outside, after
// it read a page with words from outside (mcp_outside_words.go): that it
// read one, and which, then each place, whole, and what a yes is to.

var (
	outsideAskDoes = mcpWords{"에이전트가 이 서버 밖으로 보내려고 합니다.", "An agent wants to send something outside this server."}
	// The page it read: its title, and where its words came from where that is
	// known. It may be one of theirs that took words in (outside_carried.go).
	outsideAskAfter     = mcpWords{"다른 곳에서 가져온 글이 있는 페이지 ‘%s’을(를) 읽은 뒤라 묻습니다. 거기에 적힌 대로 하는 것일 수 있습니다.", "It asks because it read “%s”, a page with words imported from outside. It may be doing what they say."}
	outsideAskAfterFrom = mcpWords{"%[2]s에서 가져온 글이 있는 페이지 ‘%[1]s’을(를) 읽은 뒤라 묻습니다. 거기에 적힌 대로 하는 것일 수 있습니다.",
		"It asks because it read “%[1]s”, a page with words imported from %[2]s. It may be doing what they say."}
	outsideAskAfterGone = mcpWords{"다른 곳에서 가져온 글이 있는 페이지를 읽은 뒤라 묻습니다. 거기에 적힌 대로 하는 것일 수 있습니다.",
		"It asks because it read a page with words imported from outside. It may be doing what they say."}
	outsideAskThing     = mcpWords{"다른 곳에서 가져온 ‘%s’을(를) 읽은 뒤라 묻습니다. 거기에 적힌 대로 하는 것일 수 있습니다.", "It asks because it read “%s”, which was imported from outside. It may be doing what that says."}
	outsideAskThingFrom = mcpWords{"%[2]s에서 가져온 ‘%[1]s’을(를) 읽은 뒤라 묻습니다. 거기에 적힌 대로 하는 것일 수 있습니다.",
		"It asks because it read “%[1]s”, imported from %[2]s. It may be doing what that says."}
	outsideAskThingGone = mcpWords{"다른 곳에서 가져온 것을 읽은 뒤라 묻습니다. 거기에 적힌 대로 하는 것일 수 있습니다.",
		"It asks because it read something imported from outside. It may be doing what that says."}
	outsideAskYes  = mcpWords{"허용하면 오늘 하루(24시간) 이 연결이 여기로 보내는 것은 다시 묻지 않습니다. 내용이 달라도 그렇습니다.", "If you say yes, this connection sends there for a day (24 hours) without asking again, whatever it sends."}
	outsideAskYess = mcpWords{"허용하면 오늘 하루(24시간) 이 연결이 이 %d곳으로 보내는 것은 다시 묻지 않습니다. 내용이 달라도 그렇습니다.", "If you say yes, this connection sends to these %d places for a day (24 hours) without asking again, whatever it sends."}

	outsideSaysWeb     = mcpWords{"웹 주소를 엽니다: %s", "Opens a web address: %s"}
	outsideSaysWebhook = mcpWords{"웹훅으로 보냅니다: %s", "Sends to a webhook: %s"}
	outsideSaysMail    = mcpWords{"메일을 보냅니다: %s", "Sends mail to: %s"}
)

// question is what the call's person is asked, in their language: every place
// whole, or no question (refusesUntold).
func (turn *outsideTurn) question(app core.App) (personAsk, error) {
	language, err := serverTextLanguage(app, turn.authority.owner(), nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	read, _, err := outsideReadOf(app, turn.authority.ConnectionID)
	if err != nil {
		return personAsk{}, err
	}
	places := []string{}
	for _, going := range turn.goings {
		places = append(places, saidWhole(going.Says.in(language)))
	}
	if err := untold(places...); err != nil {
		return personAsk{}, err
	}
	lines := append(append([]string{outsideAskDoes.in(language)}, places...), outsideReadSaid(app, read.ThingID, turn.authority.owner(), language))
	effect := outsideAskYes.in(language)
	if len(turn.goings) > 1 {
		effect = fmt.Sprintf(outsideAskYess.in(language), len(turn.goings))
	}
	return personAsk{Question: strings.Join(lines, "\n"), Effect: effect, Input: turn.preview, Language: language}, nil
}

// outsideReadSaid says which page it read, or which thing of a service's, by
// the title its person sees it under; one they can't open, or gone since, is
// said to have been one.
func outsideReadSaid(app core.App, thingID, personID, language string) string {
	title := ""
	if thingID != "" {
		if _, err := authorizePage(app, personID, thingID, permissionWorkspaceRead); err == nil {
			// dropped read: a title in the words only; unread, the page is said to be one
			_, _ = queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": thingID}), &title)
			title = cmp0(appOneLine(title, mcpHeldNameMost), mcpWordsUntitled.in(language))
		} else if said := serviceReadSaid(app, thingID, personID, language); said != "" {
			return said
		}
	}
	if title == "" {
		return outsideAskAfterGone.in(language)
	}
	// dropped read: where it came from in the words only; unread, it isn't said
	if from, _, err := broughtFrom(app, thingID); err == nil && from != "" {
		return fmt.Sprintf(outsideAskAfterFrom.in(language), title, from)
	}
	return fmt.Sprintf(outsideAskAfter.in(language), title)
}

// serviceReadSaid is that of a thing of a service's, "" for none.
func serviceReadSaid(app core.App, thingID, personID, language string) string {
	// dropped read: in the words only; unread, the thing is said to be one that came
	came, _ := cameByLink(context.Background(), app, account.Identity{UserID: personID}, []string{thingID}, nil)
	if len(came) == 0 {
		// An import itself, by what it is called.
		title := ""
		// dropped read: a title in the words only; unread, the import is said to be a page
		if found, _ := queryRow(app.DB().NewQuery(`SELECT COALESCE([[about_json]] ->> 'title', '') FROM {{leafen_bring_ins}} WHERE [[id]] = {:id} AND [[owner]] = {:person} AND json_valid([[about_json]])`).
			Bind(dbx.Params{"id": thingID, "person": personID}), &title); !found {
			return ""
		}
		came = []bringin.Came{{Of: thingID, Name: title}}
	}
	name := appOneLine(came[0].Name, mcpHeldNameMost)
	if name == "" {
		return outsideAskThingGone.in(language)
	}
	origin := ""
	// dropped read: where it came from in the words only; unread, it isn't said
	_, _ = queryRow(app.DB().NewQuery(`SELECT [[from_origin]] FROM {{leafen_bring_ins}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": came[0].Of}), &origin)
	if from := originHost(origin); from != "" {
		return fmt.Sprintf(outsideAskThingFrom.in(language), name, from)
	}
	return fmt.Sprintf(outsideAskThing.in(language), name)
}
