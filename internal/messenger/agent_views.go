package messenger

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A code channel's tabs its agents set (the Web API's setView, listViews,
// removeView): a page of HTML (shown apart, kept to the addresses its CSP
// names), a diff — the channel's Code tab is the one with no key, anyone's to
// change —, blocks, a canvas or a list of the workspace's, or a pull request's
// link. Each is its owner's to change or take away.

var viewTypes = []string{"html", "diff", "block_kit", "canvas", "list", "pull_request"}

const (
	mostAgentViews   = 15
	mostPullRequests = 10
	mostViewContent  = 1_000_000
)

// viewBody is what a tab shows, as it is kept.
type viewBody struct {
	Content string   `json:"content,omitempty"`
	File    string   `json:"file_id,omitempty"`
	Canvas  string   `json:"canvas_id,omitempty"`
	List    string   `json:"list_id,omitempty"`
	PR      string   `json:"pr_url,omitempty"`
	Blocks  string   `json:"blocks,omitempty"`
	CSP     []string `json:"csp,omitempty"`
	Access  string   `json:"access_level,omitempty"`
	Base    string   `json:"base_branch,omitempty"`
	Head    string   `json:"head_branch,omitempty"`
	Hash    string   `json:"agent_content_hash,omitempty"`
}

func (w *web) registerAgentViews(api *slackapi.API) {
	api.Handle("agents.conversations.setView", changing(w.agentSetView))
	api.Handle("agents.conversations.listViews", reading(w.agentListViews))
	api.Handle("agents.conversations.removeView", changing(w.agentRemoveView))
	// The messenger's own, for its screens: a channel's tabs (Slack's
	// listViews is its agent's alone) and what one shows.
	api.Handle("agents.conversations.views", reading(w.agentListViews))
	api.Handle("agents.conversations.getView", reading(w.agentGetView))
	api.Handle("agents.conversations.getCanvas", reading(w.agentGetCanvas))
	api.Handle("agents.conversations.setCanvasContent", changing(w.agentSetCanvasContent))
}

var pullRequest = regexp.MustCompile(`^https://github\.com/[^/\s]+/[^/\s]+/pull/\d+/?$`)

func (w *web) agentSetView(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.codeAgent(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, _, err := w.agentChannel(ctx, me, arg(call, "channel_id"))
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_authorized")
	}
	kind, key := cmpOr(arg(call, "type"), "html"), arg(call, "view_key")
	if !slices.Contains(viewTypes, kind) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	body := viewBody{Content: arg(call, "content"), File: arg(call, "file_id"), Canvas: arg(call, "canvas_id"), List: arg(call, "list_id"), PR: arg(call, "pr_url"),
		Base: arg(call, "base_branch"), Head: arg(call, "head_branch"), Hash: arg(call, "agent_content_hash"), Access: arg(call, "access_level")}
	if len(body.Content) > mostViewContent {
		return nil, slackapi.Refuse("content_too_large")
	}
	if given, err := structured(call, "csp", &body.CSP); err != nil {
		return nil, slackapi.Refuse("invalid_csp_domain")
	} else if given {
		if body.File != "" {
			return nil, slackapi.Refuse("csp_file_id_conflict")
		}
		for _, origin := range body.CSP {
			if parsed, err := url.Parse(origin); err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Path != "" && parsed.Path != "/" {
				return nil, slackapi.Refuse("invalid_csp_domain")
			}
		}
	}
	warning, page := "", store.File{}
	switch kind {
	case "html":
		if key == "" {
			return nil, slackapi.Refuse("missing_required_arg")
		}
		if (body.Content == "") == (body.File == "") {
			return nil, slackapi.Refuse(map[bool]string{true: "content_file_id_conflict", false: "missing_required_arg"}[body.Content != ""])
		}
		if body.File != "" {
			if page, err = w.ownPage(ctx, me, channel, body.File); err != nil {
				return nil, err
			}
		}
	case "diff":
		if body.Content == "" {
			return nil, slackapi.Refuse("missing_required_arg")
		}
	case "block_kit":
		blocks, given, err := blocksArg(call)
		if err != nil {
			return nil, err
		}
		if key == "" || !given {
			return nil, slackapi.Refuse("missing_required_arg")
		}
		body.Blocks = blocks
	case "canvas":
		if body.Canvas == "" {
			return nil, slackapi.Refuse("missing_required_arg")
		}
		if _, _, err := w.canvasByID(ctx, me, body.Canvas); err != nil {
			return nil, slackapi.Refuse("canvas_tab_creation_failed")
		}
		body.Access = cmpOr(body.Access, "write")
		if !slices.Contains([]string{"read", "write", "comment"}, body.Access) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		// The channel's people may do with it what the agent let them.
		granting := with(call, map[string]any{"canvas_id": body.Canvas, "access_level": body.Access, "channel_ids": channel.ID})
		owner, file, access, err := w.canvas(ctx, granting, "write")
		if err == nil {
			_, err = w.accessSet(ctx, owner, file, access, granting)
		}
		if err != nil {
			return nil, slackapi.Refuse("canvas_tab_creation_failed")
		}
	case "list":
		if body.List == "" {
			return nil, slackapi.Refuse("missing_required_arg")
		}
		list, err := w.list(ctx, with(call, map[string]any{"list_id": body.List}), "list_id", "read")
		if err != nil {
			return nil, slackapi.Refuse("list_not_found")
		}
		if there, err := listThere(ctx, me, channel, list.file); err != nil {
			return nil, err
		} else if !there {
			return nil, slackapi.Refuse("list_not_found")
		}
	case "pull_request":
		if key == "" || body.PR == "" {
			return nil, slackapi.Refuse("missing_required_arg")
		}
		if parsed, err := url.Parse(body.PR); err != nil || parsed.Scheme != "https" {
			return nil, slackapi.Refuse("invalid_pr_url")
		} else if parsed.Host != "github.com" {
			return nil, slackapi.Refuse("unsupported_pr_host")
		} else if !pullRequest.MatchString(body.PR) {
			return nil, slackapi.Refuse("invalid_pr_url")
		}
		// The messenger reads no pull request's state from GitHub.
		warning = "github_not_connected"
	}
	views, err := me.data.AgentViews(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	id := ""
	if kind == "diff" && key == "" {
		id = "code"
	}
	// A canvas or a list is one tab by what it is, whoever set it; any other
	// is its agent's by its key.
	given := kind == "canvas" || kind == "list"
	at := slices.IndexFunc(views, func(one store.AgentView) bool {
		switch was := keptBody(one); {
		case id != "":
			return one.ID == id
		case given:
			return one.Type == kind && was.Canvas == body.Canvas && was.List == body.List
		}
		return one.Key == key && one.Owner == me.app && one.Type == kind
	})
	if at < 0 && id == "" && !given && slices.ContainsFunc(views, func(one store.AgentView) bool { return one.Key == key && one.Type == kind && one.Owner != me.app }) {
		return nil, slackapi.Refuse("not_view_owner")
	}
	view := store.AgentView{Conversation: channel.PK, ID: id, Key: key, Type: kind, Name: cmpOr(arg(call, "name"), arg(call, "label")), Owner: me.app, OwnerBot: me.user.PK,
		Version: 1, AddedAt: w.now().Unix()}
	if id == "code" {
		view.Owner, view.OwnerBot = "", 0
	}
	// Whether the channel is told of a tab: a new one, and a page of a file it
	// wasn't given yet. gone is the tab one of another file takes the place of.
	told, gone := at < 0, ""
	if at >= 0 {
		before := views[at]
		view.ID, view.Owner, view.OwnerBot, view.Version, view.AddedAt = before.ID, before.Owner, before.OwnerBot, before.Version+1, before.AddedAt
		if view.Name == "" {
			view.Name = before.Name
		}
		was := keptBody(before)
		if kind == "html" && (was.File == "") != (body.File == "") {
			return nil, slackapi.Refuse("view_source_conflict")
		}
		// A page's addresses stay until said again.
		if body.CSP == nil {
			body.CSP = was.CSP
		}
		if body.File != was.File {
			told, gone, view.ID = true, before.ID, ""
		}
	} else {
		pulls := 0
		for _, one := range views {
			if one.Type == "pull_request" {
				pulls++
			}
		}
		if kind == "pull_request" && pulls >= mostPullRequests {
			return nil, slackapi.Refuse("too_many_pull_request_views")
		}
		if kind != "pull_request" && len(views)-pulls >= mostAgentViews {
			return nil, slackapi.Refuse("too_many_views")
		}
	}
	if view.ID == "" {
		view.ID = newSecret("Av", 10)
	}
	if body.File != "" {
		if err := attached(ctx, me, channel, views, cmpOr(gone, view.ID), body.File); err != nil {
			return nil, err
		}
		shared, err := me.data.SharedIn(ctx, page.PK, channel.PK)
		if err != nil {
			return nil, err
		}
		told = told || !shared
	}
	raw, _ := json.Marshal(body)
	view.Body = string(raw)
	line, fresh := int64(0), false
	if err := me.data.Write(ctx, func(writer *store.Writer) (err error) {
		if gone != "" {
			err = writer.DropAgentView(channel.PK, gone)
		}
		if err == nil {
			err = writer.PutAgentView(view)
		}
		if err == nil && told {
			line, fresh, err = w.noteViewAdded(writer, me, channel, view, gone)
		}
		if err == nil && told && body.File != "" {
			err = writer.ShareFile(page.PK, channel.PK, line, me.user.PK, w.now())
		}
		return err
	}); err != nil {
		return nil, slackapi.Refuse("view_creation_failed")
	}
	w.tellViews(ctx, me, channel)
	if line != 0 {
		w.tellViewAdded(ctx, me, channel, line, fresh)
	}
	if told && body.File != "" {
		w.tellFileShared(ctx, me, channel, body.File, me.user.ID)
	}
	answer := slackapi.Result{"channel_id": channel.ID, "view_id": view.ID, "type": kind, "content_version": view.Version}
	if body.File != "" {
		answer["file_id"] = body.File
	}
	if body.Canvas != "" {
		answer["canvas_id"] = body.Canvas
	}
	if warning != "" {
		answer["warning"] = warning
	}
	return answer, nil
}

// agentViewObject is a tab as listViews says it, to whoever asks (tabNamed).
func (w *web) agentViewObject(ctx context.Context, me caller, view store.AgentView) map[string]any {
	body := keptBody(view)
	name, key := w.tabNamed(ctx, me, view, body)
	object := map[string]any{"view_id": view.ID, "type": view.Type, "content_version": view.Version, "date_added": view.AddedAt}
	for name, value := range map[string]string{"view_key": key, "name": name, "file_id": body.File, "pr_url": body.PR, "canvas_id": body.Canvas, "list_id": body.List} {
		// One whose key isn't said has a file they don't read.
		if value != "" && (name != "file_id" || key != "") {
			object[name] = value
		}
	}
	if view.OwnerBot != 0 {
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{view.OwnerBot}); err == nil {
			if person, ok := people[view.OwnerBot]; ok {
				object["owner_bot_user_id"] = person.ID
			}
		}
	}
	return object
}

// viewsPlace is the code channel a call about its tabs names: an agent's, or
// a person's who reads it.
func (w *web) viewsPlace(ctx context.Context, call *slackapi.Call) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, _, err := w.agentChannel(ctx, me, cmpOr(arg(call, "channel_id"), arg(call, "channel")))
	if err != nil {
		return me, channel, err
	}
	if !readable(me, channel) {
		return me, channel, slackapi.Refuse("channel_not_found")
	}
	return me, channel, nil
}

func (w *web) agentListViews(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.viewsPlace(ctx, call)
	if err != nil {
		return nil, err
	}
	views, err := me.data.AgentViews(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	session, legacy := []map[string]any{}, []map[string]any{}
	for _, view := range views {
		object := w.agentViewObject(ctx, me, view)
		session = append(session, object)
		if view.Type == "html" {
			name, _ := object["name"].(string)
			key, _ := object["view_key"].(string)
			legacy = append(legacy, map[string]any{"view_id": view.ID, "view_key": key, "label": name, "content_version": view.Version})
		}
	}
	return slackapi.Result{"session_views": session, "views": legacy}, nil
}

func (w *web) agentRemoveView(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.codeAgent(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, _, err := w.agentChannel(ctx, me, arg(call, "channel_id"))
	if err != nil {
		return nil, err
	}
	key, id := arg(call, "view_key"), arg(call, "view_id")
	if (key == "") == (id == "") {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	views, err := me.data.AgentViews(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	matching := slices.DeleteFunc(slices.Clone(views), func(one store.AgentView) bool { return (id != "" && one.ID != id) || (key != "" && one.Key != key) })
	switch {
	case len(matching) == 0:
		return nil, slackapi.Refuse("view_not_found")
	case len(matching) > 1:
		return nil, slackapi.Refuse("ambiguous_view_key")
	case matching[0].Owner != "" && matching[0].Owner != me.app:
		return nil, slackapi.Refuse("not_view_owner")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.DropAgentView(channel.PK, matching[0].ID) }); err != nil {
		return nil, slackapi.Refuse("view_remove_failed")
	}
	w.tellViews(ctx, me, channel)
	return slackapi.Result{"channel_id": channel.ID, "view_id": matching[0].ID}, nil
}

// tellViews has a code channel's people see its tabs as they are.
func (w *web) tellViews(ctx context.Context, me caller, channel store.Channel) {
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "agent_views_changed", "channel_id": channel.ID})
	}
}

// agentGetView is what one tab shows, for the screens: its HTML, diff or
// blocks, with the addresses its page may reach.
func (w *web) agentGetView(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.viewsPlace(ctx, call)
	if err != nil {
		return nil, err
	}
	views, err := me.data.AgentViews(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(views, func(one store.AgentView) bool { return one.ID == arg(call, "view_id") })
	if at < 0 {
		return nil, slackapi.Refuse("view_not_found")
	}
	view := views[at]
	body := keptBody(view)
	object := w.agentViewObject(ctx, me, view)
	if body.File != "" && body.Content == "" {
		file, err := pageShown(ctx, me, view, body.File)
		if err != nil {
			return nil, err
		}
		if body.Content, err = w.pageWords(ctx, file); err != nil {
			return nil, err
		}
	}
	object["content"], object["csp"], object["base_branch"], object["head_branch"] = body.Content, body.CSP, body.Base, body.Head
	if body.Blocks != "" {
		object["blocks"] = json.RawMessage(body.Blocks)
	}
	return slackapi.Result{"view": object}, nil
}
