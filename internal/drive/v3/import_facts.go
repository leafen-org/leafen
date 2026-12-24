package v3

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"
	"time"

	"leafen.org/leafen/internal/drive/store"
)

// What a source says of an item besides its bytes — its ID there, its own
// name, who owns it, when it was made and changed, its star, who has it — is
// kept for the place (import_listed) as it comes: from the files Google
// Takeout puts beside each item when asked for "additional information", or
// from the list an agent sends of what there is (import_list.go). It is
// written on the item once it is here, the same or changed facts alike, and
// what the person changed here since stays theirs. Whom it was shared with is
// kept and told, and never shared by itself (import_shares.go).

// itemFacts are those of one item.
type itemFacts struct {
	// Title is the item's own name, where the export cut it or wrote
	// characters of it otherwise; Kind its type at the source.
	Title       string        `json:"title,omitempty"`
	Kind        string        `json:"kind,omitempty"`
	Owner       string        `json:"owner,omitempty"`
	Created     string        `json:"created,omitempty"`
	Modified    string        `json:"modified,omitempty"`
	Description string        `json:"description,omitempty"`
	Starred     bool          `json:"starred,omitempty"`
	NoCopy      bool          `json:"noCopy,omitempty"`
	OwnerShares bool          `json:"ownerShares,omitempty"`
	Shares      []sourceShare `json:"shares,omitempty"`
}

// sourceShare is who else has an item at the source: a person or group by
// address, everyone of a domain, or anyone with the link.
type sourceShare struct {
	Type    string `json:"type"`
	Role    string `json:"role"`
	Address string `json:"address,omitempty"`
	Name    string `json:"name,omitempty"`
	Domain  string `json:"domain,omitempty"`
}

// googleKind says whether a kind is one of Google's own editors', whose file
// comes in another format under a name with that format's ending.
func googleKind(kind string) bool {
	return strings.HasPrefix(kind, "application/vnd.google-apps.") && kind != FolderType && kind != ShortcutType
}

// factsTime is a time a source gives, as the drive writes times; "" for none.
func factsTime(given string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if at, err := time.Parse(layout, strings.TrimSpace(given)); err == nil && at.Year() > 1900 {
			return at.UTC().Format(timeLayout)
		}
	}
	return ""
}

// sourceRole is a role as the drive names it; "" for one it has none for.
func sourceRole(role string, additional []string) string {
	switch strings.ToLower(role) {
	case "reader", "read", "viewer":
		for _, more := range additional {
			if strings.EqualFold(more, "commenter") {
				return "commenter"
			}
		}
		return "reader"
	case "commenter", "comment":
		return "commenter"
	case "writer", "write", "editor", "edit", "fileorganizer", "organizer":
		return "writer"
	case "owner":
		return "owner"
	}
	return ""
}

// take keeps a permission the source lists among an item's facts: the
// owner's as its owner, anyone else's as a share.
func (facts *itemFacts) take(share sourceShare) {
	share.Address = strings.ToLower(strings.TrimSpace(share.Address))
	switch {
	case share.Role == "":
	case share.Role == "owner":
		facts.Owner = share.Address
	case share.Type == "user" || share.Type == "group":
		if share.Address != "" {
			facts.Shares = append(facts.Shares, share)
		}
	case share.Type == "domain" || share.Type == "anyone":
		facts.Shares = append(facts.Shares, share)
	}
}

// takeoutNote is the file Google Takeout puts beside an item with
// "additional information": plan.docx-info.json beside plan.docx,
// Plans-info.json beside the folder Plans, and plan.docx-info(1).json beside
// plan(1).docx.
var takeoutNote = regexp.MustCompile(`^(.+)-info(\(\d+\))?\.json$`)

// noteMost is the most such a file holds.
const noteMost = 1 << 20

// noteOf reads an entry as one of those files: the item's ID at the source
// and what it says of it, and the path it is beside. A person's own file of
// such a name isn't one unless it says what those do.
func noteOf(entry importEntry) (string, string, *itemFacts) {
	parts := takeoutNote.FindStringSubmatch(entry.path)
	if parts == nil || entry.folder || entry.left != "" || entry.UncompressedSize64 > noteMost {
		return "", "", nil
	}
	opened, err := entry.Open()
	if err != nil {
		return "", "", nil
	}
	defer opened.Close()
	text, err := io.ReadAll(io.LimitReader(opened, noteMost+1))
	if err != nil {
		return "", "", nil
	}
	var said struct {
		Title       *string `json:"title"`
		MimeType    *string `json:"mime_type"`
		Starred     bool    `json:"starred"`
		MayDownload *bool   `json:"viewers_can_download"`
		MayShare    *bool   `json:"editors_can_edit_access"`
		Changed     string  `json:"content_last_modified"`
		ChangedBy   string  `json:"last_modified_by_any_user"`
		Created     string  `json:"created"`
		Permissions []struct {
			ID         string   `json:"id"`
			Type       string   `json:"type"`
			Role       string   `json:"role"`
			Additional []string `json:"additional_roles"`
			Address    string   `json:"email_address"`
			Name       string   `json:"name"`
			Domain     string   `json:"domain"`
			Link       string   `json:"self_link"`
			Deleted    bool     `json:"deleted"`
		} `json:"permissions"`
	}
	if json.Unmarshal(text, &said) != nil || said.Title == nil || said.MimeType == nil || said.Created == "" && said.Permissions == nil {
		return "", "", nil
	}
	facts := &itemFacts{Title: *said.Title, Kind: *said.MimeType, Starred: said.Starred, Created: factsTime(said.Created),
		Modified: factsTime(said.Changed), NoCopy: said.MayDownload != nil && !*said.MayDownload,
		OwnerShares: said.MayShare != nil && !*said.MayShare}
	if facts.Modified == "" {
		facts.Modified = factsTime(said.ChangedBy)
	}
	id := ""
	for _, permission := range said.Permissions {
		// The item's own ID is in its permissions' addresses: …/files/<ID>/permissions/….
		if _, rest, found := strings.Cut(permission.Link, "/files/"); found && id == "" {
			id, _, _ = strings.Cut(rest, "/")
		}
		if !permission.Deleted {
			facts.take(sourceShare{Type: permission.Type, Role: sourceRole(permission.Role, permission.Additional), Address: permission.Address,
				Name: permission.Name, Domain: permission.Domain})
		}
	}
	beside := parts[1]
	if parts[2] != "" {
		extension := path.Ext(beside)
		beside = strings.TrimSuffix(beside, extension) + parts[2] + extension
	}
	return id, beside, facts
}

// archivePaths are the files and folders of an archive, to find the one a
// note is about.
type archivePaths struct {
	files, folders map[string]bool
	// stems are the files by their path without the last ending.
	stems map[string]string
}

func pathsOf(zipped *zip.Reader, layout archiveLayout, source string) archivePaths {
	found := archivePaths{files: map[string]bool{}, folders: map[string]bool{}, stems: map[string]string{}}
	for _, file := range zipped.File {
		entry := layout.place(source, file)
		if entry.path == "" {
			continue
		}
		if entry.folder {
			found.folders[entry.path] = true
			continue
		}
		found.files[entry.path] = true
		if extension := path.Ext(entry.path); extension != "" {
			found.stems[strings.TrimSuffix(entry.path, extension)] = entry.path
		}
		for above := folderOf(entry.path); above != "" && !found.folders[above]; above = folderOf(above) {
			found.folders[above] = true
		}
	}
	return found
}

// target is the import's own name for the item a note is beside: the folder or
// file of that path, or, for one of Google's own files, the file its format's
// ending was put on; "" when the archive hasn't it.
func (found archivePaths) target(beside string, facts *itemFacts) string {
	switch {
	case facts.Kind == FolderType:
		if found.folders[beside] {
			return beside + "/"
		}
	case found.files[beside]:
		return beside
	case googleKind(facts.Kind):
		return found.stems[beside]
	}
	return ""
}

// listedRow is what the source says of an item, as the place keeps it.
type listedRow struct {
	named, target, beside, sourceID string
	facts                           *itemFacts
}

// readNotes keeps what an archive's notes say before anything of it is
// brought in, so an item moved or renamed at the source since an earlier
// import is known by its ID there.
func (run *importRun) readNotes(ctx context.Context, zipped *zip.Reader, layout archiveLayout) error {
	if run.source != "googleDrive" {
		return nil
	}
	var found archivePaths
	var batch []listedRow
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := run.commit(ctx, func(q querier, _ *importTally) error {
			for _, one := range batch {
				if err := run.list(ctx, q, one); err != nil {
					return err
				}
			}
			return nil
		})
		batch = batch[:0]
		return err
	}
	for _, file := range zipped.File {
		if !strings.HasSuffix(file.Name, ".json") {
			continue
		}
		entry := layout.place(run.source, file)
		id, beside, facts := noteOf(entry)
		if facts == nil {
			continue
		}
		if found.files == nil {
			found = pathsOf(zipped, layout, run.source)
		}
		batch = append(batch, listedRow{named: entry.path, target: found.target(beside, facts), beside: beside, sourceID: id, facts: facts})
		if len(batch) >= 200 {
			if err := flush(); err != nil {
				return err
			}
			if err := run.turns.next(ctx); err != nil {
				return err
			}
		}
	}
	return flush()
}

// list keeps what the source says of an item.
func (run *importRun) list(ctx context.Context, q querier, one listedRow) error {
	facts, err := json.Marshal(one.facts)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO import_listed (place, named, target, beside, source_id, facts) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (place, named) DO UPDATE SET target = CASE WHEN excluded.target = '' THEN target ELSE excluded.target END,
		beside = excluded.beside, source_id = excluded.source_id, facts = excluded.facts`,
		run.place, one.named, one.target, one.beside, one.sourceID, string(facts))
	return err
}

// notesAmong are those of the paths that are notes (readNotes).
func (run *importRun) notesAmong(ctx context.Context, q querier, paths []string) (map[string]bool, error) {
	notes := map[string]bool{}
	if len(paths) == 0 {
		return notes, nil
	}
	found, err := idsOf(ctx, q, `SELECT named FROM import_listed WHERE place = ? AND named IN (SELECT value FROM json_each(?))`, run.place, listed(paths))
	for _, one := range found {
		notes[one] = true
	}
	return notes, err
}

// movedTo are, of the origins the place has nothing from, those whose item it
// has from another: moved or renamed at the source since.
func (run *importRun) movedTo(ctx context.Context, q querier, origins []string) (map[string]string, error) {
	moved := map[string]string{}
	if len(origins) == 0 {
		return moved, nil
	}
	// From the origins asked for, each at its line and then at the item of its ID. The lines' key begins with their
	// place, and a query that doesn't name the index would read a place's every line by it.
	rows, err := q.QueryContext(ctx, `SELECT l.target, i.origin FROM json_each(?2) o CROSS JOIN import_listed l INDEXED BY import_listed_target ON l.place = ?1 AND l.target = o.value
		CROSS JOIN import_items i INDEXED BY import_items_source ON i.place = ?1 AND i.source_id = l.source_id AND i.source_id <> ''
		WHERE i.origin <> l.target`, run.place, listed(origins))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var to, from string
		if err := rows.Scan(&to, &from); err != nil {
			return nil, err
		}
		moved[to] = from
	}
	return moved, rows.Err()
}

// follow takes an item an earlier import brought to where the source has it
// now: under its new origin, and, where the person left it as it came, in
// the new folder and under the new name.
func (run *importRun) follow(ctx context.Context, q querier, from, to string) error {
	var id, name, parent string
	if err := q.QueryRowContext(ctx, `SELECT file_id, name, parent_id FROM import_items WHERE place = ? AND origin = ?`, run.place, from).
		Scan(&id, &name, &parent); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE import_items SET origin = ? WHERE place = ? AND origin = ?`, to, run.place, from); err != nil {
		return err
	}
	item, role, err := run.api.find(ctx, q, run.person, id, "writer")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || err == nil && item.Trashed {
		return nil
	}
	if err != nil {
		return err
	}
	at := strings.TrimSuffix(to, "/")
	wanted := metadata{fileChangeWire: fileChangeWire{ModifiedTime: &item.Modified}}
	wantedName := run.nameOf(at)
	if item.Name == name && name != wantedName {
		wanted.Name = &wantedName
	} else {
		wantedName = name
	}
	above, err := run.folder(ctx, q, folderOf(at), nil)
	if err != nil {
		return err
	}
	add, remove := "", ""
	if item.Parent.String == parent && above != parent {
		add, remove = above, parent
	}
	if wanted.Name != nil || add != "" {
		if err := run.api.applyUpdate(ctx, q, run.person, item, role, wanted, add, remove, nil); err != nil {
			return err
		}
	}
	_, err = q.ExecContext(ctx, `UPDATE import_items SET name = ?, parent_id = ? WHERE place = ? AND origin = ?`, wantedName, above, run.place, to)
	return err
}

// settleFacts writes on the items that are here what the source says of
// them and they don't show yet.
func (run *importRun) settleFacts(ctx context.Context) error {
	for after := ""; ; {
		var last string
		count := 0
		err := run.commit(ctx, func(q querier, _ *importTally) error {
			rows, err := q.QueryContext(ctx, `SELECT l.named, l.source_id, l.facts, l.was, i.origin, i.file_id, i.name FROM import_listed l
				JOIN import_items i ON i.place = l.place AND i.origin = l.target
				WHERE l.place = ? AND l.facts <> l.was AND l.named > ? ORDER BY l.named LIMIT 100`, run.place, after)
			if err != nil {
				return err
			}
			type pending struct{ named, sourceID, facts, was, origin, id, name string }
			var all []pending
			for rows.Next() {
				var one pending
				if err := rows.Scan(&one.named, &one.sourceID, &one.facts, &one.was, &one.origin, &one.id, &one.name); err != nil {
					rows.Close()
					return err
				}
				all = append(all, one)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			for _, one := range all {
				var facts, was itemFacts
				_ = json.Unmarshal([]byte(one.facts), &facts)
				_ = json.Unmarshal([]byte(one.was), &was)
				name, err := run.say(ctx, q, one.id, one.sourceID, one.name, &facts, &was, one.was == "")
				if err != nil {
					return err
				}
				if _, err := q.ExecContext(ctx, `UPDATE import_items SET source_id = ?, name = ? WHERE place = ? AND origin = ?`,
					one.sourceID, name, run.place, one.origin); err != nil {
					return err
				}
				if _, err := q.ExecContext(ctx, `UPDATE import_listed SET was = facts WHERE place = ? AND named = ?`, run.place, one.named); err != nil {
					return err
				}
				last = one.named
			}
			count = len(all)
			return nil
		})
		if err != nil || count == 0 {
			return err
		}
		after = last
		if err := run.turns.next(ctx); err != nil {
			return err
		}
	}
}

// say writes what the source says of an item on it, what changed there since
// it was last written: not over what the person changed here, such as the
// name of one they renamed. It gives the name the import knows it by.
func (run *importRun) say(ctx context.Context, q querier, id, sourceID, name string, facts, was *itemFacts, first bool) (string, error) {
	item, err := loadFile(ctx, q, run.person, id)
	if errors.Is(err, sql.ErrNoRows) {
		return name, nil
	}
	if err != nil {
		return name, err
	}
	sets, args := []string{"origin_id = ?", "origin_owner = ?", "origin_created_time = ?"}, []any{sourceID, nilIfEmpty(facts.Owner), nilIfEmpty(facts.Created)}
	set := func(column string, value any) {
		sets, args = append(sets, column+" = ?"), append(args, value)
	}
	var carried sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT origin_modified_time FROM files WHERE id = ?`, id).Scan(&carried); err != nil {
		return name, err
	}
	if facts.Created != "" && (first || facts.Created != was.Created) {
		set("created_time", facts.Created)
	}
	if facts.Modified != "" && (first || facts.Modified != was.Modified) && (!carried.Valid || carried.String == item.Modified) {
		set("modified_time", facts.Modified)
		set("origin_modified_time", facts.Modified)
		if _, err := q.ExecContext(ctx, `UPDATE revisions SET modified_time = ? WHERE id = ? AND modified_time = ?`,
			facts.Modified, item.HeadRevision, item.Modified); err != nil {
			return name, err
		}
	}
	if facts.Description != was.Description && item.Description == was.Description {
		set("description", facts.Description)
		set("description_lines", nil)
	}
	if !item.Drive.Valid && item.Owner.String == run.userID {
		if facts.NoCopy != was.NoCopy {
			set("copy_requires_writer_permission", boolInt(facts.NoCopy))
		}
		if facts.OwnerShares != was.OwnerShares {
			set("writers_can_share", boolInt(!facts.OwnerShares))
		}
	}
	if title := ownTitle(facts, name); title != "" && item.Name == name && title != name && (first || facts.Title != was.Title) {
		set("name", title)
		set("name_key", store.NameKey(title))
		name = title
	}
	if _, err := q.ExecContext(ctx, `UPDATE files SET `+strings.Join(sets, ", ")+` WHERE id = ?`, append(args, id)...); err != nil {
		return name, err
	}
	if facts.Starred != was.Starred {
		if err := keepState(ctx, q, id, run.userID, "starred", boolInt(facts.Starred)); err != nil {
			return name, err
		}
	}
	return name, noteChange(ctx, q, id)
}
