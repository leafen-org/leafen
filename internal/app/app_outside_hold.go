package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// appHold holds one change of an app's to where the app may go, and keeps what
// was kept in of it to tell.
type appHold struct {
	ctx                 context.Context
	app                 core.App
	caller              appOutside
	workspaceID, pageID string
	// had is what the page has read, run or sent outside as it stands, its
	// blocks and settings and then its text's links, each read once asked for.
	had               []appOutsideNeed
	hadRead, textRead bool
	asked             map[appOutsideNeed]string
	asItWas           []appOutsideNeed // of those kept in, what a block of the page's shows still
	kept              appKept
}

// newAppHold holds what the app a call writes for puts in a page, false for a
// person's or another key's call; pageID is "" for a page made by it.
func newAppHold(ctx context.Context, app core.App, workspaceID, pageID string) (*appHold, bool) {
	caller, calls := appCalling(ctx)
	return &appHold{ctx: ctx, app: app, caller: caller, workspaceID: workspaceID, pageID: pageID, asked: map[appOutsideNeed]string{}}, calls
}

// keep is what of these needs may not go outside, each with why: those the
// page hasn't already, and of the files those that run what they hold.
func (hold *appHold) keep(needs []appOutsideNeed) (appKept, error) {
	if len(needs) == 0 {
		return appKept{}, nil
	}
	needs, err := hold.pastPage(needs)
	if err != nil {
		return appKept{}, err
	}
	return hold.keepBut(needs)
}

// keepBut is keep of needs held to what is read of the page or the comment so
// far alone.
func (hold *appHold) keepBut(needs []appOutsideNeed) (appKept, error) {
	needs = slices.DeleteFunc(slices.Clone(needs), func(need appOutsideNeed) bool { return slices.Contains(hold.had, need) })
	needs, err := filesThatRun(hold.app, hold.workspaceID, needs)
	if err != nil {
		return appKept{}, err
	}
	kept := appKept{}
	for _, need := range needs {
		why, known := hold.asked[need]
		if !known {
			if why, err = hold.caller.no(hold.ctx, hold.app, need); err != nil {
				return appKept{}, err
			}
			hold.asked[need] = why
			if why != "" {
				hold.kept.add(need, why)
			}
		}
		if why != "" {
			kept.add(need, why)
		}
	}
	return kept, nil
}

// pastPage are those of the needs the page hasn't already.
func (hold *appHold) pastPage(needs []appOutsideNeed) ([]appOutsideNeed, error) {
	past := func() []appOutsideNeed {
		return slices.DeleteFunc(slices.Clone(needs), func(need appOutsideNeed) bool { return slices.Contains(hold.had, need) })
	}
	if hold.pageID == "" {
		return needs, nil
	}
	if !hold.hadRead {
		had, err := pageReads(hold.ctx, hold.app, hold.pageID)
		if err != nil {
			return nil, err
		}
		hold.had, hold.hadRead = append(hold.had, had...), true
	}
	needs = past()
	if hold.textRead || !slices.ContainsFunc(needs, func(need appOutsideNeed) bool { return need.address != "" && need.sends == "" }) {
		return needs, nil
	}
	had, err := pageTextReads(hold.ctx, hold.app, hold.pageID)
	if err != nil {
		return nil, err
	}
	hold.had, hold.textRead = append(hold.had, had...), true
	return past(), nil
}

// filesThatRun leaves of the needs that name a file those of HTML: any other
// file an embed shows runs nothing, and one that isn't there is refused as any
// other's is.
func filesThatRun(app core.App, workspaceID string, needs []appOutsideNeed) ([]appOutsideNeed, error) {
	files := []string{}
	for _, need := range needs {
		if need.file != "" {
			files = append(files, need.file)
		}
	}
	if len(files) == 0 {
		return needs, nil
	}
	records, err := availableGraphFileRecords(app, workspaceID, files)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(needs, func(need appOutsideNeed) bool {
		file, known := records[need.file]
		return need.file != "" && (!known || !strings.Contains(strings.ToLower(file.ContentType), "html"))
	}), nil
}

// pageReads is what a page has read, run or sent outside as it stands, by the
// reading of what is written there (needsOutside), each part with its kind: an
// address among its words, in a link or in a value of the kind URL is read by
// no one, so a picture at that address would be the first to have it read.
func pageReads(ctx context.Context, app core.App, pageID string) ([]appOutsideNeed, error) {
	had := []appOutsideNeed{}
	stored := []struct {
		As    string `db:"as"`
		Kind  string `db:"kind"`
		Part  string `db:"part"`
		Spans string `db:"spans"`
	}{}
	err := app.DB().NewQuery(`SELECT 'content' AS [[as]], [[type]] AS [[kind]], [[content]] AS [[part]], '' AS [[spans]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:page}
		UNION ALL SELECT 'value', [[type]], [[value]], [[spans]] FROM {{leafen_database_row_values}}
			WHERE [[page_id]] = {:page} AND ([[type]] = {:files} OR [[spans]] LIKE '%Url%')
		UNION ALL SELECT 'config', [[type]], [[config]], '' FROM {{leafen_database_properties}} WHERE [[page_id]] = {:page}
		UNION ALL SELECT 'config', '', [[config]], '' FROM {{leafen_database_views}} WHERE [[page_id]] = {:page}
		UNION ALL SELECT 'look', '', json_array(CASE [[icon_type]] WHEN 'image' THEN [[icon]] END, [[cover]]), '' FROM {{leafen_data_sources}} WHERE [[page_id]] = {:page}
		UNION ALL SELECT 'look', '', json_array(CASE [[icon_type]] WHEN 'image' THEN [[icon]] END, [[cover]]), '' FROM {{leafen_pages}} WHERE [[id]] = {:page}`).
		Bind(dbx.Params{"page": pageID, "files": graphValueTypeFiles}).WithContext(ctx).All(&stored)
	if err != nil {
		return nil, err
	}
	for _, each := range stored {
		part, spans := any(nil), any(nil)
		if json.Unmarshal([]byte(each.Part), &part) != nil {
			continue
		}
		if each.Spans != "" && json.Unmarshal([]byte(each.Spans), &spans) != nil {
			continue
		}
		needsOutside(&had, "", map[string]any{"type": each.Kind, each.As: part, "spans": spans})
	}
	return had, nil
}

// pageTextReads is what a page's text has read outside: its links' own icons
// and pictures, by the text of its open room or else its stored one.
func pageTextReads(ctx context.Context, app core.App, pageID string) ([]appOutsideNeed, error) {
	had := []appOutsideNeed{}
	doc, err := loadRowPageTextDocument(app, pageID)
	if err != nil || doc == nil {
		return had, err
	}
	blocks := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:page}`).
		Bind(dbx.Params{"page": pageID}).WithContext(ctx).Column(&blocks); err != nil {
		return nil, err
	}
	for _, block := range blocks {
		for _, span := range graphTextSpansFromYText(doc.GetText(ygoBlockTextRootPrefix + block)) {
			needsOutside(&had, "iconUrl", span.IconURL)
			needsOutside(&had, "imageUrl", span.ImageURL)
		}
	}
	return had, nil
}

// holdAppGraphOutside keeps out of an app's change of a page what would go
// outside where the app may not, and writes the rest: a picture, an embed or a
// bookmark becomes a line with a link to its address, and an HTML file a file
// to open (withoutOutside), the answer naming each (sayLeftOut). A change of
// nothing else is refused, with why, as one whose button sends outside is:
// without that step it would be another button.
func holdAppGraphOutside(ctx context.Context, app core.App, workspaceID, pageID string, input graphMutationInput) (graphMutationInput, error) {
	hold, calls := newAppHold(ctx, app, workspaceID, pageID)
	if !calls {
		return input, nil
	}
	needs, err := needsOf(input.Operations, input.TextUpdates)
	if err != nil {
		return input, err
	}
	if len(needs) > appNeedsMost {
		return input, refusedFor(http.StatusBadRequest, errorCodeInvalidInput, "Name at most 200 addresses outside in one change.")
	}
	kept, err := hold.keep(needs)
	if err != nil || len(kept.needs) == 0 {
		return input, err
	}
	left, whole, err := hold.withoutOutside(input, kept)
	if err != nil {
		return input, err
	}
	if !whole {
		return input, kept.refusal()
	}
	hold.sayLeftOut()
	return left, nil
}

// appNeedsMost is how many addresses of one change are asked about.
const appNeedsMost = 200

// holdAppLookOutside is holdAppGraphOutside of a page's icon or cover, stored
// being the one it has.
func holdAppLookOutside(app core.App, value, stored string) error {
	hold, calls := newAppHold(transactionCall(app), app, "", "")
	address := coverAddress(value)
	if !calls || address == "" || value == stored {
		return nil
	}
	kept, err := hold.keep([]appOutsideNeed{{address: address}})
	if err != nil {
		return err
	}
	return kept.refusal()
}

// refuseAppWords refuses the page's text an app sends as its editor
// keeps it (graphMutationInput's Words) where a link in it has a picture.
func refuseAppWords(ctx context.Context, words ...[]byte) error {
	if _, calls := appCalling(ctx); !calls {
		return nil
	}
	for _, each := range words {
		if bytes.Contains(each, []byte("iconUrl")) || bytes.Contains(each, []byte("imageUrl")) {
			return refusedFor(http.StatusForbidden, errorCodeUserKeyClosed,
				"An app writes a page's text as textUpdates where a link in it has an icon or a picture.")
		}
	}
	return nil
}
