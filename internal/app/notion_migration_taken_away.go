package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a person deleted in Leafen of what a migration moved stays deleted
// when it runs again, and its report says so: the source still gives it, and
// was told as left as it was. What the source has put inside such a block
// since isn't made either — before, the run stopped there, having no block to
// put it in — but a page or a database it has put there is no part of what
// was deleted, and comes on the nearest block above that stands, or the page.

// notionMigrationTakenAway is a window's sources less the blocks a person
// deleted, with where each of those was.
type notionMigrationTakenAway struct {
	app                core.App
	jobID, migrationID string
	blocks             map[string]notionMigrationTakenBlock
}

// notionMigrationTakenBlock is a block of the source: whether the migration
// made it, whether it stands, and the page a person deleted it on.
type notionMigrationTakenBlock struct {
	SourceID string `db:"source_id"`
	Standing bool   `db:"standing"`
	PageID   string `db:"page_id"`
}

// notionMigrationWithoutTakenAway takes them out of a window of a run again,
// and answers where to say so.
func notionMigrationWithoutTakenAway(
	app core.App, jobID string, payload notionImportJobPayload, sources []storedNotionSource,
) ([]storedNotionSource, []notionMigrationTouch, error) {
	if payload.MigrationRerunSince <= 0 || payload.MigrationID == "" {
		return sources, nil, nil
	}
	away := notionMigrationTakenAway{app: app, jobID: jobID, migrationID: payload.MigrationID, blocks: map[string]notionMigrationTakenBlock{}}
	ids := []string{}
	for _, source := range sources {
		if notionSourceMappingKind(source.Kind) == "block" {
			ids = append(ids, source.SourceID)
		}
		if source.ParentKind == "block" {
			ids = append(ids, source.ParentSourceID)
		}
	}
	if err := away.read(ids); err != nil {
		return nil, nil, err
	}
	kept, said := make([]storedNotionSource, 0, len(sources)), []notionMigrationTouch{}
	for _, source := range sources {
		block, made := away.blocks[source.SourceID]
		isBlock := notionSourceMappingKind(source.Kind) == "block" && !notionImportOwnedFileSource(source.SourceID)
		gone := isBlock && made && !block.Standing && block.PageID != ""
		if source.ParentKind != "block" {
			if gone {
				said = append(said, notionMigrationTouch{PageID: block.PageID, Words: notionMigrationTakenAwayWords(source)})
			} else {
				kept = append(kept, source)
			}
			continue
		}
		parentID, parentKind, err := away.standingAbove(source)
		if err != nil {
			return nil, nil, err
		}
		inside := parentID != source.ParentSourceID
		switch {
		case gone && !inside:
			said = append(said, notionMigrationTouch{PageID: block.PageID, Words: notionMigrationTakenAwayWords(source)})
		case isBlock && inside:
			// With the block that held it, which is said.
		case inside && (source.Kind == "page" || source.Kind == "database"):
			native, err := notionImportMappedID(app, jobID, source.SourceID, notionSourceMappingKind(source.Kind))
			if err != nil {
				return nil, nil, err
			}
			if native == "" {
				source.ParentSourceID, source.ParentKind = parentID, parentKind
			}
			kept = append(kept, source)
		default:
			kept = append(kept, source)
		}
	}
	return kept, said, nil
}

// read reads the blocks the migration made of sources.
func (away *notionMigrationTakenAway) read(sourceIDs []string) error {
	if len(sourceIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(sourceIDs)
	if err != nil {
		return err
	}
	found := []notionMigrationTakenBlock{}
	// A block a run took away itself is no person's deletion, nor is one that
	// went with its page.
	if err := away.app.DB().NewQuery(`
		SELECT [[made]].[[source_id]],
			[[made]].[[native_id]]='' OR EXISTS(SELECT 1 FROM {{leafen_blocks}} AS [[block]] WHERE [[block]].[[id]]=[[made]].[[native_id]]) AS [[standing]],
			COALESCE((SELECT [[page]].[[id]] FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
				JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]]=[[ledger]].[[page_id]] AND [[page]].[[in_trash]]=0
				WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[source_id]]=[[made]].[[source_id]]
					AND [[ledger]].[[kind]]='block' AND [[ledger]].[[state]] NOT IN ('',{:gone})), '') AS [[page_id]]
		FROM (SELECT DISTINCT [[value]] FROM json_each({:ids})) AS [[asked]]
		CROSS JOIN {{leafen_notion_import_mappings}} AS [[made]] ON [[made]].[[job_id]]={:jobId}
			AND [[made]].[[source_id]]=[[asked]].[[value]] AND [[made]].[[kind]]='block'
	`).Bind(dbx.Params{
		"ids": string(encoded), "jobId": away.jobID, "migrationId": away.migrationID, "gone": notionMigrationBlockGone,
	}).All(&found); err != nil {
		return err
	}
	for _, block := range found {
		away.blocks[block.SourceID] = block
	}
	return nil
}

// standingAbove is the nearest thing holding a source that nobody deleted: its
// own parent, or one further up.
func (away *notionMigrationTakenAway) standingAbove(source storedNotionSource) (string, string, error) {
	aboveID, aboveKind := source.ParentSourceID, source.ParentKind
	id, kind := aboveID, aboveKind
	for kind == "block" {
		if _, read := away.blocks[id]; !read {
			if err := away.read([]string{id}); err != nil {
				return "", "", err
			}
		}
		block, made := away.blocks[id]
		if made && block.Standing {
			return aboveID, aboveKind, nil
		}
		// One not made yet is new, or is inside one that was deleted.
		holder, staged, err := notionImportStagedSource(away.app, away.jobID, id)
		if err != nil {
			return "", "", err
		}
		if !staged {
			return aboveID, aboveKind, nil
		}
		id, kind = holder.ParentSourceID, holder.ParentKind
		if made {
			aboveID, aboveKind = id, kind
		}
	}
	return aboveID, aboveKind, nil
}

// notionMigrationTakenAwayWords is what a source reads by in the report.
func notionMigrationTakenAwayWords(source storedNotionSource) string {
	words := source.Title
	if words == "" {
		if plan, err := decodeNotionParagraphSourceText(source.Text); err == nil {
			if words = plan.Text; !strings.HasPrefix(source.Text, notionParagraphSourcePrefix) {
				said, content := []string{}, any(nil)
				if json.Unmarshal([]byte(words), &content) == nil {
					notionMigrationMarkStrings(content, &said)
				}
				words = strings.Join(said, " ")
			}
		}
	}
	return notionMigrationTouchCut(words)
}
