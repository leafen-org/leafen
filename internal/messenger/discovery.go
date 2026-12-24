package messenger

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/zipentry"
)

// Gathering for a case, as Slack's discovery exports: everything in the
// conversations of some people — private channels and direct messages too —
// and in some channels, between two times, with what messages said before
// they were changed or deleted as far as it is kept (a legal hold keeps it).
// It is in the form of Slack's own exports, and every one is in the record.

func (w *web) registerDiscovery(api *slackapi.API) {
	api.Handle("admin.discovery.create", changing(w.discoveryCreate))
	api.Handle("admin.discovery.list", reading(w.discoveryList))
}

func discoverySigned(id, person string) string { return "discovery:" + id + ":" + person }

func (w *web) discoveryObject(ctx context.Context, me caller, one store.DiscoveryExport) (map[string]any, error) {
	until := w.now().Add(exportLife).Unix()
	sig, err := w.sign(ctx, discoverySigned(one.ID, me.user.ID), until)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.By})
	if err != nil {
		return nil, err
	}
	channels := []map[string]any{}
	for _, id := range one.Query.Channels {
		name := id
		if channel, err := me.data.AnyChannel(ctx, 0, me.workspace.Org, id); err == nil {
			name = channel.Name
		}
		channels = append(channels, map[string]any{"id": id, "name": name})
	}
	name := exportName(fmt.Sprintf("%s discovery %s.zip", me.workspace.Name, time.Unix(one.CreatedAt, 0).Format("2006-01-02")))
	return map[string]any{"id": one.ID, "users": append([]string{}, one.Query.Users...), "channels": channels, "from": one.Query.From, "to": one.Query.To, "requested_by": people[one.By].ID, "date_created": one.CreatedAt,
		"download_url": fmt.Sprintf("%sdiscovery/%s/%s?as=%s&exp=%d&sig=%s", Prefix, one.ID, url.PathEscape(name), me.user.ID, until, sig)}, nil
}

func (w *web) discoveryCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	from, err := number(call, "from", 0)
	if err != nil {
		return nil, err
	}
	to, err := number(call, "to", 0)
	if err != nil || from < 0 || to < 0 || to != 0 && to <= from {
		return nil, slackapi.Refuse("invalid_time")
	}
	one := store.DiscoveryExport{Org: me.workspace.Org, By: me.user.PK, CreatedAt: w.now().Unix(),
		Query: store.DiscoveryQuery{Users: listed(call, "users"), Channels: listed(call, "channels"), From: int64(from), To: int64(to)}}
	for _, id := range one.Query.Users {
		if _, err := me.data.PersonByID(ctx, me.workspace, id); err != nil {
			return nil, found(err, "user_not_found")
		}
	}
	for _, id := range one.Query.Channels {
		if _, err := w.anyChannel(ctx, me, id); err != nil {
			return nil, err
		}
	}
	if len(one.Query.Users)+len(one.Query.Channels) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if one.ID, err = ids.Named("Ex", 12); err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddDiscovery(one); err != nil {
			return err
		}
		return w.audit(writer, me, "discovery_export_created", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, map[string]any{"query": one.Query})
	}); err != nil {
		return nil, err
	}
	object, err := w.discoveryObject(ctx, me, one)
	return slackapi.Result{"export": object}, err
}

func (w *web) discoveryList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	most := more(call, 100)
	before, after := keyset(call)
	if before == 0 {
		before = 1 << 60
	}
	list, err := me.data.DiscoveriesBefore(ctx, me.workspace.Org, "", before, after, most+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(list) > most {
		list = list[:most]
		next = keysetOf(list[most-1].CreatedAt, list[most-1].ID)
	}
	objects := []map[string]any{}
	for _, one := range list {
		object, err := w.discoveryObject(ctx, me, one)
		if err != nil {
			return nil, err
		}
		objects = append(objects, object)
	}
	return slackapi.Result{"exports": objects, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// serveDiscovery writes one as it is downloaded.
func (w *web) serveDiscovery(response http.ResponseWriter, request *http.Request) {
	ctx, query, id := request.Context(), request.URL.Query(), request.PathValue("id")
	data := w.service.Data()
	if data == nil || !w.signedOK(ctx, discoverySigned(id, query.Get("as")), query) {
		http.Error(response, "invalid_link", http.StatusForbidden)
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	for _, workspace := range workspaces {
		found, err := data.Discoveries(ctx, workspace.Org, id)
		if err != nil || len(found) == 0 {
			continue
		}
		// Whoever asked still owns the workspace.
		person, err := data.PersonByID(ctx, workspace, query.Get("as"))
		if err != nil || !isOwner(person.Role) || person.Deactivated {
			http.Error(response, "not_an_owner", http.StatusForbidden)
			return
		}
		header := response.Header()
		header.Set("Content-Type", "application/zip")
		header.Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(request.PathValue("name")))
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Cache-Control", "private, no-store")
		archive := zip.NewWriter(response)
		if w.writeDiscovery(ctx, archive, data, workspace, found[0]) != nil {
			// What has gone can't be taken back: the download breaks off.
			panic(http.ErrAbortHandler)
		}
		_ = archive.Close()
		return
	}
	http.NotFound(response, request)
}

func (w *web) writeDiscovery(ctx context.Context, archive *zip.Writer, data *store.Store, workspace store.Workspace, one store.DiscoveryExport) error {
	people, places := []int64{}, []int64{}
	for _, id := range one.Query.Users {
		person, err := data.PersonByID(ctx, workspace, id)
		if err != nil {
			return err
		}
		people = append(people, person.PK)
	}
	for _, id := range one.Query.Channels {
		if channel, err := data.AnyChannel(ctx, 0, workspace.Org, id); err == nil {
			places = append(places, channel.PK)
		}
	}
	conversations, err := data.ConversationsOf(ctx, workspace.Org, people, places)
	if err != nil {
		return err
	}
	put := func(name string, what any) error {
		file, err := zipentry.Create(archive, name)
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(file)
		encoder.SetIndent("", "    ")
		return encoder.Encode(what)
	}
	lists := map[string][]conversationWire{"public": {}, "private": {}, "im": {}, "mpim": {}}
	seen := map[int64]bool{}
	after, until := one.Query.From*1_000_000, one.Query.To*1_000_000
	if until == 0 {
		until = 1 << 62
	}
	me := caller{data: data, workspace: workspace}
	for _, channel := range conversations {
		object := conversationObject(me, channel, nil)
		if object.Members, err = data.MemberIDsKept(ctx, channel.PK); err != nil {
			return err
		}
		lists[channel.Kind] = append(lists[channel.Kind], object)
		folder := channel.Name
		if folder == "" {
			folder = channel.ID
		}
		if err := w.discover(ctx, archive, data, workspace, channel, folder, after, until, seen); err != nil {
			return err
		}
	}
	for kind, name := range map[string]string{"public": "channels.json", "private": "groups.json", "im": "dms.json", "mpim": "mpims.json"} {
		if err := put(name, lists[kind]); err != nil {
			return err
		}
	}
	if err := w.discoverGiven(ctx, archive, me, people, conversations, one.Query, seen); err != nil {
		return err
	}
	named, err := data.PeopleByPK(ctx, workspace, slices.Collect(maps.Keys(seen)))
	if err != nil {
		return err
	}
	users := []userWire{}
	for _, person := range named {
		users = append(users, userRecord(workspace, person))
	}
	slices.SortFunc(users, func(a, b userWire) int { return strings.Compare(a.ID, b.ID) })
	return put("users.json", users)
}

// discoverGiven writes the canvases and lists of those asked about and their
// conversations, deleted ones that are kept among them, with their words:
// canvases.json as Markdown, lists.json as their columns and items — each
// one as it is read, so none is held but the one being written.
func (w *web) discoverGiven(ctx context.Context, archive *zip.Writer, me caller, people []int64, conversations []store.Channel, asked store.DiscoveryQuery, seen map[int64]bool) error {
	places := []int64{}
	for _, channel := range conversations {
		places = append(places, channel.PK)
	}
	to := asked.To
	if to == 0 {
		to = 1 << 60
	}
	files, err := me.data.GivenIn(ctx, me.workspace.Org, people, places, asked.From, to)
	if err != nil {
		return err
	}
	owners := map[int64]string{}
	objectOf := func(file store.File) map[string]any {
		seen[file.User] = true
		object := map[string]any{"id": file.ID, "title": file.Title, "date_created": file.CreatedAt}
		if _, known := owners[file.User]; !known {
			if owner, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User}); err == nil {
				owners[file.User] = owner[file.User].ID
			}
		}
		if id, known := owners[file.User]; known {
			object["user"] = id
		}
		if file.Deleted {
			object["is_deleted"] = true
		}
		return object
	}
	canvases, err := jsonArrayIn(archive, "canvases.json")
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Filetype == store.ListFiletype {
			continue
		}
		object := objectOf(file)
		state, err := me.data.CanvasState(ctx, file.PK)
		if err != nil {
			return err
		}
		canvas, err := canvasdoc.Read(state)
		if err != nil {
			return err
		}
		object["document_content"] = map[string]any{"type": "markdown", "markdown": canvasdoc.Markdown(canvas.Blocks)}
		if err := canvases.add(object); err != nil {
			return err
		}
	}
	if err := canvases.end(); err != nil {
		return err
	}
	lists, err := jsonArrayIn(archive, "lists.json")
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Filetype != store.ListFiletype {
			continue
		}
		object := objectOf(file)
		open := openList{me: me, file: file}
		if open.list, err = me.data.ListOf(ctx, file.PK); err != nil {
			return err
		}
		docs, _, err := w.wholeList(ctx, open, true)
		if err != nil {
			return err
		}
		object["schema"], object["items"] = open.list.Columns, itemObjects(file.ID, open.list.Columns, docs)
		if err := lists.add(object); err != nil {
			return err
		}
	}
	return lists.end()
}

// jsonArray is a file of an export that is a JSON array, written an item at
// a time just as the whole of it at once would be.
type jsonArray struct {
	out   io.Writer
	items int
}

// jsonArrayIn begins one in an archive.
func jsonArrayIn(archive *zip.Writer, name string) (*jsonArray, error) {
	out, err := zipentry.Create(archive, name)
	return &jsonArray{out: out}, err
}

// exportIndent is how an export's JSON files are indented.
const exportIndent = "    "

func (array *jsonArray) add(item any) error {
	raw, err := json.MarshalIndent(item, exportIndent, exportIndent)
	if err != nil {
		return err
	}
	before := ",\n" + exportIndent
	if array.items == 0 {
		before = "[\n" + exportIndent
	}
	array.items++
	if _, err := io.WriteString(array.out, before); err != nil {
		return err
	}
	_, err = array.out.Write(raw)
	return err
}

func (array *jsonArray) end() error {
	closing := "\n]\n"
	if array.items == 0 {
		closing = "[]\n"
	}
	_, err := io.WriteString(array.out, closing)
	return err
}

// discover writes a conversation's messages, a file a day, each with what it
// said before.
func (w *web) discover(ctx context.Context, archive *zip.Writer, data *store.Store, workspace store.Workspace, channel store.Channel, folder string, after, until int64, seen map[int64]bool) error {
	day, messages := "", []map[string]any{}
	put := func() error {
		if len(messages) == 0 {
			return nil
		}
		file, err := zipentry.Create(archive, folder+"/"+day+".json")
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(file)
		encoder.SetIndent("", "    ")
		return encoder.Encode(messages)
	}
	for {
		page, err := data.Written(ctx, channel.PK, after, until, exportPage)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			return put()
		}
		editions, err := data.Editions(ctx, channel.PK, after, page[len(page)-1].TS+1)
		if err != nil {
			return err
		}
		deleted, err := data.KeptDeleted(ctx, channel.PK, after, page[len(page)-1].TS+1)
		if err != nil {
			return err
		}
		who := usersOf(page)
		people, err := data.PeopleByPK(ctx, workspace, who)
		if err != nil {
			return err
		}
		for _, pk := range who {
			seen[pk] = true
		}
		for _, message := range page {
			after = message.TS
			if on := time.UnixMicro(message.TS).UTC().Format("2006-01-02"); on != day {
				if err := put(); err != nil {
					return err
				}
				day, messages = on, []map[string]any{}
			}
			object := w.messageWithFiles(ctx, message, people, workspace.ID)
			if person, ok := people[message.User]; ok {
				object["user"] = person.ID
			}
			w.lastingLinks(ctx, message, object)
			before := []map[string]any{}
			for _, one := range editions[message.TS] {
				said := map[string]any{"text": one.Text, "until": store.TS(one.Until)}
				if one.Blocks != "" {
					said["blocks"] = json.RawMessage(one.Blocks)
				}
				before = append(before, said)
			}
			if len(before) > 0 {
				object["said_before"] = before
			}
			// Files deleted from it that a hold keeps, as they were.
			if files := deleted[message.TS]; len(files) > 0 {
				objects := []map[string]any{}
				for _, file := range files {
					file.Deleted = false
					shown := w.fileObject(ctx, file, people)
					shown["is_deleted"] = true
					objects = append(objects, shown)
				}
				object["files_deleted"] = objects
			}
			messages = append(messages, object)
		}
	}
}
