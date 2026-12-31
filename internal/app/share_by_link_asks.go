package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What an agent's question about a link says beside what it does
// (mcp_action_approval_words.go), as the windows of the share and the import
// say it: what goes and what stays behind, whether later changes go too; what
// comes in, from where, to where; and each place that what is turned on sends
// to, whole. The names in it are other people's words, each on its line and
// in quotes.

// shareByLinkSaid are the fields a question of these says in its own words
// (askedMore), where their values as sent say nothing to a person.
var shareByLinkSaid = map[string]map[string]bool{
	"POST /take-links":                      {"things": true, "follow": true, "shapeOnly": true},
	"POST /take-links/{linkId}/renew":       {"follow": true},
	"POST /bring-ins/{bringInId}/start":     {"parts": true, "people": true},
	"POST /bring-ins/{bringInId}/held/open": {"ids": true},
}

// bringInAskEffects are what a yes to each question asked every time lets
// happen: the words an agent follows may be those of what it reads from outside.
var bringInAskEffects = map[string]mcpWords{
	"POST /bring-ins/{bringInId}/start": {
		"남이 만든 사본이 여기에 들어옵니다. 스스로 도는 것과 밖으로 보내는 것은 꺼진 채 들어오고, 가져온 것은 한 번에 되돌릴 수 있습니다. ‘모두 맡기기’를 켜 두었어도 언제나 묻습니다.",
		"A copy someone else made comes in here. What runs by itself or sends outside comes in turned off, and the import can be undone at once. This is always asked, even with “Hand it all over” on."},
	"POST /bring-ins/{bringInId}/held/open": {
		"켜면 모든 사람에게 켜지고, 적힌 곳으로 보내기 시작합니다. 언제든 다시 끌 수 있습니다. ‘모두 맡기기’를 켜 두었어도 언제나 묻습니다.",
		"It turns on for everyone and starts sending to the places named. It can be turned off again at any time. This is always asked, even with “Hand it all over” on."},
}

// askedMore is what a question says more, and what of it a yes is to: where
// that is another by the time the yes comes, the person is asked again.
type askedMore struct {
	lines []mcpWords
	told  string
}

// in is what it says in a language.
func (more askedMore) in(language string) []string {
	lines := make([]string, 0, len(more.lines))
	for _, line := range more.lines {
		lines = append(lines, line.in(language))
	}
	return lines
}

// Most things, files and lines a question says one by one; the rest are counted.
const (
	askedMoreThings = 5
	askedMoreLines  = 20
	askedMoreName   = 80
)

// sayMoreAsked has the question the call asks next say more.
func sayMoreAsked(event *core.RequestEvent, more askedMore) {
	if pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); ok {
		pending.more = more
	}
}

// moreAsked is what it says more.
func moreAsked(event *core.RequestEvent) askedMore {
	if pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); ok {
		return pending.more
	}
	return askedMore{}
}

func askedWords(words mcpWords, ko, en string) mcpWords {
	return mcpWords{fmt.Sprintf(words[0], ko), fmt.Sprintf(words[1], en)}
}

func askedQuote(name string) (ko, en string) {
	name = meant.OneLine(name, askedMoreName)
	return "‘" + name + "’", "“" + name + "”"
}

// sharedCounted is what the services count of what goes and stays (bringin.Count), in words.
var sharedCounted = map[string][3]string{
	"pages": {"페이지", "page", "pages"}, "privatePages": {"개인 페이지", "private page", "private pages"}, "databases": {"데이터베이스", "database", "databases"}, "rows": {"데이터베이스 항목", "database item", "database items"},
	"templates": {"템플릿", "template", "templates"}, "automations": {"자동화", "automation", "automations"}, "teamspaces": {"팀스페이스", "teamspace", "teamspaces"},
	"files": {"파일", "file", "files"}, "folders": {"폴더", "folder", "folders"}, "shortcuts": {"바로 가기", "shortcut", "shortcuts"}, "versions": {"지난 버전", "past version", "past versions"},
	"emails": {"적힌 이메일 주소", "email address written in it", "email addresses written in it"}, "hiddenSheets": {"숨긴 시트", "hidden sheet", "hidden sheets"},
	"hiddenSlides": {"숨긴 슬라이드", "hidden slide", "hidden slides"}, "hiddenWords": {"숨긴 글이 있는 파일", "file with hidden text", "files with hidden text"},
	"namedFiles": {"사람 이름이 남아 있을 수 있는 파일", "file that may still name people", "files that may still name people"},
	"people":     {"사람", "person", "people"}, "comments": {"댓글", "comment", "comments"}, "suggestions": {"수정 제안", "suggested edit", "suggested edits"}, "messages": {"메시지", "message", "messages"},
	"webhooks": {"보내는 주소", "address it sends to", "addresses it sends to"}, "appSteps": {"앱 단계", "app step", "app steps"},
	"appBlocks": {"앱 블록의 설정", "app block’s settings", "app blocks’ settings"},
	"relations": {"여기 남는 항목으로 가는 관계형 값", "relation to an item that stays", "relations to items that stay"}, "closed": {"닫혀 있어 나가지 않는 것", "thing closed to who takes it", "things closed to who takes it"},
	"channels": {"채널", "channel", "channels"}, "canvases": {"캔버스", "canvas", "canvases"}, "lists": {"리스트", "list", "lists"}, "items": {"리스트 항목", "list item", "list items"},
	"workflows": {"워크플로", "workflow", "workflows"}, "links": {"링크", "link", "links"}, "apps": {"앱", "app", "apps"}, "setups": {"앱 설정", "app setup", "app setups"},
}

// countedSaid is counts in words, "" for none. One without words here is said as more.
func countedSaid(counts []bringin.Count) mcpWords {
	ko, en, more := []string{}, []string{}, 0
	for _, count := range counts {
		words, known := sharedCounted[count.Of]
		switch {
		case count.N <= 0:
		case !known:
			more += count.N
		case count.N == 1:
			ko, en = append(ko, words[0]+" 1"), append(en, "1 "+words[1])
		default:
			ko, en = append(ko, fmt.Sprintf("%s %d", words[0], count.N)), append(en, fmt.Sprintf("%d %s", count.N, words[2]))
		}
	}
	if more > 0 {
		ko, en = append(ko, fmt.Sprintf("그 밖의 것 %d", more)), append(en, fmt.Sprintf("%d more", more))
	}
	return mcpWords{strings.Join(ko, ", "), strings.Join(en, ", ")}
}

var (
	takeLinkSaysGoes   = mcpWords{"나가는 것: %s", "What goes: %s"}
	takeLinkSaysStays  = mcpWords{"나가지 않는 것: %s", "What stays here: %s"}
	takeLinkSaysShape  = mcpWords{"내용은 빼고 틀만 나갑니다.", "Only its shape goes, without its content."}
	takeLinkSaysMade   = mcpWords{"지금 것만 나갑니다. 앞으로 고친 것은 나가지 않습니다.", "Only what is there now goes; later changes don’t."}
	takeLinkSaysFollow = mcpWords{"고친 것도 바로 나갑니다. 앞으로 여기에 쓰는 것도 이 링크로 나갑니다.",
		"Later changes go at once: whatever is written there from now on goes by this link too."}
	takeLinkSaysSite = mcpWords{"웹에 게시한 것이라 웹에서 보이는 그대로 나가고, 고친 것도 바로 나갑니다.",
		"It is published to the web, so it goes as the web sees it, and later changes go at once."}
	askedSaysMoreThings = mcpWords{"그 밖에 %d개", "%d more"}
)

// sayTakeLinkGives has an agent's question about a link being made, or its
// file made again, say what it gives.
func sayTakeLinkGives(event *core.RequestEvent, by account.Identity, link storedTakeLink) error {
	if !userKeyAsksWhereItActs(event) {
		return nil
	}
	things, err := link.things()
	if err != nil {
		return err
	}
	standing, err := askTakeStanding(event.Request.Context(), by, things)
	if err != nil {
		return err
	}
	offers, _, err := takeOffers(event.Request.Context(), by, things, link.ShapeOnly, standing.Public)
	if err != nil {
		return err
	}
	sayMoreAsked(event, takeLinkGivesSaid(offers, link))
	return nil
}

func takeLinkGivesSaid(offers []bringin.Offer, link storedTakeLink) askedMore {
	// A yes is to these things going so, however many pages one has by then.
	told := []string{string(link.Follows), fmt.Sprint(link.ShapeOnly)}
	for _, offer := range offers {
		told = append(told, offer.Title)
	}
	lines := []mcpWords{}
	for _, offer := range offers {
		ko, en := askedQuote(offer.Title)
		if counted := countedSaid(offer.Goes.Counts); counted[0] != "" {
			ko, en = ko+"("+counted[0]+")", en+" ("+counted[1]+")"
		}
		lines = append(lines, askedWords(takeLinkSaysGoes, ko, en))
		if stays := countedSaid(offer.Stays); stays[0] != "" {
			lines = append(lines, askedWords(takeLinkSaysStays, stays[0], stays[1]))
		}
	}
	if link.ShapeOnly {
		lines = append(lines, takeLinkSaysShape)
	}
	goes := takeLinkSaysMade
	switch link.Follows {
	case takeLinkFollowing:
		goes = takeLinkSaysFollow
	case takeLinkWithSite:
		goes = takeLinkSaysSite
	}
	return askedMore{lines: append(lines, goes), told: askedTold(told...)}
}

// askedTold is what a yes is to, short.
func askedTold(told ...string) string {
	digest := sha256.Sum256([]byte(strings.Join(told, "\x00")))
	return hex.EncodeToString(digest[:8])
}

var (
	bringInSaysFrom    = mcpWords{"가져오는 곳: %s", "From: %s"}
	bringInSaysFile    = mcpWords{"가져오는 곳: 올린 파일", "From: an uploaded file"}
	bringInSaysPart    = mcpWords{"들어오는 것: %s", "What comes in: %s"}
	bringInSaysPlace   = mcpWords{"놓는 곳: %s", "Goes in: %s"}
	bringInSaysShut    = mcpWords{"꺼진 채 들어오는 것: %s", "Comes in turned off: %s"}
	bringInSaysRisky   = mcpWords{"위험할 수 있는 파일도 가져옵니다: %s", "Files that could be harmful come in too: %s"}
	bringInSaysLeaves  = mcpWords{"위험할 수 있어 가져오지 않는 파일: %s", "Files that could be harmful, left out: %s"}
	bringInSaysPerson  = mcpWords{"%s 역할: %s", "The role %s: %s"}
	bringInHeldCounted = map[bringin.HeldWhat][3]string{
		bringin.HeldAutomation: {"스스로 도는 것", "thing that runs by itself", "things that run by themselves"},
		bringin.HeldSends:      {"밖으로 보내는 버튼 단계", "button step that sends outside", "button steps that send outside"},
		bringin.HeldFrame:      {"다른 사이트의 화면", "other site’s screen", "other sites’ screens"},
	}
)

// sayBringInTakes has an agent's question about an import say what comes in.
func sayBringInTakes(event *core.RequestEvent, by account.Identity, bring storedBringIn, about bringin.About, chosen map[int]bringInStartPart, people map[string]string) error {
	if !userKeyAsksWhereItActs(event) {
		return nil
	}
	lines := []mcpWords{bringInSaysFile}
	if from, _ := bring.cameFrom(); from != "" {
		lines[0] = askedWords(bringInSaysFrom, meant.OneLine(from, 253), meant.OneLine(from, 253))
	}
	said := 0
	for _, part := range about.Parts {
		choice, takes := chosen[part.N]
		if !takes {
			continue
		}
		if said++; said > askedMoreThings {
			continue
		}
		places := []bringin.Place{}
		if kind := bringInKindOf(part.Kind); kind.Placed && kind.On {
			var err error
			if places, err = kind.Service.Places(event.Request.Context(), by, part.Kind, ""); err != nil {
				return err
			}
		}
		lines = append(lines, bringInPartSaid(part, choice, places)...)
	}
	if rest := said - askedMoreThings; rest > 0 {
		lines = append(lines, askedWords(bringInSaysPart, fmt.Sprintf(askedSaysMoreThings[0], rest), fmt.Sprintf(askedSaysMoreThings[1], rest)))
	}
	for _, role := range about.Roles {
		if person := people[role.ID]; person != "" {
			// By name only to whom they are someone they know here, as in any question.
			name, _ := newMCPActionNamer(event.App, by.UserID, "POST /bring-ins/{bringInId}/start", accountLanguageEn).named("userId", person, nil)
			name = meant.OneLine(firstNonempty(name, person), askedMoreName)
			ko, en := askedQuote(role.Name)
			lines = append(lines, mcpWords{fmt.Sprintf(bringInSaysPerson[0], ko, name), fmt.Sprintf(bringInSaysPerson[1], en, name)})
		}
	}
	// What was chosen is in the request. What its link gives may be another by the time of the yes.
	sayMoreAsked(event, askedMore{lines: lines, told: askedTold(bring.AboutJSON)})
	return nil
}

func bringInPartSaid(part bringin.Part, choice bringInStartPart, places []bringin.Place) []mcpWords {
	ko, en := askedQuote(part.Title)
	if counted := countedSaid(part.Holds.Counts); counted[0] != "" {
		ko, en = ko+"("+counted[0]+")", en+" ("+counted[1]+")"
	}
	lines := []mcpWords{askedWords(bringInSaysPart, ko, en)}
	if at := slices.IndexFunc(places, func(place bringin.Place) bool { return place.ID == strings.TrimSpace(choice.Place) }); at >= 0 {
		name := meant.OneLine(places[at].Name, askedMoreName)
		if places[at].Within != "" {
			name += " · " + meant.OneLine(places[at].Within, askedMoreName)
		}
		lines = append(lines, askedWords(bringInSaysPlace, name, name))
	}
	shutKo, shutEn := []string{}, []string{}
	for _, what := range []bringin.HeldWhat{bringin.HeldAutomation, bringin.HeldSends, bringin.HeldFrame} {
		words, n := bringInHeldCounted[what], part.Holds.Shut[what]
		if n > 0 {
			name := words[2]
			if n == 1 {
				name = words[1]
			}
			shutKo, shutEn = append(shutKo, fmt.Sprintf("%s %d", words[0], n)), append(shutEn, fmt.Sprintf("%d %s", n, name))
		}
	}
	if len(shutKo) > 0 {
		lines = append(lines, askedWords(bringInSaysShut, strings.Join(shutKo, ", "), strings.Join(shutEn, ", ")))
	}
	takes, leaves := []string{}, []string{}
	for _, file := range part.Holds.Risky {
		if slices.Contains(choice.Take, file.ID) {
			takes = append(takes, file.Name)
		} else {
			leaves = append(leaves, file.Name)
		}
	}
	for _, files := range []struct {
		words mcpWords
		names []string
	}{{bringInSaysRisky, takes}, {bringInSaysLeaves, leaves}} {
		if len(files.names) > 0 {
			ko, en := askedNames(files.names)
			lines = append(lines, askedWords(files.words, ko, en))
		}
	}
	return lines
}

// askedNames are names on one line, the first of them, the rest counted.
func askedNames(names []string) (ko, en string) {
	kos, ens := []string{}, []string{}
	for _, name := range names[:min(len(names), askedMoreLines)] {
		ko, en := askedQuote(name)
		kos, ens = append(kos, ko), append(ens, en)
	}
	if rest := len(names) - askedMoreLines; rest > 0 {
		kos, ens = append(kos, fmt.Sprintf(askedSaysMoreThings[0], rest)), append(ens, fmt.Sprintf(askedSaysMoreThings[1], rest))
	}
	return strings.Join(kos, ", "), strings.Join(ens, ", ")
}

var (
	heldSaysOpens = mcpWords{"켜는 것: %s", "Turns on: %s"}
	heldSaysTo    = mcpWords{"보내는 곳: %s", "Sends to: %s"}
	heldSaysBlank = mcpWords{"보낼 곳이 아직 적히지 않았습니다: %s", "Has nowhere to send yet: %s"}
)

// sayBroughtOpens has an agent's question about turning on what came in turned
// off say each of it, and every place outside it sends to, whole.
func sayBroughtOpens(event *core.RequestEvent, by account.Identity, bring storedBringIn, parts []storedBringInPart, ids []string) error {
	if !userKeyAsksWhereItActs(event) {
		return nil
	}
	held, err := bringInHostOf(event.App).held(event.Request.Context(), by, bring, parts)
	if err != nil {
		return err
	}
	sayMoreAsked(event, broughtOpensSaid(held, ids))
	return nil
}

func broughtOpensSaid(held []bringin.Held, ids []string) askedMore {
	lines, told, said, to := []mcpWords{}, []string{}, 0, []string{}
	for _, thing := range held {
		if !slices.Contains(ids, thing.ID) {
			continue
		}
		told = append(append(told, thing.ID, string(thing.State), thing.Name), thing.To...)
		to = append(to, thing.To...)
		if said++; said > askedMoreLines {
			continue
		}
		words := bringInHeldCounted[thing.What]
		ko, en := askedQuote(thing.Name)
		ko, en = ko+" — "+words[0], en+" — "+words[1]
		if thing.Where != "" {
			where := meant.OneLine(thing.Where, askedMoreName)
			ko, en = ko+", "+where, en+", "+where
		}
		lines = append(lines, askedWords(heldSaysOpens, ko, en))
		if thing.State == bringin.HeldBlank {
			ko, en := askedQuote(thing.Name)
			lines = append(lines, askedWords(heldSaysBlank, ko, en))
		}
	}
	if rest := said - askedMoreLines; rest > 0 {
		lines = append(lines, askedWords(heldSaysOpens, fmt.Sprintf(askedSaysMoreThings[0], rest), fmt.Sprintf(askedSaysMoreThings[1], rest)))
	}
	for _, place := range slices.Compact(slices.Sorted(slices.Values(to))) {
		// Whole, on one line: a yes is to every letter of it.
		place = meant.OneLine(place, len(place))
		lines = append(lines, askedWords(heldSaysTo, place, place))
	}
	return askedMore{lines: lines, told: askedTold(told...)}
}
