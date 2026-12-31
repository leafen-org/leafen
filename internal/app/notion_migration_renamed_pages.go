package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// A note renamed where it came from, brought again. A tool that keeps notes as
// files has them known by their path, so a renamed note came as a new page
// beside the old one, and nothing said they were one (2026-12-29: the line a
// person had added stood on the old page alone). Nobody can be sure of it from
// a path, so the two stay as they are; but a page the source no longer gives
// and one it gives for the first time, in the same folder or by the same name,
// that say mostly the same are told together, each a link, by the report and
// where the run ends. As long as both stand and the source gives only the new
// one, so does every run after.

// notionMigrationLedgerPageRenamed keeps, by the old page's source ID, the new
// one's as its state.
const notionMigrationLedgerPageRenamed = "page_renamed"

const (
	// How many pages of each side a run holds against each other.
	notionMigrationRenamedCompared = 1000
	// How much of what the two say is the same, and at least how much of it,
	// in the numbers their marks keep (notion_migration_block_marks.go).
	notionMigrationRenamedAlike = 0.5
	notionMigrationRenamedLeast = 10
	// A file's or picture's name counts as this many.
	notionMigrationRenamedName = 4
	// How many of their lines it holds against each other where they aren't
	// the same.
	notionMigrationRenamedLines = 1_000_000
)

// notionMigrationToolsNamingPages are tools whose pages keep names of their
// own: a new page there is another page, however alike.
var notionMigrationToolsNamingPages = map[string]bool{
	"app.leafen.importtoolbox:confluence": true, "app.leafen.importtoolbox:siyuan": true,
}

// notionMigrationComparedPage is a page or row one bundle gives and the other
// doesn't, with the marks of its blocks.
type notionMigrationComparedPage struct {
	SourceID string `db:"source_id"`
	Kind     string `db:"kind"`
	NativeID string `db:"native_id"`
	Title    string `db:"title"`
	Parent   string `db:"parent"`
	marks    []notionMigrationSaidMark
	// Its lines, each with how many of its marks say it, and their weight.
	lines  map[string]int
	weight int
}

// notionMigrationSaidMark is a mark with what it says in one string, made
// once: a page is held against up to a thousand others.
type notionMigrationSaidMark struct {
	notionMigrationBlockMark
	said string
}

func (page *notionMigrationComparedPage) add(mark notionMigrationBlockMark) {
	if page.lines == nil {
		page.lines = map[string]int{}
	}
	said := fmt.Sprint(mark.Kind, "\x00", mark.Name, "\x00", mark.Words)
	page.marks = append(page.marks, notionMigrationSaidMark{mark, said})
	page.lines[said]++
	page.weight += mark.weight()
}

func (mark notionMigrationBlockMark) weight() int {
	if mark.Name != "" {
		return notionMigrationRenamedName
	}
	return len(mark.Words)
}

// alike is how much of what two pages say is the same, 0 to 1, and how much
// that is: the lines they share, then of the rest those most alike, while the
// run has comparisons left for them.
func (page *notionMigrationComparedPage) alike(other *notionMigrationComparedPage, left *int) (float64, float64) {
	all := float64(page.weight + other.weight)
	if all == 0 || 2*float64(min(page.weight, other.weight))/all < notionMigrationRenamedAlike {
		return 0, 0
	}
	var same map[string]int
	for line, count := range page.lines {
		if both := min(count, other.lines[line]); both > 0 {
			if same == nil {
				same = map[string]int{}
			}
			same[line] = both
		}
	}
	shared := 0.0
	rest := func(marks []notionMigrationSaidMark, weight int, count bool) ([]notionMigrationSaidMark, int) {
		if same == nil {
			return marks, weight
		}
		used, unlike, weight := map[string]int{}, make([]notionMigrationSaidMark, 0, len(marks)), 0
		for _, mark := range marks {
			if used[mark.said] < same[mark.said] {
				used[mark.said]++
				if count {
					shared += float64(mark.weight())
				}
				continue
			}
			unlike, weight = append(unlike, mark), weight+mark.weight()
		}
		return unlike, weight
	}
	mine, myWeight := rest(page.marks, page.weight, true)
	others, otherWeight := rest(other.marks, other.weight, false)
	if 2*(shared+float64(min(myWeight, otherWeight)))/all < notionMigrationRenamedAlike {
		return 0, 0
	}
	if cost := len(mine) * len(others); cost <= *left {
		*left -= cost
		taken := make([]bool, len(others))
		for _, mark := range mine {
			best, found := notionMigrationAlikeStanding, -1
			for index, next := range others {
				if like := mark.alike(next.notionMigrationBlockMark); !taken[index] && mark.Kind == next.Kind && like > best {
					best, found = like, index
				}
			}
			if found >= 0 {
				taken[found] = true
				shared += best * float64(min(mark.weight(), others[found].weight()))
			}
		}
	}
	return 2 * shared / all, shared
}

// followNotionMigrationPages pairs, once a run again has read its source, the
// pages it no longer gives with those it gives for the first time.
func followNotionMigrationPages(app core.App, job storedJob, payload *notionImportJobPayload) error {
	if payload.PagesFollowed || payload.MigrationRerunSince <= 0 {
		return nil
	}
	if marks, err := notionMigrationMarksBlocks(app, job, *payload); err != nil || !marks {
		payload.PagesFollowed = err == nil
		return err
	}
	source, err := loadBundleSource(app, job.Owner, job.WorkspaceID, payload.ConnectionID)
	if err != nil {
		return err
	}
	if !notionMigrationToolsNamingPages[source.Tool] {
		gone, fresh, err := loadNotionMigrationComparedPages(app, job.ID, payload.MigrationID)
		if err != nil {
			return err
		}
		if err := keepNotionMigrationPagesRenamed(app, payload.MigrationID, pairNotionMigrationPages(gone, fresh)); err != nil {
			return err
		}
	}
	payload.PagesFollowed = true
	return nil
}

// pairNotionMigrationPages says which page the source no longer gives reads
// as which it gives for the first time, by their sources, the surest first.
func pairNotionMigrationPages(gone, fresh []*notionMigrationComparedPage) map[string]string {
	type pair struct {
		old, new *notionMigrationComparedPage
		sure     float64
	}
	pairs, left := []pair{}, notionMigrationRenamedLines
	for _, old := range gone {
		for _, next := range fresh {
			if old.Kind != next.Kind || old.Parent != next.Parent && comparedText(old.Title) != comparedText(next.Title) {
				continue
			}
			if like, shared := old.alike(next, &left); like >= notionMigrationRenamedAlike && shared >= notionMigrationRenamedLeast {
				pairs = append(pairs, pair{old, next, like})
			}
		}
	}
	slices.SortStableFunc(pairs, func(left, right pair) int { return cmp.Compare(right.sure, left.sure) })
	renamed, taken := map[string]string{}, map[string]bool{}
	for _, one := range pairs {
		if renamed[one.old.SourceID] == "" && !taken[one.new.SourceID] {
			renamed[one.old.SourceID], taken[one.new.SourceID] = one.new.SourceID, true
		}
	}
	return renamed
}

// loadNotionMigrationComparedPages reads the pages and rows this run's source
// no longer gives, still in Leafen, and those it gives for the first time,
// each with its parent in the source and its blocks' marks.
func loadNotionMigrationComparedPages(app core.App, jobID, migrationID string) ([]*notionMigrationComparedPage, []*notionMigrationComparedPage, error) {
	gone, fresh := []*notionMigrationComparedPage{}, []*notionMigrationComparedPage{}
	params := func() dbx.Params {
		return dbx.Params{
			"jobId": jobID, "migrationId": migrationID, "limit": notionMigrationRenamedCompared, "given": notionMigrationLedgerBlockSource,
		}
	}
	// A row's parent is its data source, which the ledger has by its own ID.
	if err := app.DB().NewQuery(`
		SELECT [[ledger]].[[source_id]], [[ledger]].[[kind]], [[ledger]].[[native_id]], [[page]].[[title]],
			CASE WHEN json_valid([[ledger]].[[place]]) AND json_extract([[ledger]].[[place]], '$.sourceParent') IS NOT NULL
				THEN substr(json_extract([[ledger]].[[place]], '$.sourceParent'), instr(json_extract([[ledger]].[[place]], '$.sourceParent'), ':') + 1)
				ELSE COALESCE((SELECT [[above]].[[source_id]] FROM {{leafen_notion_migration_ledger}} AS [[above]]
					WHERE [[above]].[[migration_id]]={:migrationId} AND [[above]].[[kind]] IN ('page','data_source')
						AND [[above]].[[native_id]]=CASE WHEN [[ledger]].[[kind]]='row' THEN [[page]].[[data_source_id]] ELSE [[page]].[[parent_id]] END
					LIMIT 1), '') END AS [[parent]]
		FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]]=[[ledger]].[[native_id]] AND [[page]].[[in_trash]]=0 AND [[page]].[[notion_import_staging]]=0
		WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[kind]] IN ('page','row')
			AND NOT EXISTS(SELECT 1 FROM {{leafen_notion_import_sources}} AS [[source]]
				WHERE [[source]].[[job_id]]={:jobId} AND [[source]].[[source_id]]=[[ledger]].[[source_id]])
		ORDER BY [[page]].[[created]], [[page]].[[id]] LIMIT {:limit}
	`).Bind(params()).All(&gone); err != nil || len(gone) == 0 {
		return nil, nil, err
	}
	if err := app.DB().NewQuery(`
		SELECT [[source]].[[source_id]], [[source]].[[kind]], '' AS [[native_id]], [[source]].[[title]], [[source]].[[parent_source_id]] AS [[parent]]
		FROM {{leafen_notion_import_sources}} AS [[source]]
		WHERE [[source]].[[job_id]]={:jobId} AND [[source]].[[kind]] IN ('page','row')
			AND NOT EXISTS(SELECT 1 FROM {{leafen_notion_import_mappings}} AS [[made]]
				WHERE [[made]].[[job_id]]=[[source]].[[job_id]] AND [[made]].[[source_id]]=[[source]].[[source_id]] AND [[made]].[[kind]] IN ('page','row'))
		ORDER BY [[source]].[[sequence]] LIMIT {:limit}
	`).Bind(params()).All(&fresh); err != nil || len(fresh) == 0 {
		return nil, nil, err
	}
	for _, page := range gone {
		marks := []string{}
		if err := app.DB().NewQuery(`
			SELECT [[given]].[[place]] FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
			JOIN {{leafen_notion_migration_ledger}} AS [[given]] ON [[given]].[[migration_id]]=[[ledger]].[[migration_id]]
				AND [[given]].[[source_id]]=[[ledger]].[[source_id]] AND [[given]].[[kind]]={:given} AND [[given]].[[place]]!=''
			WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[page_id]]={:pageId} AND [[ledger]].[[kind]]='block'
			ORDER BY [[ledger]].[[source_id]]
		`).Bind(dbx.Params{"migrationId": migrationID, "pageId": page.NativeID, "given": notionMigrationLedgerBlockSource}).Column(&marks); err != nil {
			return nil, nil, err
		}
		for _, encoded := range marks {
			mark := notionMigrationBlockMark{}
			if json.Unmarshal([]byte(encoded), &mark) == nil {
				page.add(mark)
			}
		}
	}
	for _, page := range fresh {
		blocks, err := loadNotionMigrationFollowNow(app, jobID, page.Kind+":"+page.SourceID)
		if err != nil {
			return nil, nil, err
		}
		for _, held := range blocks {
			for _, block := range held {
				page.add(block.mark)
			}
		}
	}
	return gone, fresh, nil
}

func keepNotionMigrationPagesRenamed(app core.App, migrationID string, renamed map[string]string) error {
	if len(renamed) == 0 {
		return nil
	}
	encoded, err := json.Marshal(renamed)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_migration_ledger}}
			([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[page_id]],[[state]],[[place]])
		SELECT [[page]].[[migration_id]], [[page]].[[workspace_id]], [[page]].[[source_id]], {:renamed}, [[page]].[[native_id]], '', [[pair]].[[value]], ''
		FROM json_each({:pairs}) AS [[pair]]
		CROSS JOIN {{leafen_notion_migration_ledger}} AS [[page]] ON [[page]].[[migration_id]]={:migrationId}
			AND [[page]].[[source_id]]=[[pair]].[[key]] AND [[page]].[[kind]] IN ('page','row')
		WHERE TRUE
		ON CONFLICT ([[migration_id]],[[source_id]],[[kind]]) DO UPDATE SET [[native_id]]=excluded.[[native_id]], [[state]]=excluded.[[state]]
	`).Bind(dbx.Params{"pairs": string(encoded), "migrationId": migrationID, "renamed": notionMigrationLedgerPageRenamed}).Execute()
	return err
}

// notionMigrationRenamedPages are the pairs that both stand in Leafen while
// the source gives the new one alone: the first of them, how many there are,
// and how many of those have one name and stand in two places. A pair with a
// page its reader can't open is left out, and a folder they can't isn't named.
type notionMigrationRenamedPages struct {
	Pages      []notionMigrationRenamedPage
	All, Moved int
	// Which of them moved, by the old page.
	Elsewhere map[string]bool
	// The folder each named one is in, by its page.
	Folders map[string]string
}

func loadNotionMigrationRenamedPages(app core.App, readerID, jobID, migrationID string) (notionMigrationRenamedPages, error) {
	pairs := []struct {
		PageID      string `db:"page_id"`
		Title       string `db:"title"`
		FolderID    string `db:"folder_id"`
		Folder      string `db:"folder"`
		NewPageID   string `db:"new_page_id"`
		NewTitle    string `db:"new_title"`
		NewFolderID string `db:"new_folder_id"`
		NewFolder   string `db:"new_folder"`
		All         int    `db:"found"`
		Moved       int    `db:"moved"`
	}{}
	renamed := notionMigrationRenamedPages{Elsewhere: map[string]bool{}, Folders: map[string]string{}}
	err := app.DB().NewQuery(`
		SELECT [[old]].[[id]] AS [[page_id]], [[old]].[[title]],
			COALESCE([[above]].[[id]], '') AS [[folder_id]], COALESCE([[above]].[[title]], '') AS [[folder]],
			[[new]].[[id]] AS [[new_page_id]], [[new]].[[title]] AS [[new_title]],
			COALESCE([[new_above]].[[id]], '') AS [[new_folder_id]], COALESCE([[new_above]].[[title]], '') AS [[new_folder]],
			COUNT(*) OVER () AS [[found]], SUM([[old]].[[title]]=[[new]].[[title]]) OVER () AS [[moved]]
		FROM {{leafen_notion_migration_ledger}} AS [[pair]]
		JOIN {{leafen_pages}} AS [[old]] ON [[old]].[[id]]=[[pair]].[[native_id]] AND [[old]].[[in_trash]]=0
		JOIN {{leafen_notion_import_mappings}} AS [[made]] ON [[made]].[[job_id]]={:jobId} AND [[made]].[[source_id]]=[[pair]].[[state]]
			AND [[made]].[[kind]] IN ('page','row')
		JOIN {{leafen_pages}} AS [[new]] ON [[new]].[[id]]=[[made]].[[native_id]] AND [[new]].[[in_trash]]=0
		LEFT JOIN {{leafen_pages}} AS [[above]] ON [[above]].[[id]]=[[old]].[[parent_id]]
		LEFT JOIN {{leafen_pages}} AS [[new_above]] ON [[new_above]].[[id]]=[[new]].[[parent_id]]
		WHERE [[pair]].[[migration_id]]={:migrationId} AND [[pair]].[[kind]]={:renamed}
			AND EXISTS(SELECT 1 FROM {{leafen_notion_import_sources}} AS [[source]]
				WHERE [[source]].[[job_id]]={:jobId} AND [[source]].[[source_id]]=[[pair]].[[state]])
			AND NOT EXISTS(SELECT 1 FROM {{leafen_notion_import_sources}} AS [[source]]
				WHERE [[source]].[[job_id]]={:jobId} AND [[source]].[[source_id]]=[[pair]].[[source_id]])
		ORDER BY [[new]].[[created]], [[new]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"jobId": jobID, "migrationId": migrationID, "renamed": notionMigrationLedgerPageRenamed, "limit": notionMigrationTouchesKept,
	}).All(&pairs)
	if err != nil || len(pairs) == 0 {
		return renamed, err
	}
	named, names := []string{}, map[string]*string{}
	for _, pair := range pairs {
		for id, title := range map[string]string{
			pair.PageID: pair.Title, pair.NewPageID: pair.NewTitle, pair.FolderID: pair.Folder, pair.NewFolderID: pair.NewFolder,
		} {
			if id != "" && names[id] == nil {
				named, names[id] = append(named, id), &title
			}
		}
	}
	slices.Sort(named)
	// A name in one of them that its reader can't open is not said: the
	// report keeps them as words.
	pageTitlesAsRead(app, readerID, names, false)
	folder := func(id string) string {
		if id == "" {
			return ""
		}
		return *names[id]
	}
	renamed.All, renamed.Moved = pairs[0].All, pairs[0].Moved
	for _, pair := range pairs {
		page := notionMigrationRenamedPage{PageID: pair.PageID, Title: *names[pair.PageID], NewPageID: pair.NewPageID, NewTitle: *names[pair.NewPageID]}
		if pair.Title == pair.NewTitle {
			// Moved, both go by the one name.
			page.NewTitle, page.Folder, page.NewFolder = page.Title, folder(pair.FolderID), folder(pair.NewFolderID)
			renamed.Elsewhere[pair.PageID] = true
			renamed.Folders[pair.PageID], renamed.Folders[pair.NewPageID] = pair.FolderID, pair.NewFolderID
		}
		renamed.Pages = append(renamed.Pages, page)
	}
	return renamed, nil
}

var notionMigrationRenamedText = map[string]map[string]string{
	accountLanguageKo: {
		"renamed": "이름이 바뀐 듯한 글 %d개", "renamedOne": "이름이 바뀐 듯한 글: %s",
		"moved": "다른 곳으로 옮긴 듯한 글 %d개", "movedOne": "다른 곳으로 옮긴 듯한 글: %s",
		"both": "%s — 둘 다 두었습니다. 앞의 글에 적은 것이 있으면 뒤의 글로 옮기고 휴지통에 넣으세요.",
	},
	accountLanguageEn: {
		"renamed": "Notes that look renamed: %d", "renamedOne": "A note that looks renamed: %s",
		"moved": "Notes that look moved: %d", "movedOne": "A note that looks moved: %s",
		"both": "%s — both are here. If you added something to the first, take it to the second and move the first to the trash.",
	},
}

// groups are the report's lines of the pairs: those renamed, then those moved.
func (renamed notionMigrationRenamedPages) groups(language string) []notionMigrationReportGroup {
	words := notionMigrationRenamedText[language]
	if words == nil {
		words = notionMigrationRenamedText[accountLanguageEn]
	}
	groups, both := []notionMigrationReportGroup{}, func(say string) string { return strings.Replace(words["both"], "%s", say, 1) }
	for _, kind := range []struct {
		key   string
		moved bool
		count int
	}{{"renamed", false, renamed.All - renamed.Moved}, {"moved", true, renamed.Moved}} {
		if kind.count == 0 {
			continue
		}
		group := notionMigrationReportGroup{Key: "pages-" + kind.key, Say: both(countwords.Sprintf(words[kind.key], kind.count)), Total: kind.count, Count: kind.count}
		for _, page := range renamed.Pages {
			if kind.moved == renamed.Elsewhere[page.PageID] {
				group.Items = append(group.Items, notionMigrationRenamedMention(page.PageID, page.Folder)+" → "+notionMigrationRenamedMention(page.NewPageID, page.NewFolder))
			}
		}
		if kind.count == 1 && len(group.Items) == 1 {
			group.One = both(strings.Replace(words[kind.key+"One"], "%s", group.Items[0], 1))
		}
		groups = append(groups, group)
	}
	return groups
}

func notionMigrationRenamedMention(pageID, folder string) string {
	mention := fmt.Sprintf(`<mention-page url="%s"/>`, pageID)
	if folder = notionMigrationReportWords(strings.TrimSpace(folder)); folder != "" {
		return mention + " (" + folder + ")"
	}
	return mention
}
