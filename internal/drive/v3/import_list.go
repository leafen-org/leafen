package v3

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
)

// What an agent says there is at the source, before anything of it comes:
// each item's path or ID and its folder's, its size, times, owner, sharing,
// and the marks its source has of its content. The import answers from it what
// would come — new, changed, already here, left out and why — so the person
// sees the plan first; then which files' bytes it needs; and at its end what
// was said to be there and never came.

// listedItem is an item as a list gives it: in the shape of Google Drive's
// files, or as `rclone lsjson` writes one. JSON names are read in any case,
// so one field reads both where they differ in case alone.
type listedItem struct {
	ID           string            `json:"id"`
	ParentID     string            `json:"parentId"`
	Path         string            `json:"path"`
	Name         string            `json:"name"`
	Folder       bool              `json:"folder"`
	IsDir        bool              `json:"isDir"`
	Size         *json.Number      `json:"size"`
	MimeType     string            `json:"mimeType"`
	CreatedTime  string            `json:"createdTime"`
	ModifiedTime string            `json:"modifiedTime"`
	ModTime      string            `json:"modTime"`
	Owner        string            `json:"owner"`
	Description  string            `json:"description"`
	Starred      bool              `json:"starred"`
	NoCopy       bool              `json:"copyRequiresWriterPermission"`
	EditorsShare *bool             `json:"writersCanShare"`
	Hashes       map[string]string `json:"hashes"`
	MD5          string            `json:"md5Checksum"`
	SHA256       string            `json:"sha256Checksum"`
	Permissions  json.RawMessage   `json:"permissions"`
	Metadata     map[string]string `json:"metadata"`
	Versions     []listedVersion   `json:"versions"`
	// Parents and Owners are Google's, of which an item has one each.
	Parents []string `json:"parents"`
	Owners  []struct {
		EmailAddress string `json:"emailAddress"`
	} `json:"owners"`
}

// listedVersion is an earlier version of a file's content.
type listedVersion struct {
	ID           string `json:"id"`
	ModifiedTime string `json:"modifiedTime"`
	KeepForever  bool   `json:"keepForever"`
}

// googleEndings are the endings Google's own documents come under, in the
// formats their export gives.
var googleEndings = map[string]string{
	"application/vnd.google-apps.document": ".docx", "application/vnd.google-apps.spreadsheet": ".xlsx",
	"application/vnd.google-apps.presentation": ".pptx",
}

// listMost is the most items one list, or one part of one, names.
const listMost = 2_000_000

func (item *listedItem) folder() bool {
	return item.Folder || item.IsDir || item.MimeType == FolderType || item.MimeType == "inode/directory"
}

// sign is the mark of a file's content a list gives: one of its hashes, the
// same each time, or, with none, its time and size.
func (item *listedItem) sign(size int64, modified string) string {
	hashes := map[string]string{}
	for name, hash := range item.Hashes {
		if hash != "" {
			hashes[strings.ToLower(name)] = strings.ToLower(hash)
		}
	}
	if item.MD5 != "" {
		hashes["md5"] = strings.ToLower(item.MD5)
	}
	if item.SHA256 != "" {
		hashes["sha256"] = strings.ToLower(item.SHA256)
	}
	names := make([]string, 0, len(hashes))
	for name := range hashes {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range append([]string{"sha256", "md5", "sha1"}, names...) {
		if hashes[name] != "" {
			return fmt.Sprintf("%s:%s:%d", name, hashes[name], size)
		}
	}
	return fmt.Sprintf("time:%s:%d", modified, size)
}

// facts is what the list says of the item besides its place and bytes.
func (item *listedItem) facts() *itemFacts {
	first := func(given ...string) string {
		for _, one := range given {
			if one != "" {
				return one
			}
		}
		return ""
	}
	extra := item.Metadata
	facts := &itemFacts{Title: item.Name, Kind: item.MimeType, Owner: strings.ToLower(first(item.Owner, extra["owner"])),
		Created: factsTime(first(item.CreatedTime, extra["btime"])), Modified: factsTime(first(item.ModifiedTime, item.ModTime, extra["mtime"])),
		Description: first(item.Description, extra["description"]), Starred: item.Starred || extra["starred"] == "true",
		NoCopy:      item.NoCopy || extra["copy-requires-writer-permission"] == "true",
		OwnerShares: item.EditorsShare != nil && !*item.EditorsShare || extra["writers-can-share"] == "false"}
	if facts.Owner == "" && len(item.Owners) > 0 {
		facts.Owner = strings.ToLower(item.Owners[0].EmailAddress)
	}
	raw := item.Permissions
	if len(raw) == 0 && extra["permissions"] != "" {
		raw = json.RawMessage(extra["permissions"])
	}
	for _, share := range sharesOf(raw) {
		facts.take(share)
	}
	return facts
}

// sharesOf reads an item's permissions as Google Drive or Microsoft Graph
// (OneDrive, SharePoint) gives them.
func sharesOf(raw json.RawMessage) []sourceShare {
	type identity struct {
		User, Group *struct{ Email, DisplayName string }
	}
	var given []struct {
		Type, Role, EmailAddress, DisplayName, Domain string
		Deleted                                       bool
		Roles                                         []string
		GrantedTo, GrantedToV2                        *identity
		GrantedToIdentities, GrantedToIdentitiesV2    []identity
		Link                                          *struct{ Scope, Type string }
	}
	if len(raw) == 0 || json.Unmarshal(raw, &given) != nil {
		return nil
	}
	var shares []sourceShare
	for _, one := range given {
		if one.Deleted {
			continue
		}
		if one.Role != "" {
			shares = append(shares, sourceShare{Type: one.Type, Role: sourceRole(one.Role, nil), Address: one.EmailAddress, Name: one.DisplayName, Domain: one.Domain})
			continue
		}
		role := ""
		for _, each := range one.Roles {
			if found := sourceRole(each, nil); roleRank[found] > roleRank[role] {
				role = found
			}
		}
		people := slices.Concat(one.GrantedToIdentitiesV2, one.GrantedToIdentities)
		for _, each := range []*identity{one.GrantedToV2, one.GrantedTo} {
			if each != nil && len(people) == 0 {
				people = append(people, *each)
			}
		}
		for _, each := range people {
			if each.User != nil && each.User.Email != "" {
				shares = append(shares, sourceShare{Type: "user", Role: role, Address: each.User.Email, Name: each.User.DisplayName})
			} else if each.Group != nil && each.Group.Email != "" {
				shares = append(shares, sourceShare{Type: "group", Role: role, Address: each.Group.Email, Name: each.Group.DisplayName})
			}
		}
		if one.Link != nil {
			switch one.Link.Scope {
			case "anonymous":
				shares = append(shares, sourceShare{Type: "anyone", Role: role})
			case "organization":
				shares = append(shares, sourceShare{Type: "domain", Role: role})
			}
		}
	}
	return shares
}

// listWindow is how many listed items one write keeps.
const listWindow = 250

// receiveList keeps a list, or the next part of one, and answers the plan:
// the import as it stands with what the list says there is. The list goes
// through a stage of its own (import_list_stage.go), so the server holds a
// window of it however long it is.
func (api *API) receiveList(response http.ResponseWriter, request *http.Request, run *importRun, one *importRow) {
	ctx := request.Context()
	if !one.door {
		writeInvalid(response, "This import takes ZIPs, not a list.")
		return
	}
	stage, err := openStage(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer stage.close()
	err = stage.read(ctx, request.Body)
	var tooLong *http.MaxBytesError
	if errors.As(err, &tooLong) {
		writeError(response, http.StatusRequestEntityTooLarge, "uploadTooLarge", "The list is larger than this server takes at once; send it in parts.")
		return
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	if err := stage.place(ctx, run); err != nil {
		writeBackendError(response)
		return
	}
	for start := 1; start <= stage.count; start += listWindow {
		items, placed, err := stage.window(ctx, start, start+listWindow)
		if err != nil {
			writeBackendError(response)
			return
		}
		if err := run.commit(ctx, func(q querier, _ *importTally) error {
			return run.keepListed(ctx, q, items, placed)
		}); err != nil {
			doorFailure(response, err)
			return
		}
		if err := run.turns.next(ctx); err != nil {
			return
		}
	}
	if err := run.recount(ctx); err != nil {
		doorFailure(response, err)
		return
	}
	api.answerImportWith(response, request, run.person, run.id, nil)
}

// keepListed writes a turn of listed items, each with whether its bytes
// have to come.
func (run *importRun) keepListed(ctx context.Context, q querier, items []listedItem, placed []string) error {
	coming := make([]incoming, 0, len(items))
	created := map[string]string{}
	for at := range items {
		item, one := &items[at], incoming{path: placed[at], folder: items[at].folder()}
		if one.path == "" || importJunk(one.path) {
			coming = append(coming, incoming{})
			continue
		}
		facts := item.facts()
		one.size = -1
		if item.Size != nil {
			if size, err := item.Size.Int64(); err == nil {
				one.size = size
			}
		}
		one.modified, created[one.origin()] = facts.Modified, facts.Created
		if !one.folder {
			one.sign = item.sign(one.size, one.modified)
		}
		named := "path:" + one.origin()
		if item.ID != "" {
			named = "id:" + item.ID
		}
		row := listedRow{named: named, target: one.origin(), beside: one.path, sourceID: item.ID, facts: facts}
		if err := run.list(ctx, q, row); err != nil {
			return err
		}
		versions, err := json.Marshal(item.Versions)
		if err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE import_listed SET target = ?, import_id = ?, folder = ?, size = ?, sign = ?, modified = ?, versions = ?
			WHERE place = ? AND named = ?`, one.origin(), run.id, boolInt(one.folder), one.size, one.sign, one.modified,
			string(versions), run.place, named); err != nil {
			return err
		}
		coming = append(coming, one)
	}
	if err := run.lookUp(ctx, q, coming); err != nil {
		return err
	}
	for _, one := range coming {
		if one.path == "" {
			continue
		}
		state := "in"
		switch {
		case !one.folder && run.settings.leavesOut(one.path, one.size, created[one.origin()], one.modified):
			state = "notWanted"
		case one.known != nil && one.known.gone:
			state = "deletedHere"
		case one.known == nil, !one.folder && !one.known.changed && one.known.sign != one.sign:
			state = "needed"
		case !one.folder && one.known.changed && one.known.sign != one.sign:
			state = "changedHere"
		}
		if _, err := q.ExecContext(ctx, `UPDATE import_listed INDEXED BY import_listed_target SET state = ?, moved = ?
			WHERE place = ? AND target = ? AND import_id = ?`,
			state, boolInt(one.movedFrom != ""), run.place, one.origin(), run.id); err != nil {
			return err
		}
	}
	return nil
}

// ownTitle is an item's own name at the source as the drive would have it: one
// of Google's own files keeps the ending of the format it came in.
func ownTitle(facts *itemFacts, name string) string {
	title := strings.TrimSpace(facts.Title)
	if title == "" || !googleKind(facts.Kind) {
		return title
	}
	if extension := path.Ext(name); extension != "" && !strings.EqualFold(path.Ext(title), extension) {
		title += extension
	}
	return title
}
