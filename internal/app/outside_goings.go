package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// Where the server sends outside, and what each place is, for an agent that
// read what came from outside to be asked about first (mcp_outside_words.go):
// a web address it reads, the places a button's or an automation's steps send
// to, an address its settings send to. An address the server reads or calls as
// someone gave it is held where every such request leaves (givenAddresses), so
// one no route says here is held all the same.

var (
	outsideSaysTalk     = mcpWords{"밖의 사람이 함께 보는 대화에 씁니다: %s", "Writes where people from outside read along: %s"}
	outsideSaysKept     = mcpWords{"조직 밖의 사람이 열 수 있는 파일이나 폴더에 넣습니다: %s", "Puts it in a file or folder people outside the organization can open: %s"}
	outsideSaysShown    = mcpWords{"조직 밖의 사람에게도 보이는 것을 바꿉니다: %s", "Changes what people outside the organization are shown too: %s"}
	outsideSaysHands    = mcpWords{"서버에 설치한 앱에 넘깁니다: %s", "Hands it to an app put on this server: %s"}
	outsideSaysStarts   = mcpWords{"이대로 하면 켜 둔 워크플로(%s)가 돕니다. %s", "This sets off a workflow that is on (%s). %s"}
	outsideSaysPassed   = mcpWords{"다른 곳에서 도는 앱에 전해집니다: %s", "Is told to an app that runs elsewhere: %s"}
	outsideSaysOpened   = mcpWords{"조직 밖의 이 사람에게 파일이 열리게 합니다: %s", "Lets this person outside the organization open files: %s"}
	outsideSaysSlack    = mcpWords{"슬랙 채널에 보냅니다: %s (연결 %s)", "Posts to a Slack channel: %s (connection %s)"}
	outsideSaysGuest    = mcpWords{"밖에서 온 게스트에게 알립니다: %s", "Notifies a guest from outside: %s"}
	outsideSaysShows    = mcpWords{"페이지에 넣습니다. 페이지를 여는 화면이 이 주소를 부릅니다: %s", "Puts it on the page, where the screen that opens it asks this address: %s"}
	outsideSaysShowsAll = mcpWords{"페이지에 넣습니다. 페이지를 여는 화면이 이 주소 %d개를 부릅니다: %s", "Puts them on the page, where the screen that opens it asks these %d addresses: %s"}
	outsideSaysRuns     = mcpWords{"HTML 파일을 페이지에 넣습니다. 페이지를 여는 화면에서 이 파일이 실행되고, 어느 주소든 부를 수 있습니다: %s", "Puts an HTML file on the page. It runs on the screen that opens the page and can ask any address: %s"}
	outsideSaysBrings   = mcpWords{"이 링크에서 가져올 것이 무엇인지 읽습니다. 아직 아무것도 들어오지 않습니다: %s", "Reads what this link offers to import. Nothing comes in yet: %s"}
	outsideSaysKeeps    = mcpWords{"서버가 앞으로 이 주소와 주고받게 합니다: %s", "Has the server use this address from now on: %s"}
)

// heldBeforeOutside stops a request where it would send to these places, its
// person not having said yes to them: true once it is answered.
func heldBeforeOutside(event *core.RequestEvent, goings ...outsideGoing) (bool, error) {
	err := goesOutside(event.App, goings...)
	if err == nil {
		return false, nil
	}
	return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't check where this goes.", err)
}

// goesToServer is an address or a host's name the server keeps to use from
// now on: its mail's, its proxy's, its map's.
func goesToServer(address string) outsideGoing {
	return outsideGoingTo(outsideWeb, outsideSaysKeeps, address)
}

// settingsGoTo are the addresses a change of the server's settings has it use:
// its mail server's, its maps' and its place search's.
func settingsGoTo(input administratorSettingsInput, current, next storedAdministratorSettings) []outsideGoing {
	goings := []outsideGoing{}
	for _, address := range [][2]string{{current.SMTPHost, next.SMTPHost}, {current.MapTileURL, next.MapTileURL}} {
		if address[1] != "" && address[1] != address[0] {
			goings = append(goings, goesToServer(address[1]))
		}
	}
	if input.PlaceSearch != nil && input.PlaceSearch.Endpoint != "" {
		goings = append(goings, goesToServer(input.PlaceSearch.Endpoint))
	}
	return goings
}

// addressAsAsked is an address as a request to it goes out: what follows a
// number sign stays here.
func addressAsAsked(address string) string {
	address, _, _ = strings.Cut(strings.TrimSpace(address), "#")
	parsed, err := url.Parse(address)
	if err != nil {
		return address
	}
	return parsed.String()
}

// outsideHeld is a transport to addresses someone gave, which an agent's call
// asks its person about first: each address it leads to, a redirect's too.
type outsideHeld struct{ http.RoundTripper }

func (held outsideHeld) RoundTrip(request *http.Request) (*http.Response, error) {
	if turn := outsideTurnOf(request.Context()); turn != nil {
		if err := heldOutside(turn.app, turn.authority.ConnectionID, turn, []outsideGoing{goesToWeb(addressAsAsked(request.URL.String()))}); err != nil {
			return nil, err
		}
	}
	return held.RoundTripper.RoundTrip(request)
}

// CloseIdleConnections closes the transport's, as http.Client asks.
func (held outsideHeld) CloseIdleConnections() {
	if closes, ok := held.RoundTripper.(interface{ CloseIdleConnections() }); ok {
		closes.CloseIdleConnections()
	}
}

// automationStepWritesIn is the database whose pages a step adds, changes or
// puts away: "" for one that writes on its own page alone, or nowhere.
func automationStepWritesIn(action interactiveAutomationAction) string {
	switch action.Type {
	case interactiveAutomationActionAddPage:
		return action.DatabaseID
	case interactiveAutomationActionEditPages, interactiveAutomationActionArchivePages, interactiveAutomationActionSetPageIcon:
		return automationTargetDatabaseID(action)
	default:
		return ""
	}
}

// automationGoesTo are the places a button's or an automation's steps send
// to; a notification's people are those the step names, or found as it ran.
// A step that writes in a database sends to those elsewhere who read it.
func automationGoesTo(app core.App, workspaceID string, actions []interactiveAutomationAction) ([]outsideGoing, error) {
	goings, people := []outsideGoing{}, []string{}
	opened, err := peopleStepsOpenTo(app, workspaceID, actions)
	if err != nil {
		return nil, err
	}
	goings = append(goings, opened...)
	for _, action := range actions {
		if databaseID := automationStepWritesIn(action); databaseID != "" {
			pageID, err := dataSourcePageNow(app, databaseID, "")
			if err != nil {
				return nil, err
			}
			readers, err := goesToReaders(app, workspaceID, pageID, databaseID)
			if err != nil {
				return nil, err
			}
			goings = append(goings, readers...)
			if action.Type != interactiveAutomationActionAddPage {
				// A page it changes may be open by itself.
				if readers, err = rowsReaders(app, workspaceID, nil, []string{databaseID}); err != nil {
					return nil, err
				}
				goings = append(goings, readers...)
			}
			continue
		}
		switch action.Type {
		case interactiveAutomationActionSendWebhook:
			goings = append(goings, goesToWebhook(addressAsAsked(action.URL)))
		case interactiveAutomationActionSendEmail:
			goings = append(goings, goesToMail(action.RecipientEmail))
		case interactiveAutomationActionSendSlack:
			goings = append(goings, outsideGoing{Kind: outsideTalk, Tool: "slack", Places: []string{action.ConnectionID + "/" + action.ChannelID},
				Says: mcpWords{fmt.Sprintf(outsideSaysSlack[0], action.ChannelID, action.ConnectionID), fmt.Sprintf(outsideSaysSlack[1], action.ChannelID, action.ConnectionID)}})
		case interactiveAutomationActionSendNotification:
			people = append(people, action.RecipientIDs...)
		case interactiveAutomationActionRunAppAction:
			name := action.AppInstallID
			// dropped read: the app's name in the words only; unread, its ID is
			_, _ = queryRow(app.DB().NewQuery(`SELECT [[slug]] FROM {{leafen_app_installs}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": action.AppInstallID}), &name)
			goings = append(goings, goesToAppAction(action.AppInstallID, name, action.AppAction, action.AppAction, action.AppInput, false))
		}
	}
	guests, err := goesToGuests(app, workspaceID, people)
	return append(goings, guests...), err
}

// automationStepsGoTo is automationGoesTo of a document as it is kept.
func automationStepsGoTo(app core.App, workspaceID, document string) ([]outsideGoing, error) {
	if strings.TrimSpace(document) == "" {
		return nil, nil
	}
	steps := struct {
		Actions []interactiveAutomationAction `json:"actions"`
	}{}
	if json.Unmarshal([]byte(document), &steps) != nil {
		// Steps that don't read are refused where they are checked, and run nowhere.
		return nil, nil
	}
	return automationGoesTo(app, workspaceID, steps.Actions)
}

// refuseStepsGoingOutside is an automation saved or turned on by an agent
// that read what came from outside, whose steps send there.
func refuseStepsGoingOutside(app core.App, workspaceID, document string) error {
	if pageHistoryConnectionOf(app).agent == "" {
		return nil
	}
	goings, err := automationStepsGoTo(app, workspaceID, document)
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}

// serviceGoesOutside stops a key's request to a service where the service says
// it would send outside; the body it read stands for the handler.
func serviceGoesOutside(event *core.RequestEvent, service Service, identity account.Identity) (bool, error) {
	turn := outsideTurnOf(event.Request.Context())
	if service.AgentSends == nil || turn == nil {
		return false, nil
	}
	body, err := readUserKeyBody(event.Request)
	if err != nil {
		return true, refuseUserKeyUnchecked(event, err)
	}
	request := event.Request.Clone(account.NewContext(event.Request.Context(), identity))
	request.Body = io.NopCloser(bytes.NewReader(body))
	places, err := service.AgentSends(request, personAppLanguage(event.App, identity.UserID))
	if err != nil {
		return true, refuseUserKeyUnchecked(event, err)
	}
	goings := make([]outsideGoing, 0, len(places))
	own := map[string]bool{}
	if len(places) > 0 {
		own = serverOwnAddresses(event.App)
	}
	for _, place := range places {
		if place.Address {
			if !own[addressKey(place.ID)] {
				goings = append(goings, goesToWeb(addressAsAsked(place.ID)))
			}
			continue
		} else if place.Told {
			goings = append(goings, goesToWebhook(addressAsAsked(place.ID)))
			continue
		} else if run := place.Runs; run != nil {
			if asks, err := mcpTokenAsksAction(event.App, turn.authority.ConnectionID); err != nil {
				return true, refuseUserKeyUnchecked(event, err)
			} else if !asks || !run.Asks {
				goings = append(goings, goesToAppAction(run.App, run.AppName, run.Action, run.Name, run.Input, run.Seen))
			}
			continue
		} else if place.Taken {
			goings = append(goings, goesToTaken(place.ID, place.Name))
			continue
		}
		name := saidWhole(place.Name)
		if place.Passed {
			if !own[addressKey(place.ID)] {
				goings = append(goings, outsideGoing{Kind: outsideWebhook, Places: []string{place.ID}, Says: mcpWords{fmt.Sprintf(outsideSaysPassed[0], name), fmt.Sprintf(outsideSaysPassed[1], name)}})
			}
			continue
		}
		if place.Opened {
			goings = append(goings, outsideGoing{Kind: outsideMail, Places: []string{place.ID}, Says: mcpWords{fmt.Sprintf(outsideSaysOpened[0], name), fmt.Sprintf(outsideSaysOpened[1], name)}})
			continue
		}
		says := outsideSaysTalk
		if place.Kept {
			says = outsideSaysKept
		} else if place.Shown {
			says = outsideSaysShown
		} else if place.App {
			says = outsideSaysHands
		}
		goings = append(goings, outsideGoing{Kind: outsideTalk, Tool: service.Name, Places: []string{place.ID},
			Says: mcpWords{fmt.Sprintf(says[0], name), fmt.Sprintf(says[1], name)}})
		if place.By != "" {
			going := &goings[len(goings)-1]
			going.Says = mcpWords{fmt.Sprintf(outsideSaysStarts[0], place.By, going.Says[0]), fmt.Sprintf(outsideSaysStarts[1], place.By, going.Says[1])}
		}
	}
	if len(goings) > placesAskedMost {
		return true, refusePlacesNamed(event, errTooManyPlaces)
	}
	return heldBeforeOutside(event, goings...)
}

// goesToGuests are those of the people who are in the workspace as guests
// alone: what they are sent goes out of the organization, by mail too.
func goesToGuests(app core.App, workspaceID string, people []string) ([]outsideGoing, error) {
	guests, err := toldGuests(app, workspaceID, people)
	goings := make([]outsideGoing, 0, len(guests))
	for _, guest := range guests {
		who := strings.TrimSpace(saidWhole(guest.Name) + " " + guest.Email)
		goings = append(goings, outsideGoing{Kind: outsideMail, Tool: "guest", Places: []string{guest.ID},
			Says: mcpWords{fmt.Sprintf(outsideSaysGuest[0], who), fmt.Sprintf(outsideSaysGuest[1], who)}})
	}
	return goings, err
}

// toldGuest is someone who is in a workspace as its guest alone.
type toldGuest struct {
	ID    string `db:"id"`
	Name  string `db:"name"`
	Email string `db:"email"`
}

// toldGuests are those of the people who are in the workspace as guests
// alone, by their IDs.
func toldGuests(app core.App, workspaceID string, people []string) ([]toldGuest, error) {
	guests := []toldGuest{}
	for _, id := range slices.Compact(slices.Sorted(slices.Values(people))) {
		if role, err := workspaceRoleOf(app, id, workspaceID); err != nil {
			return nil, err
		} else if role != "" && role != workspaceRoleGuest {
			continue
		}
		guest := toldGuest{ID: id}
		if _, err := queryOne(app.DB().NewQuery(`SELECT [[id]], [[name]], [[email]] FROM {{users}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": id}), &guest); err != nil {
			return nil, err
		}
		guests = append(guests, guest)
	}
	return guests, nil
}

// refuseMentionGoingOutside is an agent's words that notify a guest.
func refuseMentionGoingOutside(app core.App, workspaceID string, people []string) error {
	if len(people) == 0 || pageHistoryConnectionOf(app).agent == "" {
		return nil
	}
	goings, err := goesToGuests(app, workspaceID, people)
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}

// addressesReached are the addresses outside in a block's content, a row's
// value or words that a screen or the server reaches with no one pressing
// them (bringin.Shut). A bookmark's own is pressed, once its preview is said
// to have been read; till then the first to see it reads it.
func addressesReached(value any, blockType string) []string {
	reached := framedFiles(value, blockType)
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var held any
	if json.Unmarshal(raw, &held) != nil {
		return nil
	}
	content, _ := held.(map[string]any)
	read := blockType == graphBlockTypeBookmark && mapString(content, "metadataUrl") == mapString(content, "url")
	bringin.Shut(held, func(path []string) bool {
		last := path[len(path)-1]
		return slices.ContainsFunc(path, func(name string) bool { return name == buttonBlockStepsKey }) || read && len(path) == 1 && (last == "url" || last == "metadataUrl")
	}, func(_ []string, address string) any {
		if _, player := providerFrameSource(address); !player {
			reached = append(reached, address)
		}
		return address
	})
	return reached
}

// reachedEach is how many addresses a change reaches are each a line, and a
// place, of the question; more are one, of them all.
const reachedEach = 20

// outsideToolReached marks a place that is several such addresses in one.
const outsideToolReached = "reached"

// goesToReached are those addresses that aren't this server's own, nor on the
// page already.
func goesToReached(app core.App, pageID string, reached []string) ([]outsideGoing, error) {
	goings := []outsideGoing{}
	if len(reached) == 0 {
		return goings, nil
	}
	own, framed := serverOwnAddresses(app), []string{}
	for _, address := range slices.Compact(slices.Sorted(slices.Values(reached))) {
		if fileID, file := strings.CutPrefix(address, framedFileMark); file {
			framed = append(framed, fileID)
			continue
		}
		if own[addressKey(address)] {
			continue
		}
		if there, err := pageReaches(app, pageID, address); err != nil {
			return nil, err
		} else if !there {
			goings = append(goings, outsideGoingTo(outsideWeb, outsideSaysShows, address))
		}
	}
	running, err := goesToFrames(app, pageID, framed)
	return append(shownTogether(goings), running...), err
}

// pageReaches says whether a screen that opens the page asks this address
// already. One that only stands there, a bookmark's or in words, isn't asked:
// a page brought in may hold any, for an agent to put to use.
func pageReaches(app core.App, pageID, address string) (bool, error) {
	look := false
	if _, err := queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = {:page} AND {:address} IN ([[cover]], [[icon]]))`).
		Bind(dbx.Params{"page": pageID, "address": address}), &look); err != nil || look {
		return look, err
	}
	written, _ := json.Marshal(address)
	blocks := []struct {
		Type    string `db:"type"`
		Content string `db:"content"`
	}{}
	if err := queryAll(app.DB().NewQuery(`SELECT [[type]], [[content]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:page}
		AND (instr([[content]], {:plain}) > 0 OR instr([[content]], {:written}) > 0)`).
		Bind(dbx.Params{"page": pageID, "plain": address, "written": strings.Trim(string(written), `"`)}), &blocks); err != nil {
		return false, err
	}
	for _, block := range blocks {
		if slices.Contains(addressesReached(json.RawMessage(block.Content), block.Type), address) {
			return true, nil
		}
	}
	return pageDatabasesReach(app, pageID, address, strings.Trim(string(written), `"`))
}

// refuseLookGoingOutside is a page's icon or cover an agent gives it that is
// an address outside.
func refuseLookGoingOutside(app core.App, pageID string, looks ...any) error {
	if len(looks) == 0 {
		return nil
	}
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	goings, err := goesToReached(app, pageID, addressesReached(map[string]any{"looks": looks}, ""))
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}

// stepsGoingFurther are the places a document's steps send to that the one it
// takes the place of doesn't.
func stepsGoingFurther(app core.App, workspaceID, document, stored string) ([]outsideGoing, error) {
	goings, err := automationStepsGoTo(app, workspaceID, document)
	if err != nil {
		return nil, err
	}
	before, err := automationStepsGoTo(app, workspaceID, stored)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(goings, func(going outsideGoing) bool {
		return slices.ContainsFunc(before, func(other outsideGoing) bool { return other.name("") == going.name("") })
	}), nil
}
