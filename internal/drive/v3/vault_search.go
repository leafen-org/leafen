package v3

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Finding for a matter what the drive has of people's files, wherever it is:
// in their drives, in the trash, and deleted for good while it is kept.

// vaultQuery is what is searched, by the fields of Google's Query for Drive.
type vaultQuery struct {
	Corpus string `json:"corpus,omitempty"`
	// DataScope is ALL_DATA, or HELD_DATA for what the matter's holds keep.
	DataScope string `json:"dataScope,omitempty"`
	// Method is ACCOUNT, ORG_UNIT or SHARED_DRIVE, each with its own names.
	Method   string `json:"method"`
	Accounts *struct {
		Emails []string `json:"emails"`
	} `json:"accountInfo,omitempty"`
	Unit *struct {
		ID string `json:"orgUnitId"`
	} `json:"orgUnitInfo,omitempty"`
	Drives *struct {
		IDs []string `json:"sharedDriveIds"`
	} `json:"sharedDriveInfo,omitempty"`
	// Terms are words of a file's name or text, with title:, type: and owner:.
	Terms string `json:"terms,omitempty"`
	// Start and End bound when a file was last changed.
	Start   string `json:"startTime,omitempty"`
	End     string `json:"endTime,omitempty"`
	Options *struct {
		// Shared is INCLUDED for the files of the shared drives the people are
		// members of, too.
		Shared string `json:"sharedDrivesOption,omitempty"`
		// Version has an export take each file as it was at a time.
		Version string `json:"versionDate,omitempty"`
	} `json:"driveOptions,omitempty"`
}

// foundFile is a file a matter's search found.
type foundFile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MimeType string `json:"mimeType"`
	Owner    string `json:"owner"`
	Drive    string `json:"sharedDrive,omitempty"`
	DriveID  string `json:"sharedDriveId,omitempty"`
	Created  string `json:"createdTime"`
	Modified string `json:"modifiedTime"`
	Size     int64  `json:"size,string"`
	// State is ACTIVE, TRASHED or DELETED: for good, and kept.
	State   string `json:"state"`
	Deleted string `json:"deletedTime,omitempty"`
	// Held says a hold keeps it; Until is when a retention rule lets it go,
	// "" for one none keeps, "9999…" for one kept without end.
	Held  bool   `json:"held"`
	Until string `json:"retainedUntil,omitempty"`
}

// vaultSearch is a query ready to be asked: the files it is of, where they
// are people's (near selects their IDs, with what that takes), and the
// conditions on every one (below) and what they take.
type vaultSearch struct {
	near       string
	nearArgs   []any
	conditions []string
	args       []any
	held       string // the matter whose holds must keep what is found, "" for any file
}

// everyFile is the drive's files and those deleted for good that it keeps: of those near names, where it does.
const everyFile = `every AS (SELECT f.id, f.name, f.mime_type, f.owner_id, f.drive_id, f.created_time, f.modified_time, f.size, f.trashed, '' AS purged_time, 0 AS gone FROM files f
	UNION ALL SELECT f.id, f.name, f.mime_type, f.owner_id, f.drive_id, f.created_time, f.modified_time, f.size, f.trashed, f.purged_time, 1 FROM purged_files f)
	SELECT e.id, e.name, e.mime_type, COALESCE((SELECT COALESCE(NULLIF(m.email_address, ''), m.display_name) FROM members m WHERE m.user_id = e.owner_id), ''),
	COALESCE(e.drive_id, ''), COALESCE((SELECT d.name FROM drives d WHERE d.id = e.drive_id), ''), e.created_time, e.modified_time, COALESCE(e.size, 0),
	CASE WHEN e.gone THEN 'DELETED' WHEN e.trashed OR EXISTS (SELECT 1 FROM drives d WHERE d.id = e.drive_id AND d.deleted_time IS NOT NULL) THEN 'TRASHED' ELSE 'ACTIVE' END, e.purged_time
	FROM every e WHERE e.mime_type NOT IN ('` + FolderType + `', '` + ShortcutType + `')`

// inDrives are the files of some shared drives, and ofPeople those some people own in their own drives or were given
// by name: what a search's near selects, of the drive's and of those deleted for good.
const (
	inDrives = `SELECT f.id FROM json_each(?) d CROSS JOIN files f INDEXED BY files_drive ON f.drive_id = d.value
		UNION SELECT f.id FROM json_each(?) d CROSS JOIN purged_files f INDEXED BY purged_files_drive ON f.drive_id = d.value`
	ofPeople = `SELECT f.id FROM json_each(?) w CROSS JOIN files f INDEXED BY files_owner ON f.owner_id = w.value WHERE f.drive_id IS NULL
		UNION SELECT f.id FROM json_each(?) w CROSS JOIN purged_files f INDEXED BY purged_files_owner ON f.owner_id = w.value WHERE f.drive_id IS NULL
		UNION SELECT p.file_id FROM json_each(?) w CROSS JOIN permissions p INDEXED BY permissions_user ON p.user_id = w.value WHERE p.file_id IS NOT NULL
		UNION SELECT p.file_id FROM json_each(?) w CROSS JOIN purged_permissions p INDEXED BY purged_permissions_user ON p.user_id = w.value WHERE p.file_id IS NOT NULL`
)

// ofNear has everyFile read the files near names alone.
var ofNear = strings.NewReplacer(`FROM files f`, `FROM near CROSS JOIN files f ON f.id = near.id`,
	`FROM purged_files f`, `FROM near CROSS JOIN purged_files f INDEXED BY purged_files_id ON f.id = near.id`)

// ask is the whole question: what its conditions, and those more, select of the files it is of.
func (search vaultSearch) ask(more ...string) string {
	asked := `WITH ` + everyFile
	if search.near != "" {
		asked = `WITH near(id) AS MATERIALIZED (` + search.near + `), ` + ofNear.Replace(everyFile)
	}
	return strings.Join(slices.Concat([]string{asked}, search.conditions, more), " AND ")
}

// asks are what the question takes.
func (search vaultSearch) asks(more ...any) []any {
	return slices.Concat(search.nearArgs, search.args, more)
}

// prepareSearch reads a query for a matter.
func (api *API) prepareSearch(ctx context.Context, matter string, query vaultQuery) (vaultSearch, error) {
	var search vaultSearch
	meet := func(condition string, args ...any) {
		search.conditions, search.args = append(search.conditions, condition), append(search.args, args...)
	}
	if query.Corpus != "" && query.Corpus != "DRIVE" {
		return search, invalid("A search here is of Drive's files: corpus is DRIVE.")
	}
	switch query.DataScope {
	case "", "ALL_DATA":
	case "HELD_DATA":
		search.held = matter
	default:
		return search, invalid("dataScope is one of ALL_DATA, HELD_DATA.")
	}
	if query.Method == "SHARED_DRIVE" {
		if query.Drives == nil || len(query.Drives.IDs) == 0 {
			return search, invalid("Say the shared drives to search, sharedDriveInfo.")
		}
		// By the index of a drive's files, in the order a page reads them.
		meet(`e.drive_id IN (SELECT value FROM json_each(?))`, listed(query.Drives.IDs))
	} else {
		people, err := api.searchedPeople(ctx, query)
		if err != nil {
			return search, err
		}
		// What they own, and what is shared with them by name; with the shared
		// drives, all in those they are members of.
		whose := listed(people)
		search.near, search.nearArgs = ofPeople, []any{whose, whose, whose, whose}
		if query.Options != nil && query.Options.Shared == "INCLUDED" {
			drives, err := api.drivesOf(ctx, people)
			if err != nil {
				return search, err
			}
			in := listed(drives)
			search.near, search.nearArgs = search.near+` UNION `+inDrives, append(search.nearArgs, in, in)
		}
	}
	for _, bound := range []struct{ given, condition, name string }{{query.Start, `e.modified_time >= ?`, "startTime"}, {query.End, `e.modified_time < ?`, "endTime"}} {
		if bound.given == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, bound.given)
		if err != nil {
			return search, invalid(bound.name + " takes an RFC 3339 time.")
		}
		meet(bound.condition, at.UTC().Format(timeLayout))
	}
	for _, term := range vaultTerms(query.Terms) {
		condition, args, err := term.ask(ctx, api)
		if err != nil {
			return search, err
		}
		if term.not {
			condition = `NOT (` + condition + `)`
		}
		meet(condition, args...)
	}
	return search, nil
}

// searchedPeople are whom a search names: accounts, or all of a unit.
func (api *API) searchedPeople(ctx context.Context, query vaultQuery) ([]string, error) {
	people := []string{}
	switch query.Method {
	case "ACCOUNT":
		if query.Accounts == nil || len(query.Accounts.Emails) == 0 {
			return nil, invalid("Say whose files to search, accountInfo.")
		}
		for _, key := range query.Accounts.Emails {
			id, err := api.userKey(ctx, key)
			if err != nil {
				return nil, err
			}
			if id == "" {
				return nil, invalid("There is no person " + key + " in the drive.")
			}
			people = append(people, id)
		}
		return people, nil
	case "ORG_UNIT":
		if query.Unit == nil {
			return nil, invalid("Say the org unit to search, orgUnitInfo.")
		}
		if err := api.checkPlaces(ctx, []string{query.Unit.ID}, nil); err != nil {
			return nil, err
		}
		units, err := api.directory.Units(ctx)
		if err != nil {
			return nil, err
		}
		all, err := idsOf(ctx, api.store.DB(), `SELECT user_id FROM members`)
		if err != nil {
			return nil, err
		}
		for _, person := range all {
			in, err := api.unitsOf(ctx, api.store.DB(), units, person)
			if err != nil {
				return nil, err
			}
			if slices.Contains(in, query.Unit.ID) {
				people = append(people, person)
			}
		}
		return people, nil
	}
	return nil, invalid("method is one of ACCOUNT, ORG_UNIT, SHARED_DRIVE.")
}

// drivesOf are the shared drives some people are members of, themselves or in
// a group, deleted ones too while they are kept.
func (api *API) drivesOf(ctx context.Context, people []string) ([]string, error) {
	db := api.store.DB()
	drives, err := idsOf(ctx, db, `SELECT DISTINCT drive_id FROM permissions WHERE drive_id IS NOT NULL AND user_id IN (SELECT value FROM json_each(?))`, listed(people))
	if err != nil {
		return nil, err
	}
	deciding := &keeper{api: api, q: db, members: map[string][]string{}, groups: map[string][]string{}}
	grouped, err := idsOf(ctx, db, `SELECT DISTINCT drive_id FROM permissions WHERE drive_id IS NOT NULL AND group_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	for _, drive := range grouped {
		if slices.Contains(drives, drive) {
			continue
		}
		members, err := deciding.membersOf(ctx, drive)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(members, func(person string) bool { return slices.Contains(people, person) }) {
			drives = append(drives, drive)
		}
	}
	return drives, nil
}

// vaultTerm is a word of a search: of a name or a text, or after title:,
// type: or owner: of that alone, denied by a "-" before it.
type vaultTerm struct {
	of, text string
	not      bool
}

func vaultTerms(text string) []vaultTerm {
	var terms []vaultTerm
	for _, word := range quotedWords(text) {
		term := vaultTerm{text: word}
		term.text, term.not = strings.CutPrefix(term.text, "-")
		if of, rest, cut := strings.Cut(term.text, ":"); cut && slices.Contains([]string{"title", "type", "owner"}, strings.ToLower(of)) {
			term.of, term.text = strings.ToLower(of), rest
		}
		if term.text = strings.Trim(term.text, `"`); term.text != "" {
			terms = append(terms, term)
		}
	}
	return terms
}

// quotedWords parts a text at its spaces, but for those between quotes.
func quotedWords(text string) []string {
	inside := false
	return strings.FieldsFunc(text, func(each rune) bool {
		if each == '"' {
			inside = !inside
		}
		return each == ' ' && !inside
	})
}

// vaultKinds are the types type: names, by the beginnings of a MIME type.
var vaultKinds = map[string][]string{
	"document":    {"application/msword", "application/vnd.openxmlformats-officedocument.wordprocessingml", "application/x-hwp", "application/vnd.hancom", "application/haansofthwp"},
	"spreadsheet": {"application/vnd.ms-excel", "application/vnd.openxmlformats-officedocument.spreadsheetml", "text/csv"}, "presentation": {"application/vnd.ms-powerpoint", "application/vnd.openxmlformats-officedocument.presentationml"},
	"pdf": {"application/pdf"}, "image": {"image/"}, "video": {"video/"}, "audio": {"audio/"}, "text": {"text/"},
}

func (term vaultTerm) ask(ctx context.Context, api *API) (string, []any, error) {
	like := "%" + likeEscape(term.text) + "%"
	switch term.of {
	case "title":
		return `e.name LIKE ? ESCAPE '\'`, []any{like}, nil
	case "owner":
		id, err := api.userKey(ctx, term.text)
		return `e.owner_id = ?`, []any{id}, err
	case "type":
		starts, known := vaultKinds[strings.ToLower(term.text)]
		if !known {
			return "", nil, invalid("type: is one of document, spreadsheet, presentation, pdf, image, video, audio, text.")
		}
		conditions, args := make([]string, len(starts)), make([]any, len(starts))
		for at, start := range starts {
			conditions[at], args[at] = `e.mime_type LIKE ?`, start+"%"
		}
		return `(` + strings.Join(conditions, " OR ") + `)`, args, nil
	}
	return `(e.name LIKE ? ESCAPE '\' OR EXISTS (SELECT 1 FROM file_texts t WHERE t.file_id = e.id AND t.text LIKE ? ESCAPE '\')
		OR EXISTS (SELECT 1 FROM purged_texts t WHERE t.file_id = e.id AND t.text LIKE ? ESCAPE '\'))`, []any{like, like, like}, nil
}

// findFor reads what a search finds after a place, most of them, the last
// changed first, each with what keeps it.
func (api *API) findFor(ctx context.Context, search vaultSearch, after string, most int) (found []foundFile, next string, err error) {
	db := api.store.DB()
	deciding, err := api.keeper(ctx, db)
	if err != nil {
		return nil, "", err
	}
	var matters *keeper
	if search.held != "" {
		if matters, err = api.holdsOf(ctx, search.held); err != nil {
			return nil, "", err
		}
	}
	// Holds leave out what they don't keep, so more is read until there is
	// enough, twice as much each time: each reading goes over all the search is of.
	for size := most; len(found) < most; size = min(2*size, vaultReadMost) {
		page, err := api.findPage(ctx, search, after, size)
		if err != nil {
			return nil, "", err
		}
		for _, one := range page {
			after = one.Modified + "|" + one.ID
			item, _, err := keptFileOf(ctx, db, one.ID)
			if err != nil {
				return nil, "", err
			}
			if matters != nil {
				_, held, err := matters.until(ctx, item)
				if err != nil {
					return nil, "", err
				}
				if !held {
					continue
				}
			}
			if deciding != nil {
				until, held, err := deciding.until(ctx, item)
				if err != nil {
					return nil, "", err
				}
				if one.Held = held; !until.IsZero() && !held {
					one.Until = until.UTC().Format(timeLayout)
				}
			}
			if found = append(found, one); len(found) == most {
				return found, after, nil
			}
		}
		if len(page) < size {
			return found, "", nil
		}
	}
	return found, after, nil
}

// holdsOf is a keeper by one matter's holds alone.
func (api *API) holdsOf(ctx context.Context, matter string) (*keeper, error) {
	db := api.store.DB()
	deciding := &keeper{api: api, q: db, members: map[string][]string{}, groups: map[string][]string{}}
	rows, err := db.QueryContext(ctx, `SELECT accounts, unit_id, shared FROM vault_holds WHERE matter_id = ?`, matter)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var one vaultHold
		var accounts string
		if err := rows.Scan(&accounts, &one.unit, &one.shared); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal([]byte(accounts), &one.accounts)
		deciding.holds = append(deciding.holds, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	deciding.units, err = api.directory.Units(ctx)
	return deciding, err
}

func (api *API) findPage(ctx context.Context, search vaultSearch, after string, most int) ([]foundFile, error) {
	asked, args := search.ask(), search.asks(most)
	if after != "" {
		modified, id, _ := strings.Cut(after, "|")
		asked, args = search.ask(`(e.modified_time < ? OR e.modified_time = ? AND e.id > ?)`), search.asks(modified, modified, id, most)
	}
	rows, err := api.store.DB().QueryContext(ctx, asked+` ORDER BY e.modified_time DESC, e.id LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var page []foundFile
	for rows.Next() {
		var one foundFile
		if err := rows.Scan(&one.ID, &one.Name, &one.MimeType, &one.Owner, &one.DriveID, &one.Drive, &one.Created, &one.Modified, &one.Size, &one.State, &one.Deleted); err != nil {
			return nil, err
		}
		page = append(page, one)
	}
	return page, rows.Err()
}

// vaultPage is how many files a page of a search holds, and vaultReadMost
// how many one reading of a search gives at most.
const (
	vaultPage     = 50
	vaultReadMost = 5000
)

// searchMatter answers a search of a matter, a page at a time, and how many
// it finds with the first.
func (api *API) searchMatter(response http.ResponseWriter, request *http.Request, _ member) {
	var wanted struct {
		Query     vaultQuery `json:"query"`
		PageToken string     `json:"pageToken"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	matter, err := api.matterOf(ctx, request.PathValue("matter"), true)
	var search vaultSearch
	if err == nil {
		search, err = api.prepareSearch(ctx, matter.ID, wanted.Query)
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	found, next, err := api.findFor(ctx, search, wanted.PageToken, vaultPage)
	if err != nil {
		writeBackendError(response)
		return
	}
	answer := map[string]any{"files": orEmptyFound(found)}
	if next != "" {
		answer["nextPageToken"] = next
	}
	if wanted.PageToken == "" {
		if search.held == "" {
			var count int
			if err := api.store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM (`+search.ask()+`)`, search.asks()...).Scan(&count); err != nil {
				writeBackendError(response)
				return
			}
			answer["count"] = strconv.Itoa(count)
		}
		api.tellLog(ctx, "SEARCH_MATTER", "MATTER_NAME", matter.Name, "NEW_VALUE", wanted.Query.Terms)
	}
	writeJSON(response, http.StatusOK, answer)
}

func orEmptyFound(found []foundFile) []foundFile {
	if found == nil {
		return []foundFile{}
	}
	return found
}
