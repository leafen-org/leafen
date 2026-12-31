package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// notionViewDroppedNames are the names a staged view's data source gives its
// properties, by their Notion IDs, and the properties here they became.
type notionViewDroppedNames struct {
	names, here map[string]string
}

// droppedPropertyNames reads them once for each data source (known).
func (v *notionMigrationVerifier) droppedPropertyNames(viewSourceID string, known map[string]notionViewDroppedNames) (notionViewDroppedNames, error) {
	key := ""
	if err := v.app.DB().NewQuery(`
		SELECT COALESCE(NULLIF(json_extract([[text]], '$.dataSourceKey'), ''), [[parent_source_id]]) FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='view'
	`).Bind(dbx.Params{"jobId": v.jobID, "sourceId": viewSourceID}).Row(&key); errors.Is(err, sql.ErrNoRows) {
		return notionViewDroppedNames{}, nil
	} else if err != nil {
		return notionViewDroppedNames{}, err
	}
	if named, read := known[key]; read {
		return named, nil
	}
	staged := []struct {
		SourceID string `db:"source_id"`
		Title    string `db:"title"`
		Here     string `db:"native_id"`
	}{}
	if err := v.app.DB().NewQuery(`
		SELECT [[source]].[[source_id]], [[source]].[[title]], COALESCE([[became]].[[native_id]], '') AS [[native_id]]
		FROM {{leafen_notion_import_sources}} AS [[source]]
		LEFT JOIN {{leafen_notion_import_mappings}} AS [[became]] ON [[became]].[[job_id]]=[[source]].[[job_id]]
			AND [[became]].[[source_id]]=[[source]].[[source_id]] AND [[became]].[[kind]]='property'
		WHERE [[source]].[[job_id]]={:jobId} AND [[source]].[[kind]] IN ('property','issue') AND [[source]].[[parent_source_id]]={:key}
			AND instr([[source]].[[source_id]], ':property:')>0
	`).Bind(dbx.Params{"jobId": v.jobID, "key": key}).All(&staged); err != nil {
		return notionViewDroppedNames{}, err
	}
	named := notionViewDroppedNames{names: map[string]string{}, here: map[string]string{}}
	for _, property := range staged {
		_, notionID, _ := strings.Cut(property.SourceID, ":property:")
		notionID, _, _ = strings.Cut(notionID, "#")
		notionID = notionImportPropertyKey(notionID)
		named.names[notionID] = property.Title
		if property.Here != "" {
			named.here[notionID] = property.Here
		}
	}
	known[key] = named
	return named, nil
}

// speaksOf are the properties here a part set aside names, by an ID or a name
// anywhere in it — a filter-bar filter's as its key — and so might say a value
// of.
func (named notionViewDroppedNames) speaksOf(dropped notionMigrationVerifyDropped) []string {
	var part any
	if json.Unmarshal([]byte(dropped.Notion), &part) != nil {
		return nil
	}
	words := map[string]bool{}
	var walk func(value any)
	walk = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			for key, inner := range typed {
				words[key] = true
				walk(inner)
			}
		case []any:
			for _, inner := range typed {
				walk(inner)
			}
		case string:
			words[typed], words[notionImportPropertyKey(typed)] = true, true
		}
	}
	walk(part)
	speaks := []string{}
	for notionID, here := range named.here {
		if words[notionID] || words[named.names[notionID]] {
			speaks = append(speaks, here)
		}
	}
	slices.Sort(speaks)
	return speaks
}
