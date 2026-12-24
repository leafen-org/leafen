package messenger

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/zipentry"
)

// A workspace taken away: an export in the form of a Slack export — users.json,
// channels.json, integration_logs.json, its canvases (export_canvases.go) and a
// folder of days for each public channel —, so whatever reads a Slack export
// reads this one. Slack's .slack-manifest.json is left out: its checksum and
// signature are Slack's own to make, and Slack's import marks an export whose
// manifest doesn't hold as edited. An administrator asks for it and gets its
// address, which downloads it as it is read.

// exportFilesLife is how long the files' addresses in an export open them.
const exportFilesLife = 30 * 24 * time.Hour

func (w *web) registerExport(api *slackapi.API) {
	api.Handle("admin.export.link", changing(w.exportLink))
	api.Handle("admin.export.start", changing(w.exportStart))
	api.Handle("admin.export.list", reading(w.exportsList))
	api.Handle("admin.export.schedule.get", reading(w.exportScheduleGet))
	api.Handle("admin.export.schedule.set", changing(w.exportScheduleSet))
}

func workspaceExport(team, person, from, to string) string {
	return "workspace-export:" + team + ":" + person + ":" + from + ":" + to
}

// exportLink is the address an administrator downloads an export at: of the
// days between two times (from, to), or of all there is.
func (w *web) exportLink(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	from, to, err := exportDays(call)
	if err != nil {
		return nil, err
	}
	address, err := w.exportAddress(ctx, me.workspace, me.user.ID, from, to, w.now().Add(exportLife))
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return w.audit(writer, me, "manual_export_started", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, map[string]any{"from": from, "to": to})
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{"download_url": address}, nil
}

// exportDays are the times a call asks an export between (from, to), 0 for
// either end open.
func exportDays(call *slackapi.Call) (int64, int64, error) {
	from, err := number(call, "from", 0)
	if err != nil {
		return 0, 0, err
	}
	to, err := number(call, "to", 0)
	if err != nil || from < 0 || to < 0 || to != 0 && to <= from {
		return 0, 0, slackapi.Refuse("invalid_arguments")
	}
	return int64(from), int64(to), nil
}

// exportAddress is the path an export downloads at, as one of a workspace's
// administrators (person), of the days between two times (0 for either end
// open), until a time.
func (w *web) exportAddress(ctx context.Context, workspace store.Workspace, person string, from, to int64, until time.Time) (string, error) {
	first, last := strconv.FormatInt(from, 10), strconv.FormatInt(to, 10)
	sig, err := w.sign(ctx, workspaceExport(workspace.ID, person, first, last), until.Unix())
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s export %s.zip", workspace.Name, w.now().Format("2006-01-02"))
	return fmt.Sprintf("%sworkspace-exports/%s/%s?as=%s&from=%s&to=%s&exp=%d&sig=%s", Prefix, workspace.ID, url.PathEscape(exportName(name)), person, first, last, until.Unix(), sig), nil
}

func (w *web) serveWorkspaceExport(response http.ResponseWriter, request *http.Request) {
	ctx, query, team := request.Context(), request.URL.Query(), request.PathValue("team")
	kept := query.Get("export")
	signed := workspaceExport(team, query.Get("as"), query.Get("from"), query.Get("to"))
	if kept != "" {
		signed = exportFileSigned(team, kept, query.Get("as"))
	}
	if !w.signedOK(ctx, signed, query) {
		http.Error(response, "invalid_link", http.StatusForbidden)
		return
	}
	data := w.service.Data()
	if data == nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	workspaces, err := data.Workspaces(ctx)
	at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == team })
	if err != nil || at < 0 {
		http.Error(response, "team_not_found", http.StatusNotFound)
		return
	}
	workspace := workspaces[at]
	// Whoever asked still looks after the workspace.
	person, err := data.PersonByID(ctx, workspace, query.Get("as"))
	if err != nil || !isAdmin(person.Role) || person.Deactivated {
		http.Error(response, "not_an_admin", http.StatusForbidden)
		return
	}
	if kept != "" {
		w.serveExportFile(response, request, data, workspace, kept)
		return
	}
	from, _ := strconv.ParseInt(query.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(query.Get("to"), 10, 64)
	header := response.Header()
	header.Set("Content-Type", "application/zip")
	header.Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(request.PathValue("name")))
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-store")
	archive := zip.NewWriter(response)
	if err := w.writeExport(ctx, archive, data, workspace, person, from, to, func(int) {}); err != nil {
		// What has gone can't be taken back: the download breaks off, so it is
		// never taken for a whole one.
		panic(http.ErrAbortHandler)
	}
	_ = archive.Close()
}

// exportPage is how many messages an export reads at once.
const exportPage = 1000

// writeExport writes a workspace's export; wrote is told how many messages
// more it has.
func (w *web) writeExport(ctx context.Context, archive *zip.Writer, data *store.Store, workspace store.Workspace, as store.Person, from, to int64, wrote func(int)) error {
	put := func(name string, what any) error {
		file, err := zipentry.Create(archive, name)
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(file)
		encoder.SetIndent("", "    ")
		return encoder.Encode(what)
	}
	members, err := data.People(ctx, workspace)
	if err != nil {
		return err
	}
	bots, err := data.Bots(ctx, workspace)
	if err != nil {
		return err
	}
	brought, err := data.BroughtOver(ctx, workspace)
	if err != nil {
		return err
	}
	users := []userWire{}
	for _, person := range slices.Concat(members, bots, brought) {
		users = append(users, userRecord(workspace, person))
	}
	if err := put("users.json", users); err != nil {
		return err
	}
	all, err := data.Conversations(ctx, as.PK, workspace)
	if err != nil {
		return err
	}
	channels, public := []conversationWire{}, []store.Channel{}
	me := caller{data: data, user: store.User{PK: as.PK, ID: as.ID}, workspace: workspace}
	for _, channel := range all {
		// The workspace's own public channels, as Slack exports a workspace's:
		// none of another workspace of the organization its administrator is in.
		if channel.Kind != "public" || !placedIn(channel, workspace.ID) {
			continue
		}
		object := conversationObject(me, channel, nil)
		if object.Members, err = data.MemberIDsKept(ctx, channel.PK); err != nil {
			return err
		}
		channels, public = append(channels, object), append(public, channel)
	}
	if err := put("channels.json", channels); err != nil {
		return err
	}
	// The apps put in and taken out ("App activity", as Slack's export
	// page says it has), all of them.
	logs := []integrationLog{}
	for {
		page, _, err := integrationLogs(ctx, data, workspace.Org, []string{"app_installed", "app_uninstalled"}, "", len(logs), exportPage)
		if err != nil {
			return err
		}
		if logs = append(logs, page...); len(page) < exportPage {
			break
		}
	}
	if err := put("integration_logs.json", logs); err != nil {
		return err
	}
	if err := w.writeCanvases(ctx, archive, data, workspace, public, put); err != nil {
		return err
	}
	until := to * 1_000_000
	if until == 0 {
		until = 1 << 62
	}
	exported := map[string]bool{}
	for _, channel := range public {
		exported[channel.ID] = true
	}
	for _, channel := range public {
		if err := w.exportChannel(ctx, archive, data, workspace, channel, exported, from*1_000_000, until, wrote); err != nil {
			return err
		}
	}
	return nil
}

// exportChannel writes a channel's messages, a file a day, which name no
// channel but those exported with it.
func (w *web) exportChannel(ctx context.Context, archive *zip.Writer, data *store.Store, workspace store.Workspace, channel store.Channel,
	exported map[string]bool, after, until int64, wrote func(int)) error {
	day, first := "", true
	var file io.Writer
	end := func() error {
		if day == "" {
			return nil
		}
		_, err := io.WriteString(file, "\n]\n")
		return err
	}
	for {
		page, err := data.Everything(ctx, channel.PK, after, until, exportPage)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			return end()
		}
		people, err := data.PeopleByPK(ctx, workspace, usersOf(page))
		if err != nil {
			return err
		}
		for _, message := range page {
			after = message.TS
			if on := time.UnixMicro(message.TS).UTC().Format("2006-01-02"); on != day {
				if err := end(); err != nil {
					return err
				}
				if file, err = zipentry.Create(archive, channel.Name+"/"+on+".json"); err != nil {
					return err
				}
				day, first = on, true
				if _, err := io.WriteString(file, "["); err != nil {
					return err
				}
			}
			object := w.messageWithFiles(ctx, message, people, workspace.ID)
			w.lastingLinks(ctx, message, object)
			asExported(object)
			if object, err = namedAmong(object, func(channel string) bool { return exported[channel] }); err != nil {
				return err
			}
			encoded, err := json.Marshal(object)
			if err != nil {
				return err
			}
			between := ",\n"
			if first {
				between, first = "\n", false
			}
			if _, err := io.WriteString(file, between+string(encoded)); err != nil {
				return err
			}
		}
		wrote(len(page))
	}
}

// asExported has a line only this messenger says as itself say it as the
// exports' form has it: a canvas tab's update is the bot's, with who updated
// which.
func asExported(message map[string]any) {
	if message["subtype"] != canvasUpdateSubtype {
		return
	}
	editors, _ := message["editors"].(string)
	message["subtype"], message["user"] = "tabbed_canvas_updated", slackbotID
	message["canvas_update_user_ids"], message["canvas_update_canvas_id"] = strings.Split(editors, ","), message["canvas"]
	if text, _ := message["text"].(string); text == "" {
		title, _ := message["canvas_title"].(string)
		message["text"] = "<@" + strings.ReplaceAll(editors, ",", ">, <@") + "> updated the canvas " + title
	}
}

// lastingLinks has a message's files open for as long as an export is of
// use, by whole addresses.
func (w *web) lastingLinks(ctx context.Context, message store.Stored, object map[string]any) {
	files, _ := object["files"].([]map[string]any)
	w.lastingFiles(ctx, message.Files, files)
}

// lastingFiles has files as they are answered open for as long, by whole
// addresses.
func (w *web) lastingFiles(ctx context.Context, whose []store.File, files []map[string]any) {
	for at, file := range whose {
		if at >= len(files) {
			return
		}
		until := w.now().Add(exportFilesLife).Unix()
		sig, err := w.sign(ctx, "file:"+file.ID, until)
		if err != nil {
			return
		}
		link := fmt.Sprintf("%s%sfiles/%s/%s?exp=%d&sig=%s", w.origin(), Prefix, file.ID, url.PathEscape(file.Name), until, sig)
		files[at]["url_private"], files[at]["url_private_download"] = link, link+"&download=1"
	}
}
