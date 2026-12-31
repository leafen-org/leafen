package app

import (
	"encoding/json"
	"errors"
	"hash/fnv"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a tool's bundle gave each block, kept beside the block's source in the
// ledger (notionMigrationLedgerBlockSource, its place): where it stood, and
// enough of its words, or its file's name, to know it by in the next bundle.
// A tool that gives its blocks no name of their own — a Markdown folder, an
// Evernote file — has the bundle name each after what it says, so a block the
// source changed comes with another name, and the run again knew it for a new
// one (notion_migration_successors.go). Notion's blocks keep their names, and
// none of this is kept of them.
//
// The words are kept as a few numbers made of them, not as words: what a
// person deleted for good isn't readable here.

// notionMigrationMarkWords is how many of a block's numbers a mark keeps.
const notionMigrationMarkWords = 16

type notionMigrationBlockMark struct {
	// The block's parent in the source ("kind:id") and its place there.
	Parent   string `json:"in"`
	Position int    `json:"at,omitzero"`
	// What it is: "text" for any block of words, which its kind may change
	// among, else its own kind.
	Kind string `json:"as"`
	// A file's or picture's name, else the numbers its words make.
	Name  string   `json:"name,omitempty"`
	Words []uint32 `json:"words,omitempty"`
}

const notionMigrationMarkText = "text"

// notionMigrationMarkOf reads the mark of a staged source; false for one that
// is no block, or that nothing tells from another.
func notionMigrationMarkOf(source storedNotionSource) (notionMigrationBlockMark, bool) {
	mark := notionMigrationBlockMark{Parent: source.ParentKind + ":" + source.ParentSourceID, Position: source.Position, Kind: source.Kind}
	switch source.Kind {
	case graphBlockTypeFile, graphBlockTypePDF, graphBlockTypeImage, graphBlockTypeVideo, graphBlockTypeAudio:
		// Its page's, database's or cell's file is no block.
		if notionImportOwnedFileSource(source.SourceID) {
			return mark, false
		}
		if name := strings.TrimSpace(source.Title); name != "" {
			mark.Name = notionMigrationMarkName(name)
		}
		return mark, true
	case "paragraph", "template", "block", graphBlockTypeTable, graphBlockTypeTableRow, graphBlockTypeBookmark, graphBlockTypeLinkPreview:
	default:
		return mark, false
	}
	words, said := "", []string{}
	if source.Kind == "paragraph" || source.Kind == "template" || source.Kind == "block" {
		plan, err := decodeNotionParagraphSourceText(source.Text)
		if err != nil {
			return mark, false
		}
		mark.Kind = notionStagedBlockType(source, &plan)
		if words = plan.Text; words == "" {
			notionMigrationMarkStrings(notionBundleBlockSaid(plan.Content), &said)
		}
	} else {
		// A table, its row or a bookmark is staged by its content.
		content := map[string]any{}
		if json.Unmarshal([]byte(source.Text), &content) != nil {
			return mark, false
		}
		notionMigrationMarkStrings(notionBundleBlockSaid(content), &said)
	}
	if words == "" {
		words = strings.Join(said, " ")
	}
	if _, text := graphTextBlockTypes[mark.Kind]; text {
		mark.Kind = notionMigrationMarkText
	}
	mark.Words = notionMigrationMarkNumbers(words)
	return mark, true
}

// notionMigrationMarkStrings gathers the words of a block's content — a
// table row's cells, a bookmark's address — less how they look.
func notionMigrationMarkStrings(value any, into *[]string) {
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			if key != "color" && key != "annotations" && key != "type" {
				notionMigrationMarkStrings(typed[key], into)
			}
		}
	case []any:
		for _, child := range typed {
			notionMigrationMarkStrings(child, into)
		}
	case string:
		*into = append(*into, typed)
	}
}

func notionMigrationMarkNumber(words string) uint32 {
	digest := fnv.New32a()
	_, _ = digest.Write([]byte(words))
	return digest.Sum32()
}

func notionMigrationMarkName(name string) string {
	return strings.ToLower(comparedText(name))
}

// notionMigrationMarkNumbers are the smallest numbers the words' pairs of
// characters make: two texts that read alike share most of them.
func notionMigrationMarkNumbers(words string) []uint32 {
	runes := []rune(strings.Join(strings.Fields(strings.ToLower(comparedText(words))), " "))
	if len(runes) == 0 {
		return nil
	}
	numbers := []uint32{}
	if len(runes) == 1 {
		numbers = append(numbers, notionMigrationMarkNumber(string(runes)))
	}
	for index := 0; index+1 < len(runes); index++ {
		numbers = append(numbers, notionMigrationMarkNumber(string(runes[index:index+2])))
	}
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	return slices.Clip(numbers[:min(len(numbers), notionMigrationMarkWords)])
}

// alike is how much of two marks' words is the same, 0 to 1: of the smallest
// numbers of both, the share both have.
func (mark notionMigrationBlockMark) alike(other notionMigrationBlockMark) float64 {
	if len(mark.Words) == 0 || len(other.Words) == 0 {
		return 0
	}
	taken, shared := 0, 0
	for left, right := 0, 0; taken < notionMigrationMarkWords && (left < len(mark.Words) || right < len(other.Words)); taken++ {
		switch {
		case right == len(other.Words) || left < len(mark.Words) && mark.Words[left] < other.Words[right]:
			left++
		case left == len(mark.Words) || other.Words[right] < mark.Words[left]:
			right++
		default:
			left, right, shared = left+1, right+1, shared+1
		}
	}
	return float64(shared) / float64(taken)
}

// bundleSourceToolLeafenFile is the tool the import screen names a file
// another Leafen exported by.
const bundleSourceToolLeafenFile = "leafen:archive"

// notionMigrationMarksBlocks says whether a migration's blocks are known by
// marks: one from another tool's bundle, not one from Notion or of another
// Leafen's file, whose blocks keep their names.
func notionMigrationMarksBlocks(app core.App, job storedJob, payload notionImportJobPayload) (bool, error) {
	if payload.MigrationID == "" {
		return false, nil
	}
	source, err := loadBundleSource(app, job.Owner, job.WorkspaceID, payload.ConnectionID)
	if errors.Is(err, errBundleSourceNotFound) {
		return false, nil
	}
	return err == nil && source.Tool != bundleSourceToolLeafenFile, err
}

// keepNotionMigrationBlockMarks keeps the marks of the blocks a run read, a
// window of its sources a turn; true while more remain. One a person deleted
// keeps its own too: the next bundle may bring it changed.
func keepNotionMigrationBlockMarks(app core.App, job storedJob, payload *notionImportJobPayload) (bool, error) {
	if payload.MarksKept {
		return false, nil
	}
	if payload.MarkCursor == 0 {
		marks, err := notionMigrationMarksBlocks(app, job, *payload)
		if err != nil || !marks {
			payload.MarksKept = err == nil
			return false, err
		}
	}
	more, err := keepNotionMigrationMarksOf(app, payload.MigrationID, job.ID, &payload.MarkCursor)
	payload.MarksKept = err == nil && !more
	return more, err
}

// keepNotionMigrationEarlierMarks keeps the marks of a migration no run kept
// any of, from what its last finished run read, which stays a while
// (notion_import_retention_policy.go): what it moved before runs kept marks
// is known in its next bundle too.
func keepNotionMigrationEarlierMarks(app core.App, job storedJob, payload *notionImportJobPayload) (bool, error) {
	if payload.EarlierMarksKept {
		return false, nil
	}
	if payload.EarlierRunID == "" {
		if err := app.DB().NewQuery(`
			SELECT COALESCE((SELECT [[id]] FROM {{leafen_jobs}}
				WHERE [[kind]]={:kind} AND [[workspace_id]]={:workspaceId} AND [[id]]<>{:jobId} AND [[status]]={:completed}
					AND json_extract([[payload_json]], '$.migrationId')={:migrationId}
					AND NOT EXISTS (SELECT 1 FROM {{leafen_notion_migration_ledger}}
						WHERE [[migration_id]]={:migrationId} AND [[kind]]={:given} AND [[place]]!='')
				ORDER BY [[created]] DESC, [[id]] DESC LIMIT 1), '')
		`).Bind(dbx.Params{
			"kind": notionImportJobKind, "workspaceId": job.WorkspaceID, "jobId": job.ID, "completed": durableJobStatusCompleted,
			"migrationId": payload.MigrationID, "given": notionMigrationLedgerBlockSource,
		}).Row(&payload.EarlierRunID); err != nil {
			return false, err
		}
		if payload.EarlierRunID == "" {
			payload.EarlierMarksKept = true
			return false, nil
		}
	}
	more, err := keepNotionMigrationMarksOf(app, payload.MigrationID, payload.EarlierRunID, &payload.EarlierMarkCursor)
	payload.EarlierMarksKept = err == nil && !more
	return more, err
}

// keepNotionMigrationMarksOf keeps the marks of a window of what a run's job
// read, after the cursor; true while more remain.
func keepNotionMigrationMarksOf(app core.App, migrationID, jobID string, cursor *int64) (bool, error) {
	sources := []storedNotionSource{}
	if err := app.DB().NewQuery(`
		SELECT [[sequence]],[[source_id]],[[kind]],[[parent_source_id]],[[parent_kind]],[[position]],[[title]],[[text]]
		FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[sequence]]>{:cursor} AND [[kind]] NOT IN ('page','database','property','row','issue','view')
		ORDER BY [[sequence]] LIMIT {:limit}
	`).Bind(dbx.Params{"jobId": jobID, "cursor": *cursor, "limit": notionMigrationLedgerWindow}).All(&sources); err != nil {
		return false, err
	}
	marks := make(map[string]string, len(sources))
	for _, source := range sources {
		*cursor = source.Sequence
		mark, marked := notionMigrationMarkOf(source)
		if !marked {
			continue
		}
		encoded, err := json.Marshal(mark)
		if err != nil {
			return false, err
		}
		marks[source.SourceID] = string(encoded)
	}
	encoded, err := json.Marshal(marks)
	if err != nil {
		return false, err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_migration_ledger}}
			([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[page_id]],[[state]],[[place]])
		SELECT [[ledger]].[[migration_id]], [[ledger]].[[workspace_id]], [[ledger]].[[source_id]], {:kind}, [[ledger]].[[native_id]],
			'', '', [[mark]].[[value]]
		FROM json_each({:marks}) AS [[mark]]
		CROSS JOIN {{leafen_notion_migration_ledger}} AS [[ledger]] ON [[ledger]].[[migration_id]]={:migrationId}
			AND [[ledger]].[[source_id]]=[[mark]].[[key]] AND [[ledger]].[[kind]]='block'
		WHERE TRUE
		ON CONFLICT ([[migration_id]],[[source_id]],[[kind]]) DO UPDATE SET [[place]]=excluded.[[place]]
			WHERE [[place]]!=excluded.[[place]]
	`).Bind(dbx.Params{"migrationId": migrationID, "kind": notionMigrationLedgerBlockSource, "marks": string(encoded)}).Execute()
	return len(sources) == notionMigrationLedgerWindow, err
}
