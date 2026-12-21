//go:build wasip1

package main

import (
	"slices"
	"strings"
)

// The requests a person sees, sent ones alone: those they sent, those sent
// to them or they ever decided, and those of the workspaces they are one of
// the people of. Each is read by an index of its own (data/4-seen.sql), so
// a window or a count is as much work as what it gives, whatever the
// history holds.

// seenWindow is the condition a window of what a person sees is read by: a
// window of each way they see a request, in the order the window is, those
// joined and the window taken of them; where is what else holds, after an
// AND, with its values.
func seenWindow(places []place, person, where string, whereArgs []any, order string, limit int) (string, []any) {
	ways := []struct {
		from string
		args []any
	}{{`requester = ?`, []any{person}}, {`approver = ?`, []any{person}},
		{`id IN (SELECT request FROM events WHERE approver = ?)`, []any{person}}}
	for _, each := range places {
		ways = append(ways, struct {
			from string
			args []any
		}{`workspace = ?`, []any{each.ID}})
	}
	parts, args := []string{}, []any{}
	for _, way := range ways {
		parts = append(parts, `SELECT id FROM (SELECT id FROM requests WHERE status <> 'draft' AND `+way.from+where+` ORDER BY `+order+` LIMIT ?)`)
		args = append(append(append(args, way.args...), whereArgs...), limit)
	}
	return `id IN (` + strings.Join(parts, ` UNION `) + `)`, args
}

// seen is the condition for the requests a person sees, sent ones alone,
// and its values: for one request, by its id, or a few found otherwise.
func seen(places []place, person string) (string, []any) {
	args := []any{person, person, person}
	marks := []string{}
	for _, each := range places {
		marks, args = append(marks, "?"), append(args, each.ID)
	}
	return `status <> 'draft' AND (requester = ? OR approver = ? OR id IN (SELECT request FROM events WHERE approver = ?) OR workspace IN (` +
		strings.Join(marks, ", ") + `))`, args
}

// overview is the person's own view: the first window of what waits for
// them and of what they asked for (more reads on), how many requests they
// see in each state, and the draft a notice opens at where it names one.
//
//go:wasmexport overview
func overview() int32 {
	from, input := readTold(), struct {
		Draft string `json:"draft"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	me := from.Person.ID
	waiting, waitingMore, err := requestWindow(`approver = ? AND status = 'waiting'`, waitingOrder, firstWindow, me)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	mine, mineMore, err := requestWindow(`requester = ?`, mineOrder, firstWindow, me)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	if err := markStuck(mine); err != nil {
		return fail("the requests couldn't be read")
	}
	places := placesOf(from)
	counts, err := countsOf(places, me)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	shown := map[string]any{"me": me, "waiting": waiting, "waitingMore": waitingMore, "mine": mine, "mineMore": mineMore, "counts": counts,
		"places": places, "allowed": from.Allowed["pages"] != "", "language": languageOf(me, "")}
	if input.Draft != "" {
		if found, err := requestsWhere(`id = ? AND requester = ? AND status = 'draft'`, input.Draft, me); err == nil && len(found) == 1 {
			shown["draft"] = found[0]
		}
	}
	return output(shown)
}

// The windows of the person's own lists: what waits for them, oldest first,
// and what they asked for, newest first.
const (
	firstWindow  = 50
	waitingOrder = `sent_at, id`
	mineOrder    = `created_at DESC, id DESC`
)

// more is the next window of what waits for the person ("waiting") or of
// what they asked for ("mine"), on from the last one read.
//
//go:wasmexport more
func more() int32 {
	from, input := readTold(), struct {
		Which string `json:"which"`
		Past  struct {
			At string `json:"at"`
			ID string `json:"id"`
		} `json:"past"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	me := from.Person.ID
	var found []request
	var further bool
	var err error
	switch input.Which {
	case "waiting":
		found, further, err = requestWindow(`approver = ? AND status = 'waiting' AND (sent_at, id) > (?, ?)`, waitingOrder, firstWindow,
			me, input.Past.At, input.Past.ID)
	case "mine":
		found, further, err = requestWindow(`requester = ? AND (created_at, id) < (?, ?)`, mineOrder, firstWindow, me, input.Past.At, input.Past.ID)
		if err == nil {
			err = markStuck(found)
		}
	default:
		return fail("which is waiting or mine")
	}
	if err != nil {
		return fail("the requests couldn't be read")
	}
	return output(map[string]any{"requests": found, "more": further})
}

// countsOf counts the requests a person sees in each state: their
// workspaces' as the file keeps them counted, and their own elsewhere.
func countsOf(places []place, person string) (map[string]int, error) {
	marks, args := []string{}, []any{}
	for _, each := range places {
		marks, args = append(marks, "?"), append(args, each.ID)
	}
	// Of no workspaces, IN () holds for none.
	in := strings.Join(marks, ", ")
	counted, err := rows(`SELECT status, SUM(n) FROM request_counts WHERE workspace IN (`+in+`) GROUP BY status
		UNION ALL SELECT status, COUNT(*) FROM requests WHERE id IN (SELECT id FROM requests WHERE requester = ? UNION SELECT id FROM requests WHERE approver = ?
		UNION SELECT request FROM events WHERE approver = ?) AND status <> 'draft' AND workspace NOT IN (`+in+`) GROUP BY status`,
		append(append(args, person, person, person), args...)...)
	counts := map[string]int{}
	for _, row := range counted {
		status, count := "", 0
		if into(row, &status, &count) == nil {
			counts[status] += count
		}
	}
	return counts, err
}

// summary is where the person stands, in numbers and places: what an agent
// starts from, whose lists come a window at a time.
//
//go:wasmexport summary
func summary() int32 {
	from := readTold()
	if !from.read(&struct{}{}) {
		return fail("the input isn't JSON")
	}
	me, places := from.Person.ID, placesOf(from)
	counts, err := countsOf(places, me)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	numbers, err := rows(`SELECT (SELECT COUNT(*) FROM requests WHERE approver = ? AND status = 'waiting'),
		(SELECT COUNT(*) FROM requests WHERE requester = ? AND status = 'waiting'), (SELECT COUNT(*) FROM requests WHERE requester = ? AND status = 'draft')`, me, me, me)
	forMe, mine, drafts := 0, 0, 0
	if err != nil || len(numbers) != 1 || into(numbers[0], &forMe, &mine, &drafts) != nil {
		return fail("the requests couldn't be read")
	}
	return output(map[string]any{"waitingForPerson": forMe, "sentWaiting": mine, "drafts": drafts, "counts": counts, "places": places})
}

// sentTo is whom a request waits for, in which workspace, by the name it was
// sent to them under.
type sentTo struct {
	workspace, approver, name string
}

// markStuck marks the waiting requests among items whose approver can't
// decide them now (stuckOf).
func markStuck(items []request) error {
	waits := []sentTo{}
	for _, item := range items {
		if item.Status == "waiting" {
			waits = append(waits, sentTo{item.Workspace, item.Approver, item.ApproverName})
		}
	}
	stuck, _, err := stuckOf(waits, "")
	for index, item := range items {
		if item.Status == "waiting" {
			items[index].Stuck = stuck[[2]string{item.Workspace, item.Approver}]
		}
	}
	return err
}

// stuckOf are those of waits, by workspace and approver, who can't decide
// now: they may not use the app, or left the workspace. One
// still there is found by the name they were sent under, else by going
// through the workspace's people once for all its approvers not found so —
// at most stuckLooks requests of the people a run: past them nobody more is
// said to have left, and a person who couldn't be read never is. The
// workspaces are looked at in turn from the first after the one named, back
// round to the first, and it answers the last it was through with: a run
// that goes on from there reaches every workspace in a few, however many
// before it keep their approvers. One whose people a whole run's looks don't
// reach is passed over, rather than taking every run's.
func stuckOf(waits []sentTo, after string) (map[[2]string]bool, string, error) {
	approvers := []string{}
	for _, wait := range waits {
		if !slices.Contains(approvers, wait.approver) {
			approvers = append(approvers, wait.approver)
		}
	}
	may, stuck := map[string]bool{}, map[[2]string]bool{}
	for chunk := range slices.Chunk(approvers, 200) {
		answered, err := mayUse(chunk...)
		if err != nil {
			return stuck, after, err
		}
		for person, can := range answered {
			may[person] = can
		}
	}
	// The approvers to look for in each workspace, by the name they were sent under.
	sought, order := map[string]map[string]string{}, []string{}
	for _, wait := range waits {
		if !may[wait.approver] {
			stuck[[2]string{wait.workspace, wait.approver}] = true
			continue
		}
		if sought[wait.workspace] == nil {
			sought[wait.workspace], order = map[string]string{}, append(order, wait.workspace)
		}
		sought[wait.workspace][wait.approver] = wait.name
	}
	if from := slices.IndexFunc(order, func(workspace string) bool { return workspace > after }); after != "" && from > 0 {
		order = slices.Concat(order[from:], order[:from])
	}
	looks, reached := stuckLooks, after
	for index, workspace := range order {
		gone, used, out := leftOf(workspace, sought[workspace], looks)
		looks -= used
		for person := range gone {
			stuck[[2]string{workspace, person}] = true
		}
		if out && index > 0 {
			break
		}
		reached = workspace
		if out {
			break
		}
	}
	return stuck, reached, nil
}

// stuckLooks is how many requests of a workspace's people a run makes to
// find who left it.
const stuckLooks = 24

// list is every sent request the person sees, newest first, a window at a
// time, those a status, a workspace and a text find.
//
//go:wasmexport list
func list() int32 {
	from, input := readTold(), struct {
		Workspace string `json:"workspace"`
		Status    string `json:"status"`
		Text      string `json:"text"`
		// Whose keeps those sent to the person ("approver") or by them ("requester").
		Whose string `json:"whose"`
		Limit int    `json:"limit"`
		// Past is the last request of the window before.
		Past struct {
			SentAt string `json:"sentAt"`
			ID     string `json:"id"`
		} `json:"past"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	limit := min(max(input.Limit, 1), 200)
	if input.Limit == 0 {
		limit = 50
	}
	// where holds the filters for a window of each way a person sees
	// requests, read by that way's index; plain the same filters read by
	// none, for the requests a search of the words index found.
	where, plain, whereArgs := "", "", []any{}
	filter := func(column string, value any) {
		where, plain, whereArgs = where+` AND `+column+` = ?`, plain+` AND +`+column+` = ?`, append(whereArgs, value)
	}
	if input.Workspace != "" {
		filter("workspace", input.Workspace)
	}
	if input.Status != "" {
		filter("status", input.Status)
	}
	switch input.Whose {
	case "approver", "requester":
		filter(input.Whose, from.Person.ID)
	case "":
	default:
		return fail("whose is approver or requester")
	}
	past, pastArgs := "", []any{}
	if input.Past.ID != "" {
		past, pastArgs = ` AND (sent_at, id) < (?, ?)`, []any{input.Past.SentAt, input.Past.ID}
	}
	var condition string
	var args []any
	words := ""
	if text := strings.TrimSpace(input.Text); text != "" {
		var err error
		if words, err = wordsFew(text, limit+1); err != nil {
			return fail("the requests couldn't be read")
		}
		if words == "" {
			where += ` AND (instr(lower(title), lower(?)) OR instr(lower(requester_name), lower(?)) OR instr(lower(approver_name), lower(?)) OR instr(lower(reason), lower(?)))`
			whereArgs = append(whereArgs, text, text, text, text)
		}
	}
	if words != "" {
		// The few requests the words are found in, those of them the person sees.
		seenCondition, seenArgs := seen(placesOf(from), from.Person.ID)
		condition = `id IN (SELECT request FROM request_rows WHERE row IN (SELECT rowid FROM request_words WHERE request_words MATCH ?)) AND ` +
			seenCondition + plain + past
		args = append(append(append([]any{words}, seenArgs...), whereArgs...), pastArgs...)
	} else {
		condition, args = seenWindow(placesOf(from), from.Person.ID, where+past, append(whereArgs, pastArgs...), `sent_at DESC, id DESC`, limit+1)
	}
	found, further, err := requestWindow(condition, `sent_at DESC, id DESC`, limit, args...)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	return output(map[string]any{"requests": found, "more": further})
}

// history is a request the person sees, with all that was done to it.
//
//go:wasmexport history
func history() int32 {
	from, input := readTold(), struct {
		RequestID string `json:"requestId"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	condition, args := seen(placesOf(from), from.Person.ID)
	found, err := requestsWhere(`id = ? AND `+condition, append([]any{input.RequestID}, args...)...)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	if len(found) != 1 {
		return fail("no such request")
	}
	events, err := historyOf(input.RequestID)
	if err != nil {
		return fail("the requests couldn't be read")
	}
	return output(map[string]any{"request": found[0], "events": events})
}

// people are whom a request of a workspace may go to, those a text finds.
//
//go:wasmexport people
func people() int32 {
	from, input := readTold(), struct {
		Workspace string `json:"workspace"`
		Text      string `json:"text"`
		Language  string `json:"language"`
	}{}
	if !from.read(&input) {
		return fail("the input isn't JSON")
	}
	found, more, err := peopleOf(input.Workspace, from.Person.ID, strings.TrimSpace(input.Text), input.Language)
	if err != nil {
		return fail("the people of this workspace couldn't be read")
	}
	return output(map[string]any{"people": found, "more": more})
}

// page is what a request about a page takes from it.
//
//go:wasmexport page
func page() int32 {
	from, input := readTold(), struct {
		PageID string `json:"pageId"`
	}{}
	if !from.read(&input) || !pageIDPattern.MatchString(input.PageID) {
		return fail("that isn't a page")
	}
	facts, found, err := readPage(input.PageID)
	if err != nil {
		return fail("the page couldn't be read")
	}
	return output(map[string]any{"found": found, "page": facts})
}
