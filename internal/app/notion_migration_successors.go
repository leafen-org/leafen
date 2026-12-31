package app

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Which block of a tool's next bundle is one the run before made, now that
// the source changed it. A tool that gives its blocks no names has them named
// after what they say (notion_migration_block_marks.go), so a changed one came
// as one gone and one new: a run again put back what a person had deleted here
// (2026-12-29: a CSV taken off a page came back once the CSV changed), and
// counted a page whose line changed as left as it was. Once a run has read its
// source, and before it makes anything, each page's blocks the source no
// longer gives are held against those it gives for the first time, and a pair
// that reads as one block takes the new name in the ledger and the job; the
// rest of the run then knows it for the block it made — it writes the source's
// words in it where it stands, or leaves it deleted where a person deleted it.
//
// This is the one place that decides it. A block a person changed here keeps
// its name: it stays as they have it, and the source's, held to be of it and
// of no other, comes beside it. So does a file that still stands, whose bytes
// a run doesn't write in place: the new one comes and the old one goes.

// notionMigrationFollowing is where a run is with this, in its payload, and
// with keeping the marks its next run will go by.
type notionMigrationFollowing struct {
	FollowCursor   string `json:"followCursor,omitempty"`
	BlocksFollowed bool   `json:"blocksFollowed,omitzero"`
	MarkCursor     int64  `json:"markCursor,omitzero"`
	MarksKept      bool   `json:"marksKept,omitzero"`
	// The run before's, where it kept none itself.
	EarlierRunID      string `json:"earlierRunId,omitempty"`
	EarlierMarkCursor int64  `json:"earlierMarkCursor,omitzero"`
	EarlierMarksKept  bool   `json:"earlierMarksKept,omitzero"`
	// Whether its pages were held against each other (notion_migration_renamed_pages.go).
	PagesFollowed bool `json:"pagesFollowed,omitzero"`
}

const (
	notionMigrationFollowPages = 50
	// How alike the words must read: more for one a person deleted, whose
	// wrong pair would leave a new line out — two sentences that end alike
	// reach 0.4 —, less for one that stands where the two are all that changed
	// between the same neighbors, and nearly the same elsewhere.
	notionMigrationAlikeStanding = 0.3
	notionMigrationAlikeDeleted  = 0.5
	notionMigrationAlikeAlone    = 0.1
	notionMigrationAlikeAfar     = 0.8
	// Past this many comparisons on one page, only near ones are made.
	notionMigrationFollowCompared = 1_000_000
	notionMigrationFollowNear     = 100
)

// notionMigrationFollowBlock is a block of a page as the bundle before gave
// it (a ledger's) or as this one does (a source).
type notionMigrationFollowBlock struct {
	sourceID, nativeID, state, place string
	mark                             notionMigrationBlockMark
	// Whether both bundles give it by this name.
	known bool
	// A ledger's: whether it stands in Leafen, on the page the run left it on.
	standing bool
	// Its known neighbors on either side among its parent's, and its place
	// among those not known.
	after, before string
	rank          int
}

// notionMigrationFilesBack is how many of the files kept back a turn takes up.
const notionMigrationFilesBack = 100

// notionMigrationFileKeptBack says whether a block's file waits until its
// blocks are paired: one a person deleted here isn't copied for nothing. Its
// task stays pending, by which it is found again.
func notionMigrationFileKeptBack(app core.App, job storedJob, payload notionImportJobPayload, sourceID string, blueprint bool) (bool, error) {
	if payload.MigrationRerunSince <= 0 || payload.BlocksFollowed || blueprint || notionImportOwnedFileSource(sourceID) {
		return false, nil
	}
	return notionMigrationMarksBlocks(app, job, payload)
}

// followNotionMigrationSource pairs the blocks of what a run again read, then
// has the files kept back copied; true while either has more to do.
func (r *durableJobRunner) followNotionMigrationSource(job storedJob, payload *notionImportJobPayload) (bool, error) {
	if payload.MigrationRerunSince <= 0 {
		return false, nil
	}
	if more, err := followNotionMigrationBlocks(r.app, job, payload); err != nil || more {
		return more, err
	}
	if err := followNotionMigrationPages(r.app, job, payload); err != nil {
		return false, err
	}
	err := r.app.DB().NewQuery(`
		SELECT [[source_id]] FROM {{leafen_notion_import_file_tasks}}
		WHERE [[job_id]]={:jobId} AND [[status]]='pending' ORDER BY [[source_id]] LIMIT {:limit}
	`).Bind(dbx.Params{"jobId": job.ID, "limit": notionMigrationFilesBack}).Column(&payload.PendingFileIDs)
	return len(payload.PendingFileIDs) > 0, err
}

// followNotionMigrationBlocks pairs a window of pages; true while more remain.
func followNotionMigrationBlocks(app core.App, job storedJob, payload *notionImportJobPayload) (bool, error) {
	if payload.BlocksFollowed || payload.MigrationRerunSince <= 0 {
		return false, nil
	}
	if payload.FollowCursor == "" {
		marks, err := notionMigrationMarksBlocks(app, job, *payload)
		if err != nil || !marks {
			payload.BlocksFollowed = err == nil
			return false, err
		}
		if more, err := keepNotionMigrationEarlierMarks(app, job, payload); err != nil || more {
			return more, err
		}
	}
	// The pages this run read again that have a block it didn't.
	pages := []struct {
		PageID   string `db:"page_id"`
		SourceID string `db:"source_id"`
		Kind     string `db:"kind"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[held]].[[page_id]], [[page]].[[source_id]], [[page]].[[kind]]
		FROM (
			SELECT DISTINCT [[ledger]].[[page_id]] FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
			WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[kind]]='block' AND [[ledger]].[[page_id]]>{:cursor}
				AND NOT ` + notionMigrationBlockPresentSQL + `
			ORDER BY [[ledger]].[[page_id]] LIMIT {:limit}
		) AS [[held]]
		LEFT JOIN {{leafen_notion_migration_ledger}} AS [[page]] ON [[page]].[[migration_id]]={:migrationId}
			AND [[page]].[[native_id]]=[[held]].[[page_id]] AND [[page]].[[kind]] IN ('page','row')
		ORDER BY [[held]].[[page_id]]
	`).Bind(dbx.Params{
		"migrationId": payload.MigrationID, "jobId": job.ID, "cursor": payload.FollowCursor, "limit": notionMigrationFollowPages,
	}).All(&pages); err != nil {
		return false, err
	}
	seen := map[string]bool{}
	for _, page := range pages {
		seen[page.PageID], payload.FollowCursor = true, page.PageID
		// A page whose reading was refused in part doesn't say what is gone.
		if page.SourceID == "" {
			continue
		}
		if refused, err := notionMigrationPageRefused(app, job.ID, payload.MigrationID, page.PageID); err != nil {
			return false, err
		} else if refused {
			continue
		}
		if err := followNotionMigrationPage(app, job.ID, payload.MigrationID, page.PageID, page.Kind+":"+page.SourceID); err != nil {
			return false, err
		}
	}
	payload.BlocksFollowed = len(seen) < notionMigrationFollowPages
	return !payload.BlocksFollowed, nil
}

// followNotionMigrationPage pairs one page's blocks, a parent's at a time from
// the page down, so what a renamed block holds is held against what it held.
func followNotionMigrationPage(app core.App, jobID, migrationID, pageID, source string) error {
	before, err := loadNotionMigrationFollowBefore(app, jobID, migrationID, pageID)
	if err != nil {
		return err
	}
	now, err := loadNotionMigrationFollowNow(app, jobID, source)
	if err != nil {
		return err
	}
	documents := map[string]*notionYgoDocument{}
	asLeft := func(block *notionMigrationFollowBlock) (bool, error) {
		stored, found, err := loadStoredNotionBlock(app, block.nativeID)
		if err != nil || !found || stored.PageID != pageID {
			return false, err
		}
		document, err := loadNotionYgoDocument(app, pageID, documents)
		if err != nil {
			return false, err
		}
		return notionMigrationBlockAsLeft(stored, document, block.state)
	}
	parents := [][2]string{{source, source}}
	for len(parents) > 0 {
		was, is := parents[0][0], parents[0][1]
		parents = parents[1:]
		olds, news := before[was], now[is]
		renamed, err := pairNotionMigrationBlocks(olds, news, asLeft)
		if err != nil {
			return err
		}
		for _, old := range olds {
			name := old.sourceID
			if next, paired := renamed[old.sourceID]; paired {
				name = next
				if err := renameNotionMigrationBlock(app, jobID, migrationID, old.sourceID, next, before["block:"+old.sourceID]); err != nil {
					return err
				}
			} else if !old.known {
				continue
			}
			if len(before["block:"+old.sourceID]) > 0 {
				parents = append(parents, [2]string{"block:" + old.sourceID, "block:" + name})
			}
		}
	}
	return nil
}

// loadNotionMigrationFollowBefore reads a page's blocks as the ledger has
// them, by their parent in the source, in their order there. A sub-page
// stands among them as a neighbor.
func loadNotionMigrationFollowBefore(app core.App, jobID, migrationID, pageID string) (map[string][]*notionMigrationFollowBlock, error) {
	rows := []struct {
		SourceID string `db:"source_id"`
		NativeID string `db:"native_id"`
		State    string `db:"state"`
		Place    string `db:"place"`
		Mark     string `db:"mark"`
		Known    bool   `db:"known"`
		Standing bool   `db:"standing"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[ledger]].[[source_id]], [[ledger]].[[native_id]], [[ledger]].[[state]], [[ledger]].[[place]],
			COALESCE([[given]].[[place]], '') AS [[mark]], ` + notionMigrationBlockPresentSQL + ` AS [[known]],
			EXISTS(SELECT 1 FROM {{leafen_blocks}} AS [[block]] WHERE [[block]].[[id]]=[[ledger]].[[native_id]]) AS [[standing]]
		FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
		LEFT JOIN {{leafen_notion_migration_ledger}} AS [[given]] ON [[given]].[[migration_id]]=[[ledger]].[[migration_id]]
			AND [[given]].[[source_id]]=[[ledger]].[[source_id]] AND [[given]].[[kind]]={:given}
		WHERE [[ledger]].[[migration_id]]={:migrationId} AND ([[ledger]].[[page_id]]={:pageId} AND [[ledger]].[[kind]]='block'
			OR [[ledger]].[[kind]]='page' AND [[ledger]].[[native_id]] IN (SELECT [[id]] FROM {{leafen_blocks}}
				WHERE [[page_id]]={:pageId} AND [[type]]='child_page'))
	`).Bind(dbx.Params{
		"jobId": jobID, "migrationId": migrationID, "pageId": pageID, "given": notionMigrationLedgerBlockSource,
	}).All(&rows); err != nil {
		return nil, err
	}
	held := map[string][]*notionMigrationFollowBlock{}
	for _, row := range rows {
		block := &notionMigrationFollowBlock{
			sourceID: row.SourceID, nativeID: row.NativeID, state: row.State, place: row.Place, known: row.Known, standing: row.Standing,
		}
		// One without a mark, from a run before they were kept, is a neighbor
		// where the run left it, and pairs with none.
		if row.Mark == "" || json.Unmarshal([]byte(row.Mark), &block.mark) != nil {
			place := notionMigrationBlockPlace{}
			if json.Unmarshal([]byte(row.Place), &place) != nil || place.SourceParent == "" {
				continue
			}
			block.mark = notionMigrationBlockMark{Parent: place.SourceParent, Position: place.SourcePosition}
		}
		held[block.mark.Parent] = append(held[block.mark.Parent], block)
	}
	return orderNotionMigrationFollowed(held), nil
}

// loadNotionMigrationFollowNow reads a page's blocks as this run's source
// gave them, by their parent there, in their order.
func loadNotionMigrationFollowNow(app core.App, jobID, page string) (map[string][]*notionMigrationFollowBlock, error) {
	held := map[string][]*notionMigrationFollowBlock{}
	kinds, ids := []string{"page", "row"}, []string{page[strings.Index(page, ":")+1:]}
	for len(ids) > 0 {
		encoded, err := json.Marshal(map[string][]string{"kinds": kinds, "ids": ids})
		if err != nil {
			return nil, err
		}
		// The words are read of a block no run made alone.
		rows := []struct {
			storedNotionSource
			Known bool `db:"known"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[source]].[[sequence]], [[source]].[[source_id]], [[source]].[[kind]], [[source]].[[parent_source_id]],
				[[source]].[[parent_kind]], [[source]].[[position]], [[source]].[[title]],
				CASE WHEN [[made]].[[source_id]] IS NULL THEN [[source]].[[text]] ELSE '' END AS [[text]],
				[[made]].[[source_id]] IS NOT NULL AS [[known]]
			FROM {{leafen_notion_import_sources}} AS [[source]]
			LEFT JOIN {{leafen_notion_import_mappings}} AS [[made]] ON [[made]].[[job_id]]=[[source]].[[job_id]]
				AND [[made]].[[source_id]]=[[source]].[[source_id]]
			WHERE [[source]].[[job_id]]={:jobId} AND [[source]].[[parent_source_id]] IN (SELECT [[value]] FROM json_each({:parents}, '$.ids'))
				AND [[source]].[[parent_kind]] IN (SELECT [[value]] FROM json_each({:parents}, '$.kinds')) AND [[source]].[[kind]] NOT IN ('issue','view','property','row')
		`).Bind(dbx.Params{"jobId": jobID, "parents": string(encoded)}).All(&rows); err != nil {
			return nil, err
		}
		kinds, ids = []string{"block"}, ids[:0:0]
		for _, row := range rows {
			block := &notionMigrationFollowBlock{sourceID: row.SourceID, known: row.Known}
			marked := false
			if block.mark, marked = notionMigrationMarkOf(row.storedNotionSource); !marked && !row.Known {
				continue
			}
			held[block.mark.Parent] = append(held[block.mark.Parent], block)
			if notionSourceMappingKind(row.Kind) == "block" {
				ids = append(ids, row.SourceID)
			}
		}
	}
	return orderNotionMigrationFollowed(held), nil
}

// orderNotionMigrationFollowed puts each parent's blocks in their order and
// tells each its known neighbors.
func orderNotionMigrationFollowed(held map[string][]*notionMigrationFollowBlock) map[string][]*notionMigrationFollowBlock {
	for _, blocks := range held {
		slices.SortStableFunc(blocks, func(left, right *notionMigrationFollowBlock) int {
			return cmp.Or(cmp.Compare(left.mark.Position, right.mark.Position), cmp.Compare(left.sourceID, right.sourceID))
		})
		last, rank := "", 0
		for _, block := range blocks {
			block.after = last
			if block.known {
				last = block.sourceID
				continue
			}
			block.rank = rank
			rank++
		}
		last = ""
		for _, block := range slices.Backward(blocks) {
			block.before = last
			if block.known {
				last = block.sourceID
			}
		}
	}
	return held
}

// pairNotionMigrationBlocks says which of the blocks a parent held and the
// source no longer gives takes the name of which of those it gives for the
// first time, the surest pairs first.
func pairNotionMigrationBlocks(
	olds, news []*notionMigrationFollowBlock, asLeft func(*notionMigrationFollowBlock) (bool, error),
) (map[string]string, error) {
	unknown := func(blocks []*notionMigrationFollowBlock) ([]*notionMigrationFollowBlock, map[[2]string]int, map[string]int) {
		left, between, named := []*notionMigrationFollowBlock{}, map[[2]string]int{}, map[string]int{}
		for _, block := range blocks {
			if !block.known {
				left = append(left, block)
				between[[2]string{block.after, block.before}]++
				named[block.mark.Name]++
			}
		}
		return left, between, named
	}
	gone, goneBetween, goneNamed := unknown(olds)
	fresh, freshBetween, freshNamed := unknown(news)
	type pair struct {
		old, new *notionMigrationFollowBlock
		sure     float64
	}
	pairs, all := []pair{}, len(gone)*len(fresh) <= notionMigrationFollowCompared
	for _, old := range gone {
		if old.state == "" || old.state == notionMigrationBlockGone || old.mark.Kind == "" {
			continue
		}
		file := old.mark.Name != ""
		for _, next := range fresh {
			apart := max(old.rank-next.rank, next.rank-old.rank)
			if old.mark.Kind != next.mark.Kind || !all && apart > notionMigrationFollowNear {
				continue
			}
			here := old.after == next.after || old.before == next.before
			sure := 0.0
			if file {
				if old.mark.Name != next.mark.Name || !here && (goneNamed[old.mark.Name] > 1 || freshNamed[next.mark.Name] > 1) {
					continue
				}
				sure = 1
			} else {
				between := [2]string{old.after, old.before}
				needed := notionMigrationAlikeDeleted
				switch {
				case !here:
					needed = notionMigrationAlikeAfar
				case !old.standing:
				case between == [2]string{next.after, next.before} && goneBetween[between] == 1 && freshBetween[between] == 1:
					needed = notionMigrationAlikeAlone
				default:
					needed = notionMigrationAlikeStanding
				}
				if sure = old.mark.alike(next.mark); sure < needed {
					continue
				}
			}
			if here {
				sure++
			}
			pairs = append(pairs, pair{old, next, sure})
		}
	}
	slices.SortStableFunc(pairs, func(left, right pair) int {
		apart := func(one pair) int { return max(one.old.rank-one.new.rank, one.new.rank-one.old.rank) }
		return cmp.Or(cmp.Compare(right.sure, left.sure), cmp.Compare(apart(left), apart(right)))
	})
	renamed, paired := map[string]string{}, map[*notionMigrationFollowBlock]bool{}
	for _, one := range pairs {
		if paired[one.old] || paired[one.new] {
			continue
		}
		paired[one.old], paired[one.new] = true, true
		if one.old.standing {
			if one.old.mark.Name != "" {
				continue
			}
			if left, err := asLeft(one.old); err != nil {
				return nil, err
			} else if !left {
				continue
			}
		}
		renamed[one.old.sourceID] = one.new.sourceID
	}
	return renamed, nil
}

// renameNotionMigrationBlock gives a block the name this run's source has for
// it, in the ledger and the job, and tells the ledger's blocks it held. A
// block an earlier run took away may have had that name, and left how its
// source gave it: that goes first.
func renameNotionMigrationBlock(app core.App, jobID, migrationID, was, is string, held []*notionMigrationFollowBlock) error {
	params := dbx.Params{"jobId": jobID, "migrationId": migrationID, "was": was, "is": is, "given": notionMigrationLedgerBlockSource}
	return app.RunInTransaction(func(tx core.App) error {
		if _, err := tx.DB().NewQuery(`
			UPDATE {{leafen_notion_import_mappings}} SET [[source_id]]={:is}
			WHERE [[job_id]]={:jobId} AND [[source_id]]={:was} AND [[kind]]='block'
		`).Bind(params).Execute(); err != nil {
			return err
		}
		if _, err := tx.DB().NewQuery(`
			DELETE FROM {{leafen_notion_migration_ledger}}
			WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:is} AND [[kind]]={:given}
		`).Bind(params).Execute(); err != nil {
			return err
		}
		if _, err := tx.DB().NewQuery(`
			UPDATE {{leafen_notion_migration_ledger}} SET [[source_id]]={:is}
			WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:was} AND [[kind]] IN ('block',{:given})
		`).Bind(params).Execute(); err != nil {
			return err
		}
		for _, block := range held {
			place := notionMigrationBlockPlace{}
			if json.Unmarshal([]byte(block.place), &place) != nil || place.SourceParent != "block:"+was {
				continue
			}
			place.SourceParent = "block:" + is
			encoded, err := json.Marshal(place)
			if err != nil {
				return err
			}
			if _, err := tx.DB().NewQuery(`
				UPDATE {{leafen_notion_migration_ledger}} SET [[place]]={:place}
				WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:sourceId} AND [[kind]] IN ('block','page')
			`).Bind(dbx.Params{"place": string(encoded), "migrationId": migrationID, "sourceId": block.sourceID}).Execute(); err != nil {
				return err
			}
			block.place = string(encoded)
		}
		return nil
	})
}
