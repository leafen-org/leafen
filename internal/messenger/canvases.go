package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Canvases, as Slack's Web API has them: documents people write together,
// each a file of its own kind — a channel's own canvas
// (conversations.canvases.create), one put at a channel's top
// (canvases.create with a channel_id), or one standing alone — made and
// changed here by Markdown, and on the screens in their room (canvasRooms).
// Its earlier versions, its copy and who may open it are read and changed by
// methods Slack's client has without publishing them (canvases.info,
// canvases.versions.list …); their names and shapes are ours.
func (w *web) registerCanvases(api *slackapi.API) {
	authed := func(effect slackapi.Effect, run func(context.Context, *slackapi.Call) (slackapi.Result, error)) slackapi.Method {
		return slackapi.Method{Authed: true, Effect: effect, MaxBody: 8 << 20, Run: run}
	}
	withPlaces := func(effect slackapi.Effect, run func(context.Context, *slackapi.Call, canvasdoc.Places) (slackapi.Result, error)) slackapi.Method {
		return authed(effect, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
			origin, err := api.Origin(call)
			if err != nil {
				return nil, err
			}
			return run(ctx, call, placesOf(origin))
		})
	}
	api.Handle("canvases.create", withPlaces(slackapi.Changing, w.canvasesCreate))
	api.Handle("conversations.canvases.create", withPlaces(slackapi.Changing, w.conversationsCanvasesCreate))
	api.Handle("canvases.edit", withPlaces(slackapi.Changing, w.canvasesEdit))
	api.Handle("canvases.delete", authed(slackapi.Changing, w.canvasesDelete))
	api.Handle("canvases.sections.lookup", authed(slackapi.Reading, w.canvasesSectionsLookup))
	api.Handle("canvases.access.set", authed(slackapi.Changing, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, file, access, err := w.canvas(ctx, call, "write")
		if err != nil {
			return nil, err
		}
		return w.accessSet(ctx, me, file, access, call)
	}))
	api.Handle("canvases.access.delete", authed(slackapi.Changing, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, file, _, err := w.canvas(ctx, call, "write")
		if err != nil {
			return nil, err
		}
		return w.accessDelete(ctx, me, file, call)
	}))
	api.Handle("canvases.info", authed(slackapi.Reading, w.canvasesInfo))
	api.Handle("canvases.connect", authed(slackapi.Reading, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		return w.canvasesConnect(ctx, api, call)
	}))
	api.Handle("canvases.getContent", authed(slackapi.Reading, w.canvasesGetContent))
	api.Handle("canvases.copy", authed(slackapi.Changing, w.canvasesCopyOrFill))
	api.Handle("canvases.setTemplate", authed(slackapi.Changing, w.canvasesSetTemplate))
	api.Handle("canvases.versions.list", authed(slackapi.Reading, w.canvasesVersions))
	api.Handle("canvases.versions.get", authed(slackapi.Reading, w.canvasesVersion))
	api.Handle("canvases.versions.restore", authed(slackapi.Changing, w.canvasesRestore))
}

var (
	canvasAddress  = regexp.MustCompile(`^/messenger/(?:docs/T[A-Z0-9]+|files(?:/U[A-Z0-9]+)?)/(F[A-Z0-9]+)(?:/|$)`)
	messageAddress = regexp.MustCompile(`^/messenger/archives/([CGD][A-Z0-9]+)/p(\d+)(\d{6})$`)
)

// placesOf finds the files and messages this server's own addresses name.
func placesOf(origin string) canvasdoc.Places {
	path := func(address string) string {
		rest, ok := strings.CutPrefix(address, origin)
		if !ok {
			return ""
		}
		parsed, err := url.Parse(rest)
		if err != nil {
			return ""
		}
		return parsed.Path
	}
	return canvasdoc.Places{
		File: func(address string) string {
			if found := canvasAddress.FindStringSubmatch(path(address)); found != nil {
				return found[1]
			}
			return ""
		},
		Message: func(address string) (string, string) {
			if found := messageAddress.FindStringSubmatch(path(address)); found != nil {
				return found[1], found[2] + "." + found[3]
			}
			return "", ""
		},
	}
}

// structured reads an argument that is an object or a list: as JSON in a
// form, or as itself in a JSON body. It says whether there was one.
func structured(call *slackapi.Call, name string, into any) (bool, error) {
	value, ok := call.Args[name]
	if !ok || value == nil {
		return false, nil
	}
	text, isText := value.(string)
	if !isText {
		kept, err := json.Marshal(value)
		if err != nil {
			return false, slackapi.Refuse("invalid_arguments")
		}
		text = string(kept)
	}
	if strings.TrimSpace(text) == "" {
		return false, nil
	}
	if json.Unmarshal([]byte(text), into) != nil {
		return false, slackapi.Refuse("invalid_arguments")
	}
	return true, nil
}

// names reads an argument that lists IDs: a JSON list, or one written with
// commas.
func names(call *slackapi.Call, name string) ([]string, error) {
	list := []string{}
	if text := arg(call, name); text != "" && !strings.HasPrefix(text, "[") {
		for _, one := range strings.Split(text, ",") {
			list = append(list, strings.TrimSpace(one))
		}
		return list, nil
	}
	_, err := structured(call, name, &list)
	return list, err
}

// content is a document_content or title_content.
type content struct {
	Type     string `json:"type"`
	Markdown string `json:"markdown"`
}

// badContent is a refusal of Markdown a canvas can't hold, with the code the
// method answers it by.
func badContent(code string, err error) error {
	bad := &canvasdoc.BadContent{}
	if errors.As(err, &bad) {
		return &slackapi.Error{Code: code, Detail: bad.Detail}
	}
	return err
}

// goneCanvas answers for a canvas deleted while a call was at work on it:
// it isn't there, as it wouldn't have been a moment later.
func goneCanvas(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return slackapi.Refuse("canvas_not_found")
	}
	return err
}

// canvasByID is a canvas as a person may open it, and what they may do:
// "read", "write" or "owner".
func (w *web) canvasByID(ctx context.Context, me caller, id string) (store.File, string, error) {
	file, access, err := w.givenByID(ctx, me, id)
	if errors.Is(err, store.ErrNotFound) || err == nil && file.Filetype != store.CanvasFiletype {
		err = slackapi.Refuse("canvas_not_found")
	}
	return file, access, err
}

// canvas is the canvas a call names, refused to someone who may do less
// than least with it.
func (w *web) canvas(ctx context.Context, call *slackapi.Call, least string) (caller, store.File, string, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.File{}, "", err
	}
	file, access, err := w.canvasByID(ctx, me, arg(call, "canvas_id"))
	if err != nil {
		return me, file, access, err
	}
	if least == "owner" && access != "owner" || least == "write" && access == "read" {
		return me, file, access, slackapi.Refuse("restricted_action")
	}
	return me, file, access, nil
}

func (w *web) canvasesCreate(ctx context.Context, call *slackapi.Call, places canvasdoc.Places) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var channel *store.Channel
	if id := arg(call, "channel_id"); id != "" {
		found, err := w.tabChannel(ctx, me, id, tabRow)
		if err != nil {
			return nil, err
		}
		if found.ExtShared {
			if err := w.refuseAcross(ctx, me, me.workspace.ID, "canvases"); err != nil {
				return nil, err
			}
		}
		channel = &found
	}
	file, err := w.newCanvas(ctx, me, call, places, channel, false)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"canvas_id": file.ID}, nil
}

func (w *web) conversationsCanvasesCreate(ctx context.Context, call *slackapi.Call, places canvasdoc.Places) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel_id"), tabRow)
	if err != nil {
		return nil, err
	}
	if channel.ExtShared {
		if err := w.refuseAcross(ctx, me, me.workspace.ID, "canvases"); err != nil {
			return nil, err
		}
	}
	if id, _, err := me.data.ChannelCanvas(ctx, channel.PK); err != nil {
		return nil, err
	} else if id != "" {
		return nil, slackapi.Refuse("channel_canvas_already_exists")
	}
	file, err := w.newCanvas(ctx, me, call, places, &channel, true)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"canvas_id": file.ID}, nil
}

func (w *web) canvasesEdit(ctx context.Context, call *slackapi.Call, places canvasdoc.Places) (slackapi.Result, error) {
	me, file, _, err := w.canvas(ctx, call, "write")
	if err != nil {
		return nil, err
	}
	asked := []struct {
		Operation string   `json:"operation"`
		Section   string   `json:"section_id"`
		Document  *content `json:"document_content"`
		Title     *content `json:"title_content"`
	}{}
	if given, err := structured(call, "changes", &asked); err != nil {
		return nil, err
	} else if !given || len(asked) != 1 {
		// One change a call, as Slack's.
		return nil, slackapi.Refuse("invalid_arguments")
	}
	change := canvasdoc.Change{Operation: asked[0].Operation, Section: asked[0].Section}
	switch change.Operation {
	case "rename":
		if asked[0].Title == nil || asked[0].Title.Type != "markdown" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		change.Blocks, err = canvasdoc.Line(asked[0].Title.Markdown, places)
	case "delete":
		if change.Section == "" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	case "insert_after", "insert_before", "insert_at_start", "insert_at_end", "replace":
		beside := change.Operation == "insert_after" || change.Operation == "insert_before"
		if asked[0].Document == nil || asked[0].Document.Type != "markdown" || beside && change.Section == "" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		change.Blocks, err = canvasdoc.FromMarkdown(asked[0].Document.Markdown, places)
	default:
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if err != nil {
		return nil, badContent("canvas_editing_failed", err)
	}
	if err := w.canvases.change(ctx, me, file, []canvasdoc.Change{change}); errors.Is(err, canvasdoc.ErrNoSection) {
		return nil, &slackapi.Error{Code: "canvas_editing_failed", Detail: "section_id not found: " + change.Section}
	} else if err != nil {
		return nil, badContent("canvas_editing_failed", err)
	}
	return slackapi.Result{}, nil
}

// canvasesDelete deletes a canvas for good, as its owner or a workspace
// admin may.
func (w *web) canvasesDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, access, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	if err := w.mayDelete(ctx, me, access); err != nil {
		return nil, err
	}
	return slackapi.Result{}, goneCanvas(w.deleteForNow(ctx, me, file))
}

// canvasesConnect answers the address of a canvas's live connection, with a
// one-use ticket for it, and what the caller may do there.
func (w *web) canvasesConnect(ctx context.Context, api *slackapi.API, call *slackapi.Call) (slackapi.Result, error) {
	me, file, access, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	origin, err := api.Origin(call)
	if err != nil {
		return nil, err
	}
	ticket, err := w.canvases.ticket(me, file.ID)
	if err != nil {
		return nil, err
	}
	w.noteOpened(ctx, me, file)
	return slackapi.Result{"url": socketOrigin(origin) + Prefix + "canvases", "room": file.ID, "ticket": ticket, "access": access}, nil
}

// canvasState is a canvas's document as it is now, the changes its screens
// just made in it; one deleted, whose words are kept a day to be put back,
// has none to anything meanwhile.
func (w *web) canvasState(ctx context.Context, me caller, file store.File) ([]byte, error) {
	if !w.canvases.server.FlushRoom(ctx, file.ID) {
		return nil, errors.New("messenger: a canvas's changes aren't kept yet")
	}
	if now, err := me.data.FileByID(ctx, file.ID); err != nil || now.Deleted {
		return nil, goneCanvas(store.ErrNotFound)
	}
	state, err := me.data.CanvasState(ctx, file.PK)
	return state, goneCanvas(err)
}

func (w *web) canvasesSectionsLookup(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, _, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	asked := struct {
		Types    []string `json:"section_types"`
		Contains string   `json:"contains_text"`
	}{}
	if given, err := structured(call, "criteria", &asked); err != nil {
		return nil, err
	} else if !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	for _, kind := range asked.Types {
		if canvasdoc.SectionTypes[kind] == nil {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return nil, err
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return nil, err
	}
	sections := []map[string]any{}
	for _, section := range canvasdoc.Lookup(canvas.Blocks, canvasdoc.Criteria{Types: asked.Types, Contains: asked.Contains}) {
		sections = append(sections, map[string]any{"id": section.ID})
	}
	return slackapi.Result{"sections": sections}, nil
}

// canvasesGetContent answers a canvas's content, as Slack's: the whole of it
// as the Markdown its create and edit take, or as HTML (content_type) —
// and, for the screens, its title and the Markdown as a document_content.
func (w *web) canvasesGetContent(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	kind := cmp.Or(arg(call, "content_type"), "markdown")
	if kind != "markdown" && kind != "html" {
		return nil, slackapi.NotOneOf("content_type")
	}
	me, file, _, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return nil, err
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return nil, err
	}
	markdown := canvasdoc.Markdown(canvas.Blocks)
	content := markdown
	if kind == "html" {
		if content, err = markdownHTML(markdown); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{"content": content, "canvas_id": file.ID, "title": canvasdoc.TitleText(canvas.Title),
		"document_content": map[string]any{"type": "markdown", "markdown": markdown}}, nil
}

// canvasesCopy makes the caller a canvas of their own with another's content
// as it is now, its variables filled with what is given for them by name
// (variables), titled as asked (title, its own without one), at a channel's
// top when one is named.
func (w *web) canvasesCopy(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, _, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	var channel *store.Channel
	if id := arg(call, "channel_id"); id != "" {
		found, err := w.tabChannel(ctx, me, id, tabRow)
		if err != nil {
			return nil, err
		}
		channel = &found
	}
	state, err := w.canvasState(ctx, me, file)
	if err != nil {
		return nil, err
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	if _, err := structured(call, "variables", &values); err != nil {
		return nil, err
	}
	if canvas, err = canvasdoc.Filled(canvas, values); err != nil {
		return nil, slackapi.Refuse("values_too_long")
	}
	if title := arg(call, "title"); title != "" {
		canvas.Title = []canvasdoc.Node{{Type: canvasdoc.Text, Text: title}}
	}
	made, err := w.keepCopyAt(ctx, call, me, canvasdoc.Canvas{Title: canvas.Title, Cover: canvas.Cover, Blocks: canvasdoc.Fresh(canvas.Blocks)}, channel)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"canvas_id": made.ID}, nil
}

func (w *web) canvasesSetTemplate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, _, err := w.canvas(ctx, call, "write")
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetTemplate(file.PK, flag(call, "template"))
	}); err != nil {
		return nil, err
	}
	w.announceGiven(ctx, me, file)
	return slackapi.Result{}, nil
}

// canvasesInfo is what a canvas's screen shows around it: its title, what
// the caller may do, whose it is, who may open it, and its last edit.
func (w *web) canvasesInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, access, err := w.canvas(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	record, err := me.data.CanvasOf(ctx, file.PK)
	if err != nil {
		return nil, goneCanvas(err)
	}
	grants, err := me.data.FileGrants(ctx, file.PK)
	if err != nil {
		return nil, err
	}
	wanted := []int64{file.User, record.EditedBy}
	for _, grant := range grants {
		wanted = append(wanted, grant.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, wanted)
	if err != nil {
		return nil, err
	}
	users, channels := w.sharing(ctx, me, grants, people)
	comments, err := me.data.MayComment(ctx, me.user.PK, file)
	if err != nil {
		return nil, err
	}
	canvas := map[string]any{"id": file.ID, "title": file.Title, "access": access, "can_comment": comments, "viewers": w.viewers(ctx, me, file), "owner": people[file.User].ID, "created": file.CreatedAt,
		"updated": record.EditedAt, "everyone": file.EveryoneLevel(), "owner_shares": file.OwnerShares, "is_template": record.Template, "is_empty": record.Words == "",
		"users": users, "channels": channels, "can_share": access != "read" && w.shareAllowed(ctx, me, file) == nil}
	if person, ok := people[record.EditedBy]; ok {
		canvas["updated_by"] = person.ID
	}
	if file.Home != 0 {
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, file.Home); err == nil {
			canvas["channel_canvas_of"] = channel.ID
		}
	}
	return slackapi.Result{"canvas": canvas}, nil
}
