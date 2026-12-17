package messenger

import (
	"context"
	"encoding/json"
	"slices"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A code channel's canvas as its agent works it, as Slack's: read with its
// comments (getCanvas), written back whole (setCanvasContent) — the
// sections that stayed the same keep their place, and with it the comments
// on them.

const mostCanvasThreads, mostCanvasReplies, mostCanvasSections = 100, 100, 1000

// agentCanvas is the canvas a call names, one of its code channel's tabs,
// where the caller may do as much with it as least says: "read" or "write".
func (w *web) agentCanvas(ctx context.Context, call *slackapi.Call, least string) (caller, store.File, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.File{}, err
	}
	channel, _, err := w.agentChannel(ctx, me, arg(call, "channel"))
	if err != nil {
		return me, store.File{}, err
	}
	if !channel.IsMember {
		return me, store.File{}, slackapi.Refuse("not_authorized")
	}
	views, err := me.data.AgentViews(ctx, channel.PK)
	if err != nil {
		return me, store.File{}, err
	}
	if !slices.ContainsFunc(views, func(one store.AgentView) bool {
		body := viewBody{}
		_ = json.Unmarshal([]byte(one.Body), &body)
		return one.Type == "canvas" && body.Canvas == arg(call, "canvas_id")
	}) {
		return me, store.File{}, slackapi.Refuse("canvas_not_found")
	}
	file, access, err := w.canvasByID(ctx, me, arg(call, "canvas_id"))
	if err != nil {
		return me, file, slackapi.Refuse("canvas_not_found")
	}
	if least == "write" && access == "read" {
		return me, file, slackapi.Refuse("restricted_action")
	}
	return me, file, nil
}

func (w *web) agentGetCanvas(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if format := arg(call, "content_format"); format != "" && format != "markdown" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	me, file, err := w.agentCanvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return nil, slackapi.Refuse("canvas_content_fetch_failed")
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return nil, slackapi.Refuse("canvas_content_fetch_failed")
	}
	comments, err := me.data.Comments(ctx, file.PK, "", 10_000)
	if err != nil {
		return nil, slackapi.Refuse("comments_fetch_failed")
	}
	pks := []int64{}
	for _, one := range comments {
		pks = append(pks, one.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	said := func(one store.Comment) map[string]any {
		return map[string]any{"id": one.ID, "ts": store.TS(one.CreatedAt * 1000), "user_id": people[one.User].ID, "text": one.Text}
	}
	threads, replies := []map[string]any{}, map[string][]map[string]any{}
	for _, one := range comments {
		if one.Thread != "" {
			replies[one.Thread] = append(replies[one.Thread], said(one))
		}
	}
	more := false
	for _, one := range comments {
		if one.Thread != "" || (one.ResolvedAt != 0 && !flag(call, "include_resolved")) {
			continue
		}
		if len(threads) == mostCanvasThreads {
			more = true
			break
		}
		thread := said(one)
		thread["quoted_text"], thread["is_resolved"] = one.Quote, one.ResolvedAt != 0
		answers := replies[one.ID]
		thread["has_more_replies"] = len(answers) > mostCanvasReplies
		thread["replies"] = answers[:min(len(answers), mostCanvasReplies)]
		if thread["replies"] == nil {
			thread["replies"] = []map[string]any{}
		}
		threads = append(threads, thread)
	}
	return slackapi.Result{"canvas_id": file.ID, "title": canvasdoc.TitleText(canvas.Title), "content": canvasdoc.Markdown(canvas.Blocks),
		"comments": threads, "has_more_comments": more}, nil
}

// agentSetCanvasContent writes a canvas's whole Markdown back: each section
// that stayed as it was stays, the rest are taken out or put in where they
// now stand; the same content changes nothing.
func (w *web) agentSetCanvasContent(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	content := arg(call, "content")
	if len(content) > mostViewContent {
		return nil, slackapi.Refuse("content_too_large")
	}
	me, file, err := w.agentCanvas(ctx, call, "write")
	if err != nil {
		return nil, err
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return nil, slackapi.Refuse("canvas_content_fetch_failed")
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return nil, slackapi.Refuse("canvas_content_fetch_failed")
	}
	written, err := canvasdoc.FromMarkdown(content, placesOf(w.origin()))
	if err != nil {
		return nil, badContent("canvas_content_update_failed", err)
	}
	if len(written) > mostCanvasSections {
		return nil, slackapi.Refuse("too_many_sections")
	}
	changes, changed := sectionChanges(canvas.Blocks, written)
	if len(changes) > 0 {
		if err := w.canvases.change(ctx, me, file, changes); err != nil {
			return nil, badContent("canvas_content_update_failed", err)
		}
	}
	return slackapi.Result{"canvas_id": file.ID, "sections_changed_count": changed}, nil
}

// sectionChanges are the edits that make a canvas's blocks the written ones,
// keeping the longest run of blocks that read the same, and how many
// sections that changes. What each block says is written once, and those the
// same at both ends are set aside first, so a small change of a long canvas
// is little work.
func sectionChanges(was, written []canvasdoc.Node) ([]canvasdoc.Change, int) {
	// What a block says, as a number the same for all that say it.
	numbers := map[string]int32{}
	said := func(nodes []canvasdoc.Node) []int32 {
		list := make([]int32, len(nodes))
		for at, node := range nodes {
			text := canvasdoc.Markdown([]canvasdoc.Node{node})
			if _, known := numbers[text]; !known {
				numbers[text] = int32(len(numbers))
			}
			list[at] = numbers[text]
		}
		return list
	}
	old, now := said(was), said(written)
	head, tail := 0, 0
	for head < min(len(old), len(now)) && old[head] == now[head] {
		head++
	}
	for tail < min(len(old), len(now))-head && old[len(old)-1-tail] == now[len(now)-1-tail] {
		tail++
	}
	// The longest common run of the sections between, by what they say: how
	// long it is from each pair on (at most mostCanvasSections).
	width := len(now) - head - tail + 1
	table := make([]uint16, (len(old)-head-tail+1)*width)
	length := func(i, j int) *uint16 { return &table[(i-head)*width+j-head] }
	for i := len(old) - tail - 1; i >= head; i-- {
		for j := len(now) - tail - 1; j >= head; j-- {
			if old[i] == now[j] {
				*length(i, j) = *length(i+1, j+1) + 1
			} else {
				*length(i, j) = max(*length(i+1, j), *length(i, j+1))
			}
		}
	}
	oldEnd, nowEnd := len(old)-tail, len(now)-tail
	changes := []canvasdoc.Change{}
	kept, i, j := "", 0, 0
	put := func(node canvasdoc.Node) {
		node.Attrs["id"] = canvasdoc.NewID()
		if kept == "" {
			changes = append(changes, canvasdoc.Change{Operation: "insert_at_start", Blocks: []canvasdoc.Node{node}})
		} else {
			changes = append(changes, canvasdoc.Change{Operation: "insert_after", Section: kept, Blocks: []canvasdoc.Node{node}})
		}
		kept = node.Attr("id")
	}
	// Inserted ones are put after the last kept or put block, in order; each
	// put block takes a fresh ID, so later ones follow it by that ID.
	fresh := canvasdoc.Fresh(written)
	if head > 0 {
		kept, i, j = was[head-1].Attr("id"), head, head
	}
	for i < oldEnd || j < nowEnd {
		switch {
		case i < oldEnd && j < nowEnd && old[i] == now[j]:
			kept = was[i].Attr("id")
			i, j = i+1, j+1
		case j < nowEnd && (i == oldEnd || *length(i, j+1) >= *length(i+1, j)):
			put(fresh[j])
			j++
		default:
			changes = append(changes, canvasdoc.Change{Operation: "delete", Section: was[i].Attr("id")})
			i++
		}
	}
	same := head + tail + int(*length(head, head))
	return changes, max(len(was)-same, len(written)-same)
}
