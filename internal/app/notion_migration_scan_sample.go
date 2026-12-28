package app

import (
	"context"
	"slices"
)

// The scan reads no row's body (
// bodies are counted, not read out), yet a run reads every row's body block
// by block, and in a real move that was most of the time (2026-11-16: the
// scan took about 200 requests and the run read Notion for 35 minutes). So
// for each database's sample rows the scan lists the top of the body once:
// how many blocks it starts with and how many of them hold more, each a
// request of its own for the run. The run's time is reckoned from that
// sample (notion_migration_estimate.go). The top alone says nothing of what
// its blocks that hold more hold, which a run makes and asks for comments
// too (2026-11-20: a move reckoned 402 blocks to ask and asked 761, and its
// time left went from 2 minutes to 16 as the blocks began): so under each
// database's first sample row the scan lists what the first few of those
// hold, once (notionMigrationSampleInnerLists). Which blocks hold more is
// the run's own rule (notionImportReadsChildren); a row whose top has a plain
// heading Notion calls childless costs the run a read of the row's Markdown,
// and its plain headings a read each when that Markdown shows a heading
// holding blocks (notion_import_heading_children.go): the sample reads that
// Markdown too and counts both.
//
// Each sample row counts for the rows of its database it stands for, so the
// sample's blocks a row are the rows' own, however the rows lie among the
// databases. Counted a row each, a database of three rows full of examples
// weighed as much as one of two hundred short ones: a template's 620 rows
// were reckoned at 30 blocks a row and held 17 (23,354 blocks said, 12,034
// moved), and a move whose 200-row database held 50 blocks a row beside four
// small ones was reckoned at 3,280 blocks and asked 10,083 (2026-12-22). A
// database's samples are read once its rows are listed and their number is
// known (queueNotionMigrationRowSamples).

// notionMigrationRowSample is what a sampled row's body showed: the row, the
// blocks at its top (a page Notion gives at a time) and the requests beyond
// the first that reading all of it takes at least — each as many times as
// the rows the sample row stands for —; and of its blocks that hold more,
// those listed, the blocks they hold and how many of those hold more again.
type notionMigrationRowSample struct {
	rows, blocks, nested, markdown  int
	inner, innerBlocks, innerNested int
}

// notionMigrationSampleInnerLists is how many blocks holding more the scan
// lists under a database's first sample row, each a request.
const notionMigrationSampleInnerLists = 2

// count adds a step's sample to the scan's counts.
func (sample notionMigrationRowSample) count(counts *notionMigrationCounts) {
	counts.SampledRows += sample.rows
	counts.SampledRowBlocks += sample.blocks
	counts.SampledRowNested += sample.nested
	counts.SampledRowMarkdown += sample.markdown
	counts.SampledInnerLists += sample.inner
	counts.SampledInnerBlocks += sample.innerBlocks
	counts.SampledInnerNested += sample.innerNested
}

// scanNotionMigrationItem reads one queued item of the scan.
func scanNotionMigrationItem(
	ctx context.Context, client notionProviderClient, store notionMigrationScanStore, change *notionMigrationScanChange,
	item notionMigrationScanItem,
) error {
	// A root that comes with another is read with it (notion_import_roots.go).
	if passed, err := scanNotionMigrationRoot(ctx, client, store, change, item); err != nil || passed {
		return err
	}
	switch item.Kind {
	case "comments":
		return scanNotionMigrationComments(ctx, client, change, item)
	case "page":
		return scanNotionMigrationPage(ctx, client, store, change, item)
	case "blocks":
		return scanNotionMigrationBlocks(ctx, client, store, change, item)
	case "notgiven":
		return scanNotionMigrationNotGiven(ctx, client, store, change, item)
	case "database":
		return scanNotionMigrationDatabase(ctx, client, store, change, item)
	case "rows":
		return scanNotionMigrationRows(ctx, client, store, change, item)
	case "rowbody":
		return scanNotionMigrationRowBody(ctx, client, store, change, item)
	case "rowinner":
		return scanNotionMigrationRowInner(ctx, client, store, change, item)
	case "views":
		return scanNotionMigrationViews(ctx, client, store, change, item)
	case "source":
		return scanNotionMigrationSource(ctx, client, store, change, item)
	case "search":
		return scanNotionMigrationSearch(ctx, client, store, change, item)
	case "person":
		return scanNotionMigrationPerson(ctx, client, store, change, item)
	}
	return nil
}

// scanNotionMigrationRowBody lists the top of a sample row's body. A body
// Notion won't give is passed by: the row itself was read.
func scanNotionMigrationRowBody(
	ctx context.Context, client notionProviderClient, store notionMigrationScanStore, change *notionMigrationScanChange,
	item notionMigrationScanItem,
) error {
	listed, err := client.children(ctx, item.ID, "")
	if notionProviderRefused(err) {
		return nil
	}
	if err != nil {
		return err
	}
	blocks, err := notionProviderPageResults(listed)
	if err != nil {
		return err
	}
	weight := max(1, item.Weight)
	change.sample.rows += weight
	markdown := change.sample.markdown
	held, err := notionMigrationSampleHeadings(ctx, client, store.migrationID, change, item.ID, blocks, true)
	if err != nil {
		return err
	}
	// The run reads the Markdown of every row with blocks, for what the list
	// left out of it (notion_import_not_given_search.go), once with this.
	if len(blocks) > 0 && !store.bundle {
		change.sample.markdown = markdown + 1
	}
	change.sample.markdown += (change.sample.markdown - markdown) * (weight - 1)
	for _, block := range blocks {
		change.sample.blocks += weight
		if notionImportReadsChildren(block) || held && notionProviderPlainHeadingNamedEmpty(block) {
			change.sample.nested += weight
			// What the first few hold, under a database's first sample row.
			if queued := len(change.queue); item.Depth == 1 && queued < notionMigrationSampleInnerLists {
				change.queue = append(change.queue, notionMigrationScanItem{Kind: "rowinner", ID: block.ID, PageID: item.ID})
			}
		}
	}
	// More than a page of blocks: at least a page more of them.
	if listed.HasMore {
		change.sample.blocks += notionImportProviderPageItems * weight
		change.sample.nested += weight
	}
	return nil
}

// queueNotionMigrationRowSamples queues, once a database's rows are listed
// through one way to them (item), the bodies of the rows it took for its
// sample, each standing for its share of the rows it listed.
func queueNotionMigrationRowSamples(change *notionMigrationScanChange, entry notionMigrationDatabase, item notionMigrationScanItem) {
	if len(item.Sampled) == 0 {
		return
	}
	weight := (item.Listed + len(item.Sampled) - 1) / len(item.Sampled)
	for _, id := range item.Sampled {
		depth := slices.IndexFunc(entry.SampleRows, func(sample notionMigrationSampleRow) bool { return sample.ID == id }) + 1
		change.queue = append(change.queue, notionMigrationScanItem{Kind: "rowbody", ID: id, Depth: depth, Weight: weight})
	}
}

// scanNotionMigrationRowInner lists what a sample row's block that holds
// more holds: its first page of blocks, and how many of those hold more.
func scanNotionMigrationRowInner(
	ctx context.Context, client notionProviderClient, store notionMigrationScanStore, change *notionMigrationScanChange,
	item notionMigrationScanItem,
) error {
	listed, err := client.children(ctx, item.ID, "")
	if notionProviderRefused(err) {
		return nil
	}
	if err != nil {
		return err
	}
	blocks, err := notionProviderPageResults(listed)
	if err != nil {
		return err
	}
	change.sample.inner++
	markdown := change.sample.markdown
	held, err := notionMigrationSampleHeadings(ctx, client, store.migrationID, change, item.PageID, blocks, false)
	if err != nil {
		return err
	}
	if !store.bundle {
		change.sample.markdown = markdown // the row's body counted it
	}
	for _, block := range blocks {
		change.sample.innerBlocks++
		if notionImportReadsChildren(block) || held && notionProviderPlainHeadingNamedEmpty(block) {
			change.sample.innerNested++
		}
	}
	if listed.HasMore {
		change.sample.innerBlocks += notionImportProviderPageItems
	}
	return nil
}

// notionMigrationSampleOf is a row's values as short text, for the agent and
// the person to see what each property holds.
func notionMigrationSampleOf(row notionProviderObject) notionMigrationSampleRow {
	sample := notionMigrationSampleRow{ID: row.ID, Values: map[string]string{}}
	for key, property := range row.Properties {
		sample.Values[key] = notionMigrationValueText(property)
	}
	return sample
}
