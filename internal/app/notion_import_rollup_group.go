package app

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A rollup that counts its related pages per status group — the share or the
// number of them in one group of a status — names no group through Notion's
// API, which gives its function alone ("percent_per_group"), but each page
// gives its value (seen 2026-12-22, Notion-Version 2025-09-03 and 2026-03-11:
// a rollup over a Status set to the share in Complete, its schema
// {"function": "percent_per_group"}, its pages 0.4, 0 and 1). The group is the
// one whose share or number of each page's related pages, as Leafen counts
// them, is each value Notion gave, when only one is: then the rollup comes
// counting that group ("20.00%"). With none or several, or no page to tell
// by, it shows the related values, as one per group naming none does, and the
// import reports its setting as not kept.

// rollupConfig sets an imported rollup's relation, the property it reads and,
// for one per status group, its group; true when it is done with the property
// (unresolved, or failed).
func (linker *notionImportLinker) rollupConfig(
	config map[string]any, sourceID string, link notionImportPropertyLink, unresolved func() error,
) (bool, error) {
	relationID, targetID, err := linker.rollupReferences(link)
	if err != nil {
		return true, err
	}
	if relationID == "" || targetID == "" {
		return true, unresolved()
	}
	config["rollupRelationPropertyId"], config["rollupTargetPropertyId"] = relationID, targetID
	function, _ := config["rollupFunction"].(string)
	if named, _ := config["rollupStatusGroup"].(string); named != "" || function != "percent_per_group" && function != "count_per_group" {
		return false, nil
	}
	group, err := notionImportRollupStatusGroup(linker.app, linker.job.ID, sourceID, link, function == "percent_per_group")
	if err != nil {
		return true, err
	}
	if group == "" {
		return false, recordNotionImportPropertyIssue(linker.app, linker.job.ID, sourceID, notionImportIssuePropertySettingOmitted, false)
	}
	config["rollupStatusGroup"] = group
	return false, nil
}

// notionImportRollupStatusGroup is the status group whose share (or number)
// of each staged page's related pages is the value Notion gave the page, ""
// when not exactly one group is.
func notionImportRollupStatusGroup(app core.App, jobID, rollupSourceID string, link notionImportPropertyLink, share bool) (string, error) {
	target := struct {
		Text string `db:"text"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[text]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='property'`).
		Bind(dbx.Params{"jobId": jobID, "sourceId": link.TargetSourceID}).One(&target); err != nil {
		return "", refusedUnlessStorage(nil, err)
	}
	plan := struct {
		Type   string `json:"type"`
		Config struct {
			StatusGroups []struct {
				ID        string   `json:"id"`
				OptionIDs []string `json:"optionIds"`
			} `json:"statusGroups"`
		} `json:"config"`
	}{}
	if json.Unmarshal([]byte(target.Text), &plan) != nil || plan.Type != graphValueTypeStatus || len(plan.Config.StatusGroups) == 0 {
		return "", nil
	}
	database, _, _ := strings.Cut(rollupSourceID, ":property:")
	related, _, _ := strings.Cut(link.TargetSourceID, ":property:")
	statuses := map[string]string{}
	relatedRows := []struct {
		SourceID string `db:"source_id"`
		Status   string `db:"status"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]], COALESCE(json_extract([[text]], '$."' || {:property} || '".value'), '') AS [[status]]
		FROM {{leafen_notion_import_sources}} WHERE [[job_id]]={:jobId} AND [[kind]]='row' AND [[parent_source_id]]={:database}
	`).Bind(dbx.Params{"jobId": jobID, "property": link.TargetSourceID, "database": related}).All(&relatedRows); err != nil {
		return "", err
	}
	for _, row := range relatedRows {
		statuses[notionImportRollupRowKey(row.SourceID)] = row.Status
	}
	rows := []struct {
		Text string `db:"text"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[text]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]]='row' AND [[parent_source_id]]={:database} AND instr([[text]], {:rollup}) > 0
	`).Bind(dbx.Params{"jobId": jobID, "database": database, "rollup": `"` + rollupSourceID + `"`}).All(&rows); err != nil {
		return "", err
	}
	matching := map[string]bool{}
	compared := 0
	for _, group := range plan.Config.StatusGroups {
		matching[group.ID] = true
	}
	for _, row := range rows {
		values := map[string]struct {
			Value json.RawMessage `json:"value"`
		}{}
		if json.Unmarshal([]byte(row.Text), &values) != nil {
			continue
		}
		shownValues := map[string]string{}
		_ = json.Unmarshal(values[notionImportRowShownKey].Value, &shownValues)
		shown, err := strconv.ParseFloat(shownValues[rollupSourceID], 64)
		if err != nil {
			continue
		}
		ids := []string{}
		_ = json.Unmarshal(values[link.RelationSourceID].Value, &ids)
		found := []string{}
		for _, id := range ids {
			if status, staged := statuses[notionImportRollupRowKey(id)]; staged {
				found = append(found, status)
			}
		}
		// A page whose related pages didn't all come tells nothing.
		if len(found) == 0 || len(found) != len(ids) {
			continue
		}
		compared++
		for _, group := range plan.Config.StatusGroups {
			in := 0
			for _, status := range found {
				for _, option := range group.OptionIDs {
					if status == option {
						in++
						break
					}
				}
			}
			value := float64(in)
			if share {
				value /= float64(len(found))
			}
			if math.Abs(value-shown) > 1e-9 {
				matching[group.ID] = false
			}
		}
	}
	chosen := ""
	for _, group := range plan.Config.StatusGroups {
		if compared == 0 || !matching[group.ID] {
			continue
		}
		if chosen != "" {
			return "", nil
		}
		chosen = group.ID
	}
	return chosen, nil
}

// notionImportRollupRowKey is a Notion page's ID as a relation names it and
// as its row was staged, compared without case or dashes.
func notionImportRollupRowKey(id string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(id), "-", ""))
}
