package app

import (
	"context"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
	"github.com/reearth/ygo/crdt"
)

// What someone typed in a line after it went to a page they may not change
// doesn't follow it there (followMovedLines). They typed it on the page the
// line left, which they may change: it stands there, in a line of its own where
// the other one was, theirs as anything they write. One line a writer for each
// line that left: what comes after goes on in it.

// wordsLeftHere is what one writer typed in a line that left, to stand on the
// page it left.
type wordsLeftHere struct {
	actorID string
	line    lineElsewhere
	pieces  []crdt.TextPiece
}

// keepWordsLeftHere puts each writer's words in a line of the page they were
// typed on, once the text they came in is stored. One who may not change that
// page either has them left as they are, under no line.
func (p *pocketBaseYgoPersistence) keepWordsLeftHere(ctx context.Context, room string, words []wordsLeftHere) {
	for _, left := range words {
		if err := p.keepWordsInLine(ctx, room, left); err != nil {
			p.app.Logger().Warn("leafen words typed in a line that left were not kept in one of their own",
				"page", room, "line", left.line.ID, "error", err)
		}
	}
}

func (p *pocketBaseYgoPersistence) keepWordsInLine(ctx context.Context, room string, left wordsLeftHere) error {
	went := movedLineTexts.of(room, left.line.ID)
	lineID, made := went.lineOf(left.actorID)
	if made {
		// Deleted since, or gone to another page itself, it is made anew.
		var err error
		if made, err = blockStandsOnPage(p.app, room, lineID); err != nil {
			return err
		}
	}
	if !made {
		lineID = uuid.NewString()
	}
	update, err := wordsIntoLine(p.app, room, left, lineID)
	if err != nil || update == nil {
		return err
	}
	before := ""
	if made {
		// Their line would come to say what the organization blocks: these go in the next.
		check, err := (movedLineRules{app: p.app, known: map[string]organizationDLPContentScanner{}}).of(room)
		if err != nil {
			return err
		}
		if refused, err := wordsRefusedInLine(p.app, check, room, update); err != nil {
			return err
		} else if refused {
			made, before, lineID = false, lineID, uuid.NewString()
			if update, err = wordsIntoLine(p.app, room, left, lineID); err != nil || update == nil {
				return err
			}
		}
	}
	if made {
		return p.runFollowUp(func(txApp core.App) error {
			if allowed, err := (movedLineWriters{app: txApp, known: map[[2]string]bool{}}).to(left.actorID, room); err != nil || !allowed {
				return err
			}
			if _, err := storeAttributedYgoUpdatesIn(ctx, txApp, room, []attributedYgoUpdate{{
				update: update, actorID: left.actorID,
				textChanges: []crdt.TextChange{{Name: ygoBlockTextRootPrefix + left.line.ID}, {Name: ygoBlockTextRootPrefix + lineID}},
			}}, false); err != nil {
				return err
			}
			publishStoredYgoUpdateAfterCommit(txApp, room, update)
			return nil
		})
	}
	_, err = p.applyContentGraphMutationContext(ctx, left.actorID, room, graphMutationInput{
		MutationID: "moved-line-words:" + lineID,
	}, contentGraphMutationHooks{
		// Theirs as the words an editor sends with a new line are, all in its transaction.
		Words: update,
		PrepareInput: func(_ core.App, _ pageAuthorization, doc *crdt.Doc, input graphMutationInput) (graphMutationInput, error) {
			parentID, afterID, err := went.spotLeft(doc, before)
			if err != nil {
				return input, err
			}
			block := &graphBlock{ID: lineID, ParentID: parentID, AfterID: afterID, Type: graphBlockTypeParagraph, Content: []byte(`{}`)}
			if afterID == nil {
				block.Position = "a0"
			}
			input.Operations = []graphOperation{{Kind: graphOperationKindUpsertBlock, Block: block}}
			return input, nil
		},
	})
	if err == nil {
		movedLineTexts.madeLine(room, left.line, left.actorID, lineID)
	}
	return err
}

// wordsRefusedInLine is whether an update of a page's stored text would add a
// term its organization blocks.
func wordsRefusedInLine(app core.App, check organizationDLPContentScanner, room string, update []byte) (bool, error) {
	if !check.blocks() {
		return false, nil
	}
	stored, _, err := loadYgoDoc(app, room)
	if err != nil || stored == nil {
		return false, err
	}
	return (&ygoDLPShadow{}).refuses(check, stored, update), nil
}

// wordsIntoLine is the update that takes a writer's words out of the text of
// the line that left and puts them at the end of another's; nil with none left.
func wordsIntoLine(app core.App, room string, left wordsLeftHere, lineID string) ([]byte, error) {
	_, parts, _, err := loadYgoStreamParts(app, ygoCollaborationStream, room)
	if err != nil {
		return nil, err
	}
	state, err := ygoStreamState(parts)
	if err != nil {
		return nil, err
	}
	doc := crdt.New(crdt.WithTextRoots(ygoIsBlockTextRoot))
	if err := applyYgoState(doc, state); err != nil {
		return nil, err
	}
	typed := crdt.NewIDSet()
	for _, piece := range left.pieces {
		typed.Add(piece.Span.ID.Client, piece.Span.ID.Clock, uint64(piece.Span.Len))
	}
	from, to := doc.GetText(ygoBlockTextRootPrefix+left.line.ID), doc.GetText(ygoBlockTextRootPrefix+lineID)
	standing := []crdt.TextPiece{}
	for _, piece := range crdt.TextPiecesBut(from, crdt.NewIDSet()) {
		for _, run := range runsOfPiece(piece, func(id crdt.ID) int {
			if typed.HasID(id) {
				return 1
			}
			return 0
		}) {
			if run.of == 1 {
				standing = append(standing, run.piece)
			}
		}
	}
	since := crdt.MarkChanges(doc)
	doc.Transact(func(transaction *crdt.Transaction) {
		at := to.Len()
		for _, piece := range standing {
			if words, ok := piece.Insert.(string); ok {
				to.Insert(transaction, at, words, piece.Attributes)
			} else {
				to.InsertEmbed(transaction, at, piece.Insert, piece.Attributes)
			}
			at += piece.Span.Len
		}
		crdt.DeleteTextIDs(transaction, from, typed)
	})
	if len(standing) == 0 {
		return nil, nil
	}
	return crdt.EncodeChangesSinceV1(doc, since), nil
}

func blockStandsOnPage(app core.App, pageID, blockID string) (bool, error) {
	var stands int
	err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_blocks}} WHERE [[id]]={:id} AND +[[page_id]]={:page})`).
		Bind(dbx.Params{"id": blockID, "page": pageID}).Row(&stands)
	return stands != 0, err
}

// spotLeft is where a line stood on the page it left: after the block that was
// before it, inside the one that held it — or after next, a line made there
// before; at the page's end where that can't be told any more.
func (left *movedLineText) spotLeft(doc *crdt.Doc, next string) (parentID, afterID *string, err error) {
	if left != nil && left.stood {
		order, err := structuralOrder(doc, left.parentID)
		if err != nil {
			return nil, nil, err
		}
		if next != "" && slices.Contains(order, next) {
			if left.parentID != "" {
				parentID = &left.parentID
			}
			return parentID, &next, nil
		}
		if left.parentID == "" || len(order) > 0 {
			if left.parentID != "" {
				parentID = &left.parentID
			}
			if left.afterID == "" {
				return parentID, nil, nil
			}
			if slices.Contains(order, left.afterID) {
				return parentID, &left.afterID, nil
			}
		}
	}
	afterID, err = blockMoveLastStructuralID(doc, "")
	return nil, afterID, err
}
