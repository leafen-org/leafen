//go:build wasip1

// Approvals: a person asks someone of their workspace for an approval, who
// approves or rejects it once; what was asked and decided, by whom and when,
// stays. The rules are the data's own (data/2-rules.sql): these functions
// only bring it what a person asks, and who that person is comes from the
// server. A request belongs to a workspace — its page's, or the one its
// requester chose — and is seen by the two it concerns and that workspace's
// members. Here is what people do to a request; what they read is in reads.go.
package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

const amountMost = 1e13

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func (from told) read(input any) bool {
	return from.Person != nil && (len(from.Input) == 0 || string(from.Input) == "null" || json.Unmarshal(from.Input, input) == nil)
}

// placesOf are the workspaces whose requests a person sees: those they are
// a member of in full.
func placesOf(from told) []place {
	places := []place{}
	for _, each := range from.Workspaces {
		// The server says it with the workspace; an older one is asked, a workspace at a time.
		if each.Member != nil && *each.Member || each.Member == nil && isMember(each.ID) {
			places = append(places, place{ID: each.ID, Name: each.Name})
		}
	}
	return places
}

// sent is what a person sends.
type sent struct {
	RequestID string  `json:"requestId"`
	Title     string  `json:"title"`
	Approver  string  `json:"approver"`
	Amount    float64 `json:"amount"`
	Reason    string  `json:"reason"`
	PageID    string  `json:"pageId"`
	Workspace string  `json:"workspace"`
}

// plan is a request about to be sent: what a person asks, held to what can
// be sent, with what the pages and the workspace say of it.
type plan struct {
	sent
	existing  request
	held      bool
	currency  string
	workspace place
	approver  member
}

// planned reads what a person asks to send — a new request, or their own
// draft or withdrawn one, the one named or their draft for the page named —
// and says why it can't be, "" where it can.
func planned(from told) (made plan, refused string) {
	input := sent{}
	if !from.read(&input) {
		return made, "the input isn't JSON"
	}
	me := from.Person.ID
	input.Title, input.Reason = strings.TrimSpace(input.Title), strings.TrimSpace(input.Reason)
	switch {
	case input.Title == "":
		return made, "a request needs a title"
	case input.Approver == "" || input.Approver == me:
		return made, "choose someone else to approve it"
	case !(input.Amount >= 0 && input.Amount <= amountMost):
		return made, "the amount is 0 or more"
	case input.PageID != "" && !pageIDPattern.MatchString(input.PageID):
		return made, "that isn't a page"
	}
	existing, held, err := request{}, false, error(nil)
	if input.RequestID != "" {
		if existing, held, err = findRequest(input.RequestID); err == nil && (!held || existing.Requester != me) {
			return made, "only your own draft can be sent"
		}
	} else if input.PageID != "" {
		existing, held, err = draftFor(me, input.PageID)
	}
	if err != nil {
		return made, "the requests couldn't be read"
	}
	if held && existing.Status != "draft" && existing.Status != "withdrawn" {
		return made, map[bool]string{true: "it was already sent", false: "it was already decided"}[existing.Status == "waiting"]
	}
	if input.PageID == "" {
		input.PageID = existing.Page
	}
	// The page says whose request it is and what its amount is in; one the
	// person can't read any more leaves it to the workspace they chose.
	facts, found, err := pageFacts{}, false, error(nil)
	if input.PageID != "" {
		if facts, found, err = readPage(input.PageID); err != nil {
			return made, "the page couldn't be read"
		}
		if !found && existing.Page != input.PageID {
			return made, "that isn't a page"
		}
	}
	if found {
		input.Workspace = facts.Workspace
	}
	at := slices.IndexFunc(from.Workspaces, func(each workspace) bool {
		return each.ID == input.Workspace
	})
	if at < 0 {
		return made, "choose a workspace of yours"
	}
	approver, there, err := memberOf(input.Workspace, input.Approver, "")
	if err != nil {
		return made, "the people of this workspace couldn't be read"
	}
	if may, err := mayUse(input.Approver); err != nil || !there || !may[input.Approver] {
		return made, "they can't approve it now; choose someone else"
	}
	return plan{sent: input, existing: existing, held: held, currency: facts.Currency, approver: approver,
		workspace: place{ID: input.Workspace, Name: from.Workspaces[at].Name}}, ""
}

// submit asks for approval: the approver hears of it.
//
//go:wasmexport submit
func submit() int32 {
	from := readTold()
	input, refused := planned(from)
	if refused != "" {
		return fail(refused)
	}
	me, id, err := from.Person.ID, input.existing.ID, error(nil)
	if !input.held {
		if id, err = begin(from, input.PageID); err != nil {
			return fail("the request wasn't sent")
		}
	}
	when := now()
	changed, err := change(`UPDATE requests SET status = 'waiting', title = ?, approver = ?, approver_name = ?, amount = ?, currency = ?, reason = ?,
		page = ?, workspace = ?, workspace_name = ?, note = '', round = round + 1, requester_name = ?, acted_by = ?, acted_name = ?, acted_at = ?, sent_at = ?
		WHERE id = ?`, input.Title, input.approver.ID, input.approver.Name, input.Amount, input.currency, input.Reason, input.PageID, input.workspace.ID,
		input.workspace.Name, from.Person.Name, me, from.Person.Name, when, when, id)
	if err != nil || changed != 1 {
		if !input.held {
			_ = exec(`DELETE FROM requests WHERE id = ? AND status = 'draft'`, id)
		}
		if why := refusedFor(err); why != "" {
			return fail(why)
		}
		return fail("the request wasn't sent")
	}
	tellOf(saidSent, input.approver.ID, me, from.Person.Name, request{Title: input.Title, Amount: input.Amount, Currency: input.currency}, "waiting")
	return output(map[string]string{"requestId": id})
}

// submit_question says what sending this would do, for the person whose
// agent asks to: to whom, what and how much. What can't be sent is refused
// here, and they aren't asked.
//
//go:wasmexport submit_question
func submitQuestion() int32 {
	from := readTold()
	input, refused := planned(from)
	if refused != "" {
		return fail(refused)
	}
	details := []string{saidTitle.with(from.Language, input.Title)}
	if sum := (request{Amount: input.Amount, Currency: input.currency}).sum(from.Language); sum != "" {
		details = append(details, saidAmount.with(from.Language, sum))
	}
	if input.Reason != "" {
		details = append(details, saidReason.with(from.Language, short(input.Reason, 300)))
	}
	return output(map[string]any{"does": saidAsks.with(from.Language, input.approver.Name),
		"details": append(details, saidPlace.with(from.Language, input.workspace.Name))})
}

// begin makes a draft of the person's, about a page or none.
func begin(from told, pageID string) (string, error) {
	id := newID()
	return id, exec(`INSERT INTO requests (id, status, requester, requester_name, page, created_at) VALUES (?, 'draft', ?, ?, ?, ?)`,
		id, from.Person.ID, from.Person.Name, pageID, now())
}

// draftFor is the person's own draft about a page, the first one.
func draftFor(person, pageID string) (request, bool, error) {
	found, err := requestsWhere(`requester = ? AND status = 'draft' AND page = ? ORDER BY created_at, id LIMIT 1`, person, pageID)
	if err != nil || len(found) == 0 {
		return request{}, false, err
	}
	return found[0], true, nil
}

// draft starts a request from a page's or a row's menu, linked to it; the
// person finishes and sends it in the app, which the line opens at the draft.
//
//go:wasmexport draft
func draft() int32 {
	from, input := readTold(), struct {
		PageID string `json:"pageId"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	for _, each := range []string{from.From.Row, from.From.Page} {
		if input.PageID == "" {
			input.PageID = each
		}
	}
	if !pageIDPattern.MatchString(input.PageID) {
		return fail("that isn't a page")
	}
	existing, held, err := draftFor(from.Person.ID, input.PageID)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	id := existing.ID
	if !held {
		if id, err = begin(from, input.PageID); err != nil {
			return fail("the draft wasn't made")
		}
	}
	return output(map[string]string{"requestId": id, "open": "new?draft=" + id})
}

// discard deletes one of the person's own drafts, never sent.
//
//go:wasmexport discard
func discard() int32 {
	from, input := readTold(), struct {
		RequestID string `json:"requestId"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	gone, err := change(`DELETE FROM requests WHERE id = ? AND requester = ? AND status = 'draft'`, input.RequestID, from.Person.ID)
	if err != nil || gone != 1 {
		return fail("only your own draft can be deleted")
	}
	return output(map[string]string{"requestId": input.RequestID})
}

//go:wasmexport approve
func approve() int32 { return act("approved", saidApproved) }

//go:wasmexport reject
func reject() int32 { return act("rejected", saidRejected) }

// withdraw takes back the person's own request while it waits: they can
// change it and send it again, to someone else too.
//
//go:wasmexport withdraw
func withdraw() int32 { return act("withdrawn", saidWithdrawn) }

// withdraw_question says what withdrawing this would do, for the person
// whose agent asks to.
//
//go:wasmexport withdraw_question
func withdrawQuestion() int32 {
	from, input := readTold(), struct {
		RequestID string `json:"requestId"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	existing, held, err := findRequest(input.RequestID)
	switch {
	case err != nil:
		return fail("the requests couldn't be read")
	case !held || existing.Requester != from.Person.ID:
		return fail("no such request")
	case existing.Status == "withdrawn":
		return fail("it was withdrawn")
	case existing.Status != "waiting":
		return fail("it was already decided")
	}
	return output(map[string]any{"does": saidTakesBack.with(from.Language, existing.Title), "details": []string{saidToldTo.with(from.Language, existing.ApproverName)}})
}

// act brings a waiting request to a state the person has the right to bring
// it to, once, with a note, and tells the other of the two.
func act(to string, said saying) int32 {
	from, input := readTold(), struct {
		RequestID string `json:"requestId"`
		Note      string `json:"note"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	me, whose, other := from.Person.ID, "approver", func(item request) (string, string) { return item.Requester, "mine" }
	if to == "withdrawn" {
		whose, other = "requester", func(item request) (string, string) { return item.Approver, "waiting" }
	}
	existing, held, err := findRequest(input.RequestID)
	switch {
	case err != nil:
		return fail("the requests couldn't be read")
	case !held || existing.Requester != me && existing.Approver != me:
		return fail("no such request")
	}
	// Who left the workspace no longer decides its requests.
	if to != "withdrawn" && existing.Approver == me && existing.Status == "waiting" {
		if from.Allowed["pages"] == "" {
			return fail("allow the app to read your pages first")
		}
		if _, err := readMembers(existing.Workspace, "?limit=1"); err != nil {
			return fail("you're no longer in its workspace")
		}
	}
	note := strings.TrimSpace(input.Note)
	changed, err := change(`UPDATE requests SET status = ?, note = ?, acted_by = ?, acted_name = ?, acted_at = ? WHERE id = ? AND status = 'waiting' AND `+whose+` = ?`,
		to, note, me, from.Person.Name, now(), existing.ID, me)
	if why := refusedFor(err); why != "" {
		return fail(why)
	}
	switch {
	case err != nil:
		return fail("it wasn't changed")
	case changed != 1 && existing.Status == "withdrawn":
		return fail("it was withdrawn")
	case changed != 1 && existing.Status != "waiting":
		return fail("it was already decided")
	case changed != 1 && to == "withdrawn" && existing.Requester != me:
		return fail("only its requester withdraws it")
	case changed != 1 && existing.Approver != me && to != "withdrawn":
		return fail("only its approver decides it")
	case changed != 1:
		return fail("it was already decided")
	}
	existing.Note = note
	whom, opens := other(existing)
	tellOf(said, whom, me, from.Person.Name, existing, opens)
	return output(map[string]string{"requestId": existing.ID, "status": to})
}

// speak keeps the language the person reads the app in, for their notices.
//
//go:wasmexport speak
func speak() int32 {
	from, input := readTold(), struct {
		Language string `json:"language"`
	}{}
	if !from.read(&input) || len(input.Language) > 20 {
		return fail("the input isn't JSON")
	}
	if err := exec(`INSERT INTO people (person, language) VALUES (?, ?) ON CONFLICT (person) DO UPDATE SET language = excluded.language`,
		from.Person.ID, input.Language); err != nil {
		return fail("the language wasn't kept")
	}
	return output(nil)
}

// remind tells each person, on weekday mornings, how many requests wait for
// them, and once of a request of theirs whose approver can't decide it.
//
//go:wasmexport remind
func remind() int32 {
	from := readTold()
	if from.Person == nil {
		return output(nil)
	}
	me := from.Person.ID
	language := languageOf(me, "")
	waiting, _, err := requestWindow(`approver = ? AND status = 'waiting'`, waitingOrder, 3, me)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	counted, err := rows(`SELECT COUNT(*) FROM requests WHERE approver = ? AND status = 'waiting'`, me)
	count := 0
	if err != nil || len(counted) != 1 || into(counted[0], &count) != nil {
		return fail("the requests couldn't be read")
	}
	if count > 0 {
		title := saidOne.in(language)
		if count > 1 {
			title = fmt.Sprintf(saidWaiting.in(language), count)
		}
		names := []string{}
		for _, item := range waiting {
			names = append(names, item.RequesterName+": "+short(item.Title, 60))
		}
		_, _ = noticeSelf(title, strings.Join(names, " · "), "waiting")
	}
	stuck, err := untoldStuck(me)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	// One notice of each approver, whatever waits for them: an app's notices
	// to a person an hour are bounded, and those past the bound aren't kept.
	for notices := 0; len(stuck) > 0 && notices < stuckNotices; notices++ {
		approver, titles, others := stuck[0], []string{}, []request{}
		for _, item := range stuck {
			if item.Approver != approver.Approver {
				others = append(others, item)
			} else if first, err := change(`INSERT OR IGNORE INTO stuck_told (request, round) VALUES (?, ?)`, item.ID, item.Round); err == nil && first == 1 {
				titles = append(titles, item.Title)
			}
		}
		stuck = others
		switch len(titles) {
		case 0:
		case 1:
			_, _ = noticeSelf(fmt.Sprintf(saidStuck.in(language), approver.ApproverName), fmt.Sprintf(saidWithdraw.in(language), short(titles[0], 120)), "mine")
		default:
			_, _ = noticeSelf(fmt.Sprintf(saidStuckAll.in(language), approver.ApproverName, len(titles)),
				fmt.Sprintf(saidWithdrawAll.in(language), short(strings.Join(titles, ", "), 240)), "mine")
		}
	}
	return output(nil)
}

// stuckNotices is the most notices a morning tells a person of approvers who
// can't decide their requests; the rest are told the mornings after.
const stuckNotices = 10

// untoldStuck are a person's waiting requests whose approver can't decide
// them now and which they weren't told of, the first sent first, a window of
// them: those told of stay told, so the next morning goes on from there.
// Whom their requests wait for is asked of them all, each approver of a
// workspace once, however many wait — those of the workspaces a morning's
// looks reach, from the one after where the morning before stopped
// (stuck_looked).
func untoldStuck(me string) ([]request, error) {
	const untold = `requester = ? AND status = 'waiting' AND NOT EXISTS (SELECT 1 FROM stuck_told WHERE request = requests.id AND round = requests.round)`
	waits := []sentTo{}
	for past := (sentTo{}); ; {
		found, err := rows(`SELECT workspace, approver, MAX(approver_name) FROM requests WHERE `+untold+` AND (workspace, approver) > (?, ?)
			GROUP BY workspace, approver ORDER BY workspace, approver LIMIT ?`, me, past.workspace, past.approver, waitsWindow)
		if err != nil {
			return nil, err
		}
		for _, row := range found {
			if err := into(row, &past.workspace, &past.approver, &past.name); err != nil {
				return nil, err
			}
			waits = append(waits, past)
		}
		if len(found) < waitsWindow {
			break
		}
	}
	after := ""
	if looked, err := rows(`SELECT workspace FROM stuck_looked WHERE person = ?`, me); err == nil && len(looked) == 1 {
		_ = into(looked[0], &after)
	}
	stuck, reached, err := stuckOf(waits, after)
	if err != nil {
		return nil, err
	}
	if reached != after {
		if err := exec(`INSERT INTO stuck_looked (person, workspace) VALUES (?, ?) ON CONFLICT (person) DO UPDATE SET workspace = excluded.workspace`, me, reached); err != nil {
			return nil, err
		}
	}
	if len(stuck) == 0 {
		return nil, nil
	}
	pairs, args := []string{}, []any{me}
	for pair := range stuck {
		if len(pairs) == waitsWindow {
			break
		}
		pairs, args = append(pairs, "(?, ?)"), append(args, pair[0], pair[1])
	}
	found, _, err := requestWindow(untold+` AND (workspace, approver) IN (VALUES `+strings.Join(pairs, ", ")+`)`, waitingOrder, firstWindow, args...)
	return found, err
}

// waitsWindow is how many approvers one read of whom requests wait for gives.
const waitsWindow = 200

func main() {}
