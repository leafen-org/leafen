package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A synced block's copy whose original is on a page the connection isn't on
// comes as any other: it names its original by its ID, and says only that it
// holds no blocks, as one of an empty original does (seen 2026-12-27). So
// once a move has staged all it takes, each copy of an original it has
// nothing of is asked for what it shows: one Notion says isn't there is
// reported so, one of an original the move leaves out as that, each with a
// line in its place (notion_import_not_given.go), and one of an original
// with nothing in it stays as it was staged.
//
// The copy itself isn't made, so once its original comes a run again makes
// it where the line stands.

const (
	// notionImportCopyWindow is how many copies a turn looks at, and
	// notionImportCopyAsks how many originals it asks Notion for.
	notionImportCopyWindow = 200
	notionImportCopyAsks   = 20
)

// notionImportCopySweep is where the job's look at its copies is.
type notionImportCopySweep struct {
	CopyCursor int64 `json:"copyCursor,omitzero"`
	CopySwept  bool  `json:"copySwept,omitzero"`
}

// sweepNotionImportCopies looks at a window of the copies the job staged.
func (r *durableJobRunner) sweepNotionImportCopies(
	ctx context.Context, job storedJob, payload notionImportJobPayload, client notionProviderClient,
) error {
	// What another tool's bundle holds is all there is of it.
	if payload.MigrationID != "" && moveSourceTool(r.app, payload.MigrationID) != "" {
		payload.CopySwept = true
		return r.commitNotionDiscovery(job, payload, nil)
	}
	copies := []storedNotionSource{}
	if err := r.app.DB().NewQuery(`
		SELECT [[sequence]], [[source_id]], [[kind]], [[parent_source_id]], [[parent_kind]], [[position]], [[title]], [[text]]
		FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[sequence]]>{:cursor} AND [[kind]]='block' AND [[blueprint]]=0 AND instr([[text]], {:pending})>0
		ORDER BY [[sequence]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"jobId": job.ID, "cursor": payload.CopyCursor, "limit": notionImportCopyWindow,
		"pending": `"syncedBlockId":"` + notionImportPendingBlockPrefix,
	}).All(&copies); err != nil {
		return err
	}
	payload.CopySwept = len(copies) < notionImportCopyWindow
	resolver := &notionImportReferenceResolver{app: r.app, jobID: job.ID, resolved: map[string]string{}}
	answers, sources, takeovers := map[string]string{}, []stagedNotionSource{}, []*notionImportSourceTakeover{}
	for _, held := range copies {
		plan, err := decodeNotionParagraphSourceText(held.Text)
		if err != nil {
			payload.CopyCursor = held.Sequence
			continue
		}
		pending, _ := plan.Content["syncedBlockId"].(string)
		original := strings.TrimPrefix(pending, notionImportPendingBlockPrefix)
		reason, asked := answers[original]
		if !asked {
			comes, err := notionImportCopyOriginalComes(r.app, resolver, job.ID, original)
			if err != nil {
				return err
			}
			if !comes {
				if len(answers) >= notionImportCopyAsks {
					payload.CopySwept = false
					break
				}
				if reason, err = notionImportCopyAnswer(ctx, client, held.SourceID); err != nil {
					return err
				}
			}
			answers[original] = reason
		}
		payload.CopyCursor = held.Sequence
		if reason == "" {
			continue
		}
		left, err := leaveNotionMigrationCopy(r.app, job.ID, payload.MigrationID, held.SourceID)
		if err != nil {
			return err
		}
		if !left {
			continue
		}
		sources = append(sources, notionImportNotGivenPlace(held.ParentSourceID, held.ParentKind, held.Position, held.SourceID, reason))
		takeovers = append(takeovers, &notionImportSourceTakeover{sourceID: held.SourceID, source: stagedNotionSource{
			SourceID: held.SourceID + "#" + reason, Kind: "issue", ParentSourceID: held.ParentSourceID, ParentKind: held.ParentKind,
			Position: held.Position, Title: graphBlockTypeSyncedBlock, Text: reason,
		}})
	}
	return r.commitNotionDiscoveryTakingOver(job, payload, sources, nil, takeovers...)
}

// notionImportCopyOriginalComes reports whether the move has a copy's
// original: staged now, or made by an earlier run.
func notionImportCopyOriginalComes(
	app core.App, resolver *notionImportReferenceResolver, jobID, original string,
) (bool, error) {
	if source, found, err := notionImportStagedSource(app, jobID, original); err != nil || found && source.Kind != "issue" {
		return err == nil, err
	}
	if native, err := resolver.lookup(original, "block"); err != nil || native != "" {
		return err == nil, err
	}
	page, err := notionImportSyncedPageOriginal(resolver, original)
	return page != "", err
}

// notionImportCopyAnswer asks Notion for what a copy shows and says why the
// move has nothing of it, "" when there is nothing in it.
func notionImportCopyAnswer(ctx context.Context, client notionProviderClient, copyID string) (string, error) {
	children, err := client.children(ctx, copyID, "")
	switch {
	case notionProviderMissing(err):
		return notionImportIssueSyncedNotGiven, nil
	case notionProviderRefused(err):
		return notionImportIssueSyncedUnresolved, nil
	case err != nil:
		return "", err
	case len(children.Results) == 0:
		return "", nil
	}
	return notionImportIssueSyncedUnresolved, nil
}

// leaveNotionMigrationCopy takes a copy an earlier run left out of the
// migration's ledger, for a run after to make it once its original comes,
// and reports whether its place is free: a copy still standing in Leafen, as
// an earlier run or a person left it, keeps it.
func leaveNotionMigrationCopy(app core.App, jobID, migrationID, copyID string) (bool, error) {
	if migrationID == "" {
		return true, nil
	}
	var standing bool
	if err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
			JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]]=[[ledger]].[[native_id]]
			WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[source_id]]={:sourceId} AND [[ledger]].[[kind]]='block')
	`).Bind(dbx.Params{"migrationId": migrationID, "sourceId": copyID}).Row(&standing); err != nil || standing {
		return false, err
	}
	return true, forgetNotionMigrationBlocks(app, jobID, migrationID, []string{copyID})
}
