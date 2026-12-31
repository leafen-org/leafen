package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

const (
	importedPeopleScanPhaseValues   = "values"
	importedPeopleScanPhaseMentions = "mentions"
	importedPeopleScanPhaseRecords  = "records"
	importedPeopleScanPhaseMembers  = "members"
	// A scan reads this many bounded batches at most before it answers with
	// no people found yet, so a workspace of many blocks takes few answers.
	importedPeopleScanBatchBudget = 32
	// A batch of mentions reads this many pages that can name someone
	// imported, and a page's blocks this many at a time.
	importedPeopleMentionPages  = 8
	importedPeopleMentionBlocks = 256
)

// importedPeopleScanPhases are the phases that find people, each with the one
// after it.
var importedPeopleScanPhases = map[string]struct {
	scan func(app core.App, ownerID string, cursor *importedPeopleScanCursor, result *notionImportedPeopleScanResult, access importedPeoplePageAccess) (bool, error)
	next string
}{
	importedPeopleScanPhaseValues:   {scanImportedPeopleValues, importedPeopleScanPhaseMentions},
	importedPeopleScanPhaseMentions: {scanImportedPeopleMentions, importedPeopleScanPhaseRecords},
	importedPeopleScanPhaseRecords:  {scanImportedPeopleRecords, importedPeopleScanPhaseMembers},
}

type importedPeopleScanCursor struct {
	Version      int    `json:"v"`
	PrincipalID  string `json:"principalId"`
	WorkspaceID  string `json:"workspaceId"`
	Revision     int    `json:"revision"`
	Phase        string `json:"phase"`
	PageID       string `json:"pageId,omitempty"`
	RowID        string `json:"rowId,omitempty"`
	PropertyID   string `json:"propertyId,omitempty"`
	BlockID      string `json:"blockId,omitempty"`
	MemberID     string `json:"memberId,omitempty"`
	SourceOffset int    `json:"sourceOffset,omitzero"`
	SourceID     string `json:"sourceId,omitempty"`
	Record       int    `json:"record,omitzero"`
	PeopleOnly   bool   `json:"peopleOnly,omitzero"`
}

type importedPeopleValueRow struct {
	PageID     string `db:"page_id"`
	RowID      string `db:"row_id"`
	PropertyID string `db:"property_id"`
	Type       string `db:"type"`
	Value      string `db:"value"`
	Spans      string `db:"spans"`
}

type importedPeopleBlockRow struct {
	PageID  string `db:"page_id"`
	ID      string `db:"id"`
	Content string `db:"content"`
}

type importedPeopleMemberRow struct {
	UserID string `db:"user_id"`
	Name   string `db:"name"`
	Email  string `db:"email"`
	Role   string `db:"role"`
}

// scanImportedPeople reads a window of the imported people a workspace's
// pages name, those its records alone do after them
// (imported_people_mapping_scan_records.go), then its members to map them to; asked for people only — the
// setting lists the members itself — it ends with the people.
func scanImportedPeople(app core.App, principalID, workspaceID, rawCursor string, peopleOnly bool) (notionImportedPeopleScanResult, error) {
	cursor, err := decodeImportedPeopleScanCursor(rawCursor, principalID, workspaceID, peopleOnly)
	if err != nil {
		return notionImportedPeopleScanResult{}, err
	}
	result := notionImportedPeopleScanResult{People: []notionImportedPerson{}, Members: []notionImportedPeopleMember{}}
	err = runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		authorization, err := authorizeWorkspace(txApp, principalID, workspaceID, importedPeopleMappingPermission)
		if err != nil {
			return err
		}
		var revision int
		if err := txApp.DB().NewQuery(`SELECT [[revision]] FROM {{leafen_workspace_content_revisions}} WHERE [[workspace_id]]={:workspaceId}`).Bind(dbx.Params{"workspaceId": workspaceID}).Row(&revision); err != nil {
			return err
		}
		if cursor.Revision < 0 {
			cursor.Revision = revision
		} else if cursor.Revision != revision {
			return errImportedPeopleCursorInvalid
		}
		// A batch that found no one is followed by the next, within the
		// budget, rather than answered empty.
		batches := 0
		access := importedPeoplePageAccess{}
		for len(result.People) < notionImportedPeopleItems && cursor.Phase != importedPeopleScanPhaseMembers {
			batches++
			phase, known := importedPeopleScanPhases[cursor.Phase]
			if !known {
				return errImportedPeopleCursorInvalid
			}
			done, err := phase.scan(txApp, authorization.OwnerID, &cursor, &result, access)
			if err != nil {
				return err
			}
			if !done {
				if len(result.People) == 0 && batches < importedPeopleScanBatchBudget {
					continue
				}
				break
			}
			cursor = importedPeopleScanCursor{Version: importedPeopleScanCursorVersion, PrincipalID: principalID,
				WorkspaceID: workspaceID, Revision: revision, Phase: phase.next, PeopleOnly: peopleOnly}
		}
		if len(result.People) > 0 {
			if err := nameImportedPeople(txApp, workspaceID, result.People); err != nil {
				return err
			}
			if err := suggestImportedPeopleMembers(txApp, authorization, result.People); err != nil {
				return err
			}
			showImportedPeopleEmails(authorization, result.People)
			if err := placeNamelessImportedPeople(txApp, principalID, result.People); err != nil {
				return err
			}
		}
		if cursor.Phase == importedPeopleScanPhaseMembers && peopleOnly {
			return nil
		}
		if cursor.Phase == importedPeopleScanPhaseMembers && len(result.People) == 0 {
			return scanImportedPeopleMembers(txApp, authorization, &cursor, &result)
		}
		result.HasMore = true
		result.NextCursor, err = encodeImportedPeopleScanCursor(cursor)
		return err
	})
	return result, err
}

// importedPeoplePageAccess remembers which pages the scanning person may
// change: only those name the people they can map.
type importedPeoplePageAccess map[string]bool

func (access importedPeoplePageAccess) editable(app core.App, principalID, pageID string) (bool, error) {
	if editable, known := access[pageID]; known {
		return editable, nil
	}
	_, err := authorizeImportedPeopleMappingPage(app, principalID, pageID)
	if err != nil && !isPermissionDenied(err) {
		return false, err
	}
	access[pageID] = err == nil
	return err == nil, nil
}

// scanImportedPeopleValues reads the people the person values and formatted
// text cells of the mapping's pages (importedPeopleMappingPagesSQL) name.
func scanImportedPeopleValues(app core.App, ownerID string, cursor *importedPeopleScanCursor, result *notionImportedPeopleScanResult, access importedPeoplePageAccess) (bool, error) {
	rows := []importedPeopleValueRow{}
	err := app.DB().NewQuery(`
		SELECT [[cell]].[[page_id]], [[cell]].[[row_id]], [[cell]].[[property_id]], [[cell]].[[type]], [[cell]].[[value]], [[cell]].[[spans]]
		FROM {{leafen_database_row_values}} [[cell]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]]=[[cell]].[[page_id]]
		WHERE [[cell]].[[workspace_id]]={:workspaceId} AND ` + importedPeopleMappingPagesSQL("[[page]]") + `
			AND ([[cell]].[[type]]='person' AND ` + importedPeopleMarkedSQL("[[cell]].[[value]]") + ` OR ` + importedPeopleMarkedSQL("[[cell]].[[spans]]") + `)
			AND (([[cell]].[[page_id]]>{:pageId}) OR ([[cell]].[[page_id]]={:pageId} AND [[cell]].[[row_id]]>{:rowId})
				OR ([[cell]].[[page_id]]={:pageId} AND [[cell]].[[row_id]]={:rowId} AND [[cell]].[[property_id]]>={:propertyId}))
		ORDER BY [[cell]].[[page_id]], [[cell]].[[row_id]], [[cell]].[[property_id]] LIMIT {:limit}
	`).Bind(dbx.Params{"workspaceId": cursor.WorkspaceID, "owner": ownerID, "pageId": cursor.PageID, "rowId": cursor.RowID, "propertyId": cursor.PropertyID, "limit": notionImportedPeopleItems + 1}).All(&rows)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		same := row.PageID == cursor.PageID && row.RowID == cursor.RowID && row.PropertyID == cursor.PropertyID
		if same && cursor.SourceOffset == 0 {
			continue
		}
		if editable, err := access.editable(app, cursor.PrincipalID, row.PageID); err != nil {
			return false, err
		} else if !editable {
			cursor.PageID, cursor.RowID, cursor.PropertyID, cursor.SourceOffset = row.PageID, row.RowID, row.PropertyID, 0
			continue
		}
		// A person value holds imported people; a formatted text cell
		// mentions them in its spans.
		found := map[string]importedPeopleSource{}
		property := row.Type == graphValueTypePerson
		if property {
			var value any
			if json.Unmarshal([]byte(row.Value), &value) != nil {
				return false, errImportedPeopleMappingFailed
			}
			collectImportedPeopleSources(value, found)
		} else if err := collectImportedPeopleContentSources(row.Spans, true, found); err != nil {
			return false, err
		}
		sources := orderedImportedPeopleSources(found, row.RowID)
		offset := 0
		if same {
			offset = cursor.SourceOffset
		}
		consumed := appendImportedPeopleSources(result, sources, offset, property)
		cursor.PageID, cursor.RowID, cursor.PropertyID = row.PageID, row.RowID, row.PropertyID
		if offset+consumed < len(sources) {
			cursor.SourceOffset = offset + consumed
			return false, nil
		}
		cursor.SourceOffset = 0
		if len(result.People) == notionImportedPeopleItems {
			return false, nil
		}
	}
	return len(rows) <= notionImportedPeopleItems, nil
}

// scanImportedPeopleMentions reads the people the blocks and settings of the
// mapping's pages (importedPeopleMappingPagesSQL) name: the cursor's page
// on from its block, then the next pages that can name an imported person
// (importedPeoplePageMarkedSQL), each page's document read once; the others'
// documents are not read.
func scanImportedPeopleMentions(app core.App, ownerID string, cursor *importedPeopleScanCursor, result *notionImportedPeopleScanResult, access importedPeoplePageAccess) (bool, error) {
	if cursor.PageID != "" {
		if done, err := scanImportedPeoplePageMentions(app, ownerID, cursor, result, access, cursor.PageID); err != nil || !done {
			return false, err
		}
	}
	pages := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]] FROM {{leafen_pages}} [[page]]
		WHERE ` + importedPeopleMappingPagesSQL("[[page]]") + ` AND [[page]].[[id]]>{:pageId}
			AND ` + importedPeoplePageMarkedSQL("[[page]].[[id]]") + `
		ORDER BY [[page]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{"workspaceId": cursor.WorkspaceID, "owner": ownerID, "pageId": cursor.PageID, "limit": importedPeopleMentionPages}).Column(&pages); err != nil {
		return false, err
	}
	for _, pageID := range pages {
		if done, err := scanImportedPeoplePageMentions(app, ownerID, cursor, result, access, pageID); err != nil || !done {
			return false, err
		}
	}
	return len(pages) < importedPeopleMentionPages, nil
}

// scanImportedPeoplePageMentions reads one page's blocks from the cursor on,
// a window at a time, then its settings
// (imported_people_mapping_scan_settings.go); false when the result filled
// before the page ended.
// Done, the cursor names the page, so the next pages follow it.
func scanImportedPeoplePageMentions(
	app core.App, ownerID string, cursor *importedPeopleScanCursor, result *notionImportedPeopleScanResult, access importedPeoplePageAccess, pageID string,
) (bool, error) {
	if pageID != cursor.PageID {
		cursor.PageID, cursor.BlockID, cursor.SourceOffset = pageID, "", 0
	}
	if editable, err := access.editable(app, cursor.PrincipalID, pageID); err != nil || !editable {
		cursor.SourceOffset = 0
		return err == nil, err
	}
	var doc *crdt.Doc
	for {
		rows := []importedPeopleBlockRow{}
		if err := app.DB().NewQuery(`
			SELECT [[page_id]], [[id]], [[content]] FROM {{leafen_blocks}}
			WHERE [[page_id]]={:pageId} AND [[id]]>={:blockId} ORDER BY [[id]] LIMIT {:limit}
		`).Bind(dbx.Params{"pageId": pageID, "blockId": cursor.BlockID, "limit": importedPeopleMentionBlocks}).All(&rows); err != nil {
			return false, err
		}
		for _, row := range rows {
			same := row.ID == cursor.BlockID
			if same && cursor.SourceOffset == 0 {
				continue
			}
			if doc == nil {
				loaded, _, err := loadYgoDoc(app, pageID)
				if err != nil {
					return false, err
				}
				doc = loaded
			}
			found := importedPeopleMentionSources(doc.GetText(ygoBlockTextRootPrefix + row.ID).ToDelta())
			if err := collectImportedPeopleBlockSources(row.Content, found); err != nil {
				return false, err
			}
			sources := orderedImportedPeopleSources(found, pageID)
			offset := 0
			if same {
				offset = cursor.SourceOffset
			}
			consumed := appendImportedPeopleSources(result, sources, offset, false)
			cursor.BlockID = row.ID
			if offset+consumed < len(sources) {
				cursor.SourceOffset = offset + consumed
				return false, nil
			}
			cursor.SourceOffset = 0
			if len(result.People) == notionImportedPeopleItems {
				return false, nil
			}
		}
		if len(rows) < importedPeopleMentionBlocks {
			break
		}
	}
	// Then its settings, as one block after them all.
	offset := 0
	if cursor.BlockID == importedPeopleSettingsBlock {
		if offset = cursor.SourceOffset; offset == 0 {
			return true, nil
		}
	}
	found, err := importedPeopleInSettings(app, ownerID, pageID)
	if err != nil {
		return false, err
	}
	sources := orderedImportedPeopleSources(found, pageID)
	consumed := appendImportedPeopleSources(result, sources, offset, false)
	cursor.BlockID, cursor.SourceOffset = importedPeopleSettingsBlock, 0
	if offset+consumed < len(sources) {
		cursor.SourceOffset = offset + consumed
		return false, nil
	}
	return len(result.People) < notionImportedPeopleItems, nil
}

func importedPeopleMentionSources(deltas []crdt.Delta) map[string]importedPeopleSource {
	found := map[string]importedPeopleSource{}
	for _, delta := range deltas {
		if delta.Op != crdt.DeltaOpInsert || delta.Attributes == nil {
			continue
		}
		sourceID, _ := delta.Attributes["userId"].(string)
		if !validImportedPeopleSourceID(sourceID) {
			continue
		}
		source := importedPeopleSource{SourceID: sourceID, Count: 1}
		for _, name := range []string{"notionUser", "leafenUser"} {
			if person, ok := delta.Attributes[name].(map[string]any); ok {
				source.DisplayName = importedPeopleOptionalString(person["displayName"])
				source.Email = importedPeopleOptionalString(person["email"])
			}
		}
		mergeImportedPeopleSource(found, source)
	}
	return found
}

// orderedImportedPeopleSources are the people a cell or a block names, of the
// page or row it is on.
func orderedImportedPeopleSources(found map[string]importedPeopleSource, pageID string) []importedPeopleSource {
	ids := make([]string, 0, len(found))
	for id := range found {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result := make([]importedPeopleSource, 0, len(ids))
	for _, id := range ids {
		source := found[id]
		source.PageID = pageID
		result = append(result, source)
	}
	return result
}

// scanImportedPeopleMembers lists the members to map to as the members list
// does for its reader: a restricted member's are the people they share a
// place with, and no address but their own (peopleEmailShown).
func scanImportedPeopleMembers(app core.App, authorization workspaceAuthorization, cursor *importedPeopleScanCursor, result *notionImportedPeopleScanResult) error {
	params := dbx.Params{"workspaceId": authorization.WorkspaceID, "readerId": authorization.PrincipalID,
		"afterId": cursor.MemberID, "limit": notionImportedPeopleMembers + 1}
	seen, err := restrictedPeopleFilter(app, params, authorization.Restricted)
	if err != nil {
		return err
	}
	rows := []importedPeopleMemberRow{}
	err = app.DB().NewQuery(`
		SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]], [[user]].[[email]],
			CASE WHEN [[user]].[[id]]=[[workspace]].[[workspace_owner]]
				OR ` + workspaceOwnerMemberSQL("[[workspace]].[[id]]", "[[user]].[[id]]") + ` THEN 'owner' ELSE 'member' END AS [[role]]
		FROM {{users}} [[user]] JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]]={:workspaceId}
		JOIN {{leafen_organization_memberships}} [[organization_member]]
			ON [[organization_member]].[[organization]]=[[workspace]].[[organization]]
			AND [[organization_member]].[[user]]=[[user]].[[id]] AND [[organization_member]].[[status]]='active'
		WHERE [[user]].[[id]]>{:afterId} AND ([[user]].[[id]]=[[workspace]].[[workspace_owner]] OR EXISTS (
			SELECT 1 FROM {{leafen_workspace_memberships}} [[member]]
			WHERE [[member]].[[workspace_id]]=[[workspace]].[[id]] AND [[member]].[[user_id]]=[[user]].[[id]] AND [[member]].[[role]]='member'
		))` + seen + ` ORDER BY [[user]].[[id]] LIMIT {:limit}
	`).Bind(params).All(&rows)
	if err != nil {
		return err
	}
	result.HasMore = len(rows) > notionImportedPeopleMembers
	if result.HasMore {
		rows = rows[:notionImportedPeopleMembers]
	}
	for _, row := range rows {
		result.Members = append(result.Members,
			notionImportedPeopleMember{UserID: row.UserID, DisplayName: importedPeopleOptionalString(row.Name),
				Email: importedPeopleOptionalString(peopleEmailShown(authorization.Restricted, authorization.PrincipalID, row.UserID, strings.ToLower(row.Email))),
				Role:  row.Role})
	}
	if result.HasMore {
		cursor.MemberID = rows[len(rows)-1].UserID
		var err error
		result.NextCursor, err = encodeImportedPeopleScanCursor(*cursor)
		return err
	}
	return nil
}

func suggestImportedPeopleMembers(app core.App, authorization workspaceAuthorization, people []notionImportedPerson) error {
	// The addresses go as one list: a placeholder each, lettered from A, had no
	// name the query reads past the twenty-sixth, and a window of more people
	// with an address than that answered as a fault of the server's.
	emails := []string{}
	for _, person := range people {
		if person.Email != nil {
			emails = append(emails, strings.ToLower(*person.Email))
		}
	}
	if len(emails) == 0 {
		return nil
	}
	encoded, err := json.Marshal(emails)
	if err != nil {
		return err
	}
	params := dbx.Params{"workspaceId": authorization.WorkspaceID, "readerId": authorization.PrincipalID, "emails": string(encoded)}
	seen, err := restrictedPeopleFilter(app, params, authorization.Restricted)
	if err != nil {
		return err
	}
	rows := []importedPeopleMemberRow{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]], lower([[user]].[[email]]) AS [[email]]
		FROM {{users}} [[user]] JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]]={:workspaceId}
		JOIN {{leafen_organization_memberships}} [[organization_member]] ON [[organization_member]].[[organization]]=[[workspace]].[[organization]]
			AND [[organization_member]].[[user]]=[[user]].[[id]] AND [[organization_member]].[[status]]='active'
		WHERE lower([[user]].[[email]]) IN (SELECT [[value]] FROM json_each({:emails})) AND ([[user]].[[id]]=[[workspace]].[[workspace_owner]] OR EXISTS (
			SELECT 1 FROM {{leafen_workspace_memberships}} [[member]] WHERE [[member]].[[workspace_id]]=[[workspace]].[[id]]
			AND [[member]].[[user_id]]=[[user]].[[id]] AND [[member]].[[role]]='member'))` + seen).Bind(params).All(&rows); err != nil {
		return err
	}
	byEmail := map[string]importedPeopleMemberRow{}
	for _, row := range rows {
		byEmail[row.Email] = row
	}
	for index := range people {
		if people[index].Email == nil {
			continue
		}
		if row, ok := byEmail[strings.ToLower(*people[index].Email)]; ok {
			people[index].SuggestedUserID = &row.UserID
			people[index].SuggestedDisplayName = importedPeopleOptionalString(row.Name)
		}
	}
	return nil
}

func decodeImportedPeopleScanCursor(raw, principalID, workspaceID string, peopleOnly bool) (importedPeopleScanCursor, error) {
	empty := importedPeopleScanCursor{Version: importedPeopleScanCursorVersion, PrincipalID: principalID,
		WorkspaceID: workspaceID, Revision: -1, Phase: importedPeopleScanPhaseValues, PeopleOnly: peopleOnly}
	if strings.TrimSpace(raw) == "" {
		return empty, nil
	}
	if len(raw) > importedPeopleCursorMaxBytes {
		return importedPeopleScanCursor{}, errImportedPeopleCursorInvalid
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	var cursor importedPeopleScanCursor
	if err != nil || len(data) > importedPeopleCursorMaxBytes || json.Unmarshal(data, &cursor) != nil ||
		cursor.Version != importedPeopleScanCursorVersion || cursor.PrincipalID != principalID || cursor.WorkspaceID != workspaceID ||
		cursor.PeopleOnly != peopleOnly ||
		cursor.Revision < 0 || cursor.SourceOffset < 0 || cursor.SourceOffset > notionImportedPeopleItems ||
		cursor.Record < 0 || cursor.Record >= len(importedPeopleRecords) ||
		importedPeopleScanPhases[cursor.Phase].scan == nil && cursor.Phase != importedPeopleScanPhaseMembers {
		return importedPeopleScanCursor{}, errImportedPeopleCursorInvalid
	}
	return cursor, nil
}

func encodeImportedPeopleScanCursor(cursor importedPeopleScanCursor) (string, error) {
	data, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(data)
	if len(encoded) > importedPeopleCursorMaxBytes {
		return "", errImportedPeopleCursorInvalid
	}
	return encoded, nil
}
