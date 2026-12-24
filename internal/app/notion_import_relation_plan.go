package app

import "encoding/json"

// notionImportRelationPlan reads what a Notion relation points at — its
// database and data source, and for a two-way relation the property on the
// other side — and keeps a relation held to one page so ("1개 페이지", its
// config's limit 1, database_relation_limit.go): a sub-item's Parent item is
// one (notion_import_subitems.go). A two-way relation whose other side Notion
// doesn't name is reported (omitted).
func notionImportRelationPlan(settings map[string]json.RawMessage, config map[string]any, omitted func()) *notionImportPropertyLink {
	link := &notionImportPropertyLink{
		RelationDatabaseID: notionImportRelationDatabaseID(settings), RelationDataSourceID: notionImportRelationDataSourceID(settings),
	}
	relationKind := ""
	_ = json.Unmarshal(settings["type"], &relationKind)
	if relationKind == "dual_property" {
		dual := struct {
			SyncedPropertyID string `json:"synced_property_id"`
		}{}
		_ = json.Unmarshal(settings["dual_property"], &dual)
		link.SyncedPropertyID = notionImportPropertyIDKey(dual.SyncedPropertyID)
		if link.SyncedPropertyID == "" {
			omitted()
		}
	}
	var limit float64
	if json.Unmarshal(settings["limit"], &limit) == nil && limit == 1 {
		config["limit"] = 1
	}
	return link
}
