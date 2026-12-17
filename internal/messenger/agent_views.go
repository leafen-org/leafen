package messenger

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"regexp"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A code channel's tabs its agents set, as Slack's (setView, listViews,
// removeView): a page of HTML (shown apart, kept to the addresses its CSP
// names), a diff — the channel's Code tab is the one with no key, anyone's
// to change —, blocks, a canvas or a list of the workspace's, or a pull
// request's link. Each is its owner's to change or take away.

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
	warning := ""
	switch kind {
	case "html":
		if key == "" {
			return nil, slackapi.Refuse("missing_required_arg")
		}
		if (body.Content == "") == (body.File == "") {
			return nil, slackapi.Refuse(map[bool]string{true: "content_file_id_conflict", false: "missing_required_arg"}[body.Content != ""])
		}
		if body.File != "" {
			if _, err := pageFile(ctx, me, me.user.PK, body.File); err != nil {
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
		// The messenger's canvases are commented on by whoever reads them:
		// comment is reading there.
		level := map[string]string{"comment": "read"}[body.Access]
		granting := with(call, map[string]any{"canvas_id": body.Canvas, "access_level": cmpOr(level, body.Access), "channel_ids": channel.ID})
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
		if _, err := w.list(ctx, with(call, map[string]any{"list_id": body.List}), "list_id", "read"); err != nil {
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
	at := slices.IndexFunc(views, func(one store.AgentView) bool {
		return (id != "" && one.ID == id) || (id == "" && one.Key == key && one.Owner == me.app && one.Type == kind)
	})
	if at < 0 && id == "" && slices.ContainsFunc(views, func(one store.AgentView) bool { return one.Key == key && one.Type == kind && one.Owner != me.app }) {
		return nil, slackapi.Refuse("not_view_owner")
	}
	view := store.AgentView{Conversation: channel.PK, ID: id, Key: key, Type: kind, Name: cmpOr(arg(call, "name"), arg(call, "label")), Owner: me.app, OwnerBot: me.user.PK,
		Version: 1, AddedAt: w.now().Unix()}
	if id == "code" {
		view.Owner, view.OwnerBot = "", 0
	}
	if at >= 0 {
		before := views[at]
		view.ID, view.Owner, view.OwnerBot, view.Version, view.AddedAt = before.ID, before.Owner, before.OwnerBot, before.Version+1, before.AddedAt
		if view.Name == "" {
			view.Name = before.Name
		}
		// A page's addresses stay until said again.
		if kept := (viewBody{}); body.CSP == nil && json.Unmarshal([]byte(before.Body), &kept) == nil {
			body.CSP = kept.CSP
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
		if view.ID == "" {
			view.ID = newSecret("Av", 10)
		}
	}
	raw, _ := json.Marshal(body)
	view.Body = string(raw)
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.PutAgentView(view) }); err != nil {
		return nil, slackapi.Refuse("view_creation_failed")
	}
	w.tellViews(ctx, me, channel)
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

// pageFile is the file a page is, as the agent that sets it may read it
// (fileFor): one kept here, no larger than a page may be.
func pageFile(ctx context.Context, me caller, agent int64, id string) (store.File, error) {
	file, err := fileFor(ctx, me, agent, id)
	if err == nil && file.StoredKey == "" {
		err = slackapi.Refuse("file_not_found")
	} else if err == nil && file.Size > mostViewContent {
		err = slackapi.Refuse("content_too_large")
	}
	return file, err
}

// agentViewObject is a tab as listViews says it.
func (w *web) agentViewObject(ctx context.Context, me caller, view store.AgentView) map[string]any {
	body := viewBody{}
	_ = json.Unmarshal([]byte(view.Body), &body)
	object := map[string]any{"view_id": view.ID, "type": view.Type, "content_version": view.Version, "date_added": view.AddedAt}
	for name, value := range map[string]string{"view_key": view.Key, "name": view.Name, "file_id": body.File, "pr_url": body.PR, "canvas_id": body.Canvas, "list_id": body.List} {
		if value != "" {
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
			legacy = append(legacy, map[string]any{"view_id": view.ID, "view_key": view.Key, "label": view.Name, "content_version": view.Version})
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
	body := viewBody{}
	_ = json.Unmarshal([]byte(view.Body), &body)
	object := w.agentViewObject(ctx, me, view)
	if body.File != "" && body.Content == "" {
		// As the agent that set it may read the file now, not as it could.
		file, err := pageFile(ctx, me, view.OwnerBot, body.File)
		if err != nil {
			return nil, err
		}
		content, err := w.service.files.Open(ctx, file.StoredKey)
		if err != nil {
			return nil, err
		}
		read, err := io.ReadAll(io.LimitReader(content, mostViewContent))
		_ = content.Close()
		if err != nil {
			return nil, err
		}
		body.Content = string(read)
	}
	object["content"], object["csp"], object["base_branch"], object["head_branch"] = body.Content, body.CSP, body.Base, body.Head
	if body.Blocks != "" {
		object["blocks"] = json.RawMessage(body.Blocks)
	}
	return slackapi.Result{"view": object}, nil
}
