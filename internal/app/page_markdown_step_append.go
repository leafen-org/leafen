package app

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A step of a page the server writes in steps (page_markdown_steps.go),
// after the first, goes on the page as blocks added after the ones the step
// before wrote — a table's rows in its table, a box's lines in its box — and
// not as the page's whole Markdown read again and written again: read and
// sent whole at every step, a page past what one change reads (some 20,000
// blocks) or takes (4 MB of Markdown) was refused at its next step, and an
// import log of some 15,000 files ended in the middle of its table, its box
// counting all of them. So a step is planned alone, as Markdown on an empty
// page: the blocks the step before left open opened again — a box or a
// toggle with a line of text of its own and a summary for a toggle's, so
// that the step's first line stays a block of its own — then its lines, then
// what closes the blocks open after them. The blocks opened again stand for
// the page's own: the last block at the top of the page, its last block
// within, and so on, when each is the kind opened again. Each block the step
// puts first in one of them follows that block's last, and a block it puts
// first on the page follows the page's last. A page that doesn't end with
// those blocks — someone changed it in between — takes the step as its
// Markdown reads (pageMarkdownStep.next).

// pageMarkdownStepHeld is the text of a block opened again, which the step
// leaves out with the block.
const pageMarkdownStepHeld = "x"

// pageMarkdownStepTypes are the kinds of the blocks a step's tags open.
var pageMarkdownStepTypes = map[string]string{
	"callout": graphBlockTypeCallout, "toggle": graphBlockTypeToggle, "details": graphBlockTypeToggle,
	"table": graphBlockTypeTable, "tr": graphBlockTypeTableRow,
	"columns": graphBlockTypeColumnList, "column": graphBlockTypeColumn,
}

// errPageMarkdownStepElsewhere is a page that doesn't end with the blocks
// the step before left open.
var errPageMarkdownStepElsewhere = errors.New("the page doesn't end with the blocks its step before left open")

// alone is step's Markdown written on an empty page, the blocks before left
// open opened again first.
func (step pageMarkdownStep) alone(before pageMarkdownStep) string {
	var piece strings.Builder
	for _, line := range before.opening {
		piece.WriteString(line + "\n")
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		switch pageMarkdownStepTag(line) {
		case "callout", "toggle":
			piece.WriteString(indent + "\t" + pageMarkdownStepHeld + "\n\n")
		case "details":
			piece.WriteString(indent + "<summary>" + pageMarkdownStepHeld + "</summary>\n")
		}
	}
	piece.WriteString(step.added + step.closing)
	return piece.String()
}

func pageMarkdownStepTag(line string) string {
	if found := pageMarkdownStepOpen.FindStringSubmatch(strings.TrimSpace(line)); found != nil {
		return found[1]
	}
	return ""
}

// pageMarkdownStepOpened is the blocks of plan that the tags of opening
// open again, the outermost first — the first block at the top, the first
// block within it, and so on, each of its tag's kind; false when one isn't —
// and the line of text a box or a toggle was opened again with, where it
// reads as a block of its own and not as the box's text.
func pageMarkdownStepOpened(plan notionMarkdownPlan, opening []string) ([]string, map[string]bool, bool) {
	texts := map[string]string{}
	for _, update := range plan.TextUpdates {
		for _, span := range update.Spans {
			texts[update.BlockID] += span.Text
		}
	}
	firstIn := func(parent string, skipped map[string]bool) *graphBlock {
		for _, operation := range plan.Operations {
			if operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil &&
				optionalText(operation.Block.ParentID) == parent && !skipped[operation.Block.ID] {
				return operation.Block
			}
		}
		return nil
	}
	opened, held, parent := make([]string, 0, len(opening)), map[string]bool{}, ""
	for _, line := range opening {
		block := firstIn(parent, held)
		if block == nil || block.Type != pageMarkdownStepTypes[pageMarkdownStepTag(line)] {
			return nil, nil, false
		}
		opened, parent = append(opened, block.ID), block.ID
		if tag := pageMarkdownStepTag(line); tag == "callout" || tag == "toggle" {
			if first := firstIn(parent, held); first != nil && first.Type == graphBlockTypeParagraph && texts[first.ID] == pageMarkdownStepHeld {
				held[first.ID] = true
			}
		}
	}
	return opened, held, true
}

// appendPageMarkdownStep writes step on the page request names as blocks
// added after the ones before wrote; false, nothing written, when step
// can't be planned so or the page doesn't end with the blocks before left
// open, for the step to be written as the page's Markdown reads.
func (p *pocketBaseYgoPersistence) appendPageMarkdownStep(
	ctx context.Context, app core.App, request pageMarkdownReplacement, step, before pageMarkdownStep,
) (bool, error) {
	if request.Version2 || request.Reader.APIForm || request.SyncedOriginal != nil {
		return false, nil
	}
	empty := request.readBefore(app, notionPageMarkdownProjection{})
	plan, err := notionMarkdownReplacementPlan(step.alone(before), &empty, false)
	if err != nil || len(plan.FullPageDatabases) > 0 || len(plan.Renames) > 0 {
		return false, nil
	}
	opened, placeholders, ok := pageMarkdownStepOpened(plan, before.opening)
	if !ok {
		return false, nil
	}
	leave, err := takePageMarkdownTurn(ctx, app, request)
	if err != nil {
		return false, err
	}
	defer leave()
	// The blocks first in their parents as planned, which placing them after
	// the page's own changes: each try of the change starts from these.
	planned := maps.Clone(plan.StartBlockIDs)
	hooks := contentGraphMutationHooks{
		// As a page's Markdown write takes its blocks (replacePageMarkdownAsRead).
		PersonChange: true, ExplicitStartBlockIDs: plan.StartBlockIDs,
		ReplaceExistingText: true, KeepSuggestedText: true, TextPieces: plan.TextPieces,
		SearchFromNamedBlocks: true, StepsKeepGraph: true, RowsPassFence: true,
		Authorize: request.Authorize,
		PrepareInput: func(txApp core.App, current pageAuthorization, doc *crdt.Doc, input graphMutationInput) (graphMutationInput, error) {
			// A step written before is answered as written, whatever the page ends with now.
			if request.RequestHash != "" {
				if _, found, err := storedGraphMutationReplay(
					txApp, current.Workspace.OwnerID, current.Page.Id, request.MutationID, request.RequestHash,
				); err != nil || found {
					return input, err
				}
			}
			clear(plan.StartBlockIDs)
			maps.Copy(plan.StartBlockIDs, planned)
			if err := placePageMarkdownStep(txApp, current, opened, placeholders, plan.StartBlockIDs, &input); err != nil {
				return input, err
			}
			return request.preparedBlocks(txApp, plan, current, doc, input)
		},
	}
	if request.RequestHash != "" {
		hooks.ResolveRequestHash = func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
			return request.RequestHash, nil
		}
	}
	current, err := request.Authorize(app)
	if err != nil {
		return false, err
	}
	_, err = p.applyContentGraphMutationContext(ctx, request.PrincipalID, current.Page.Id, graphMutationInput{
		MutationID: request.MutationID, Operations: plan.Operations, TextUpdates: plan.TextUpdates,
	}, hooks)
	if errors.Is(err, errPageMarkdownStepElsewhere) {
		return false, nil
	}
	return err == nil, err
}

// placePageMarkdownStep puts input's blocks on the page after its own: the
// blocks opened — opened, the outermost first — and the lines of text they
// were opened with (placeholders) left out, the page's last blocks of those
// kinds standing for them; a block first in one of them goes after that
// one's last block, and a block first at the top after the page's last.
func placePageMarkdownStep(
	txApp core.App, current pageAuthorization, opened []string, placeholders map[string]bool,
	starts map[string]struct{}, input *graphMutationInput,
) error {
	last := func(parentID string) (string, string, error) {
		block := struct {
			ID   string `db:"id"`
			Type string `db:"type"`
		}{}
		err := txApp.DB().NewQuery(`
			SELECT [[id]], [[type]] FROM {{leafen_blocks}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[parent_id]] = {:parentId}
			ORDER BY [[position]] DESC, [[id]] DESC LIMIT 1
		`).Bind(dbx.Params{"owner": current.Workspace.OwnerID, "pageId": current.Page.Id, "parentId": parentID}).One(&block)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", nil
		}
		return block.ID, block.Type, err
	}
	kinds := map[string]string{}
	for _, operation := range input.Operations {
		if operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil {
			kinds[operation.Block.ID] = operation.Block.Type
		}
	}
	// The page's own blocks, each the last of its parent and of its kind.
	held, parent := map[string]string{}, ""
	for _, id := range opened {
		own, kind, err := last(parent)
		if err != nil {
			return err
		}
		if own == "" || kind != kinds[id] {
			return errPageMarkdownStepElsewhere
		}
		held[id], parent = own, own
	}
	ownParents := map[string]bool{"": true}
	for _, own := range held {
		ownParents[own] = true
	}
	// The page's last block at its top and in each of its blocks opened.
	lastOf := map[string]string{}
	lastIn := func(parentID string) (string, error) {
		if id, found := lastOf[parentID]; found {
			return id, nil
		}
		id, _, err := last(parentID)
		lastOf[parentID] = id
		return id, err
	}
	operations := make([]graphOperation, 0, len(input.Operations))
	for _, operation := range input.Operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			operations = append(operations, operation)
			continue
		}
		if _, opening := held[operation.Block.ID]; opening || placeholders[operation.Block.ID] {
			continue
		}
		block := *operation.Block
		if own, found := held[optionalText(block.ParentID)]; found {
			block.ParentID = &own
		}
		if block.AfterID != nil && placeholders[*block.AfterID] {
			// After the line a box was opened with is first in the box.
			block.AfterID = nil
			starts[block.ID] = struct{}{}
		}
		if block.AfterID != nil {
			if own, found := held[*block.AfterID]; found {
				block.AfterID = &own
			}
		} else if _, first := starts[block.ID]; first && ownParents[optionalText(block.ParentID)] {
			after, err := lastIn(optionalText(block.ParentID))
			if err != nil {
				return err
			}
			if after != "" {
				block.AfterID = &after
				delete(starts, block.ID)
			}
		}
		operation.Block = &block
		operations = append(operations, operation)
	}
	updates := make([]graphTextUpdate, 0, len(input.TextUpdates))
	for _, update := range input.TextUpdates {
		if _, opening := held[update.BlockID]; !opening && !placeholders[update.BlockID] {
			updates = append(updates, update)
		}
	}
	input.Operations, input.TextUpdates = operations, updates
	return nil
}
