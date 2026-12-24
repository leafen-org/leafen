package app

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A line moved to another page takes with it the words stored by then, and the
// server takes them out of the text of the page it left. Whoever types in it
// goes on until their screen hears that it went, and one whose connection was
// down until it is back: those letters came into the text of the page the line
// had left, under no line, where nobody saw them again (2026-12-24). So as a
// page's room stores what it took, what was typed in a line that is on another
// page by now follows it there, into the place it was typed at
// (moved_line_text.go), as its writer's words. What a writer took away of the
// line meanwhile goes there as well.
//
// A letter goes only where its writer may write as it is stored: one who may
// change the page the line left and not the one it went to would else go on
// writing there through the line. Whose a letter is, is who sent it, each
// writer's apart in a batch (room_letter_writers.go). Theirs who may not stands
// in a line of its own on the page they typed on (moved_line_words_left.go).

// followedText is a page whose text what followed a line changed, for what
// follows a page's text stored (settleStoredText).
type followedText struct {
	pageID string
	stored ygoTextStored
}

// followMovedLines has what updates typed in the lines that left room's page
// follow them, in the transaction that stored the updates.
func followMovedLines(
	ctx context.Context, app core.App, room string, updates []attributedYgoUpdate,
) (followed []followedText, staying []wordsLeftHere, err error) {
	typed, err := lettersOfUpdates(room, updates)
	if err != nil {
		return nil, nil, err
	}
	lines, err := typedLinesElsewhere(app, room, updates, typed)
	if err != nil || len(lines) == 0 {
		return nil, nil, err
	}
	if typed == nil {
		if typed, err = readLettersOfUpdates(updates); err != nil {
			return nil, nil, err
		}
	}
	here, err := loadBlockMoveText(app, room)
	if err != nil {
		return nil, nil, err
	}
	batch := typedBatch{updates: updates, typed: typed, sent: lettersInRooms.of(room)}
	following, lefts := map[string]map[int][]movedLineChange{}, map[string]*movedLineText{}
	mayWrite := movedLineWriters{app: app, known: map[[2]string]bool{}}
	for _, line := range lines {
		left := movedLineTexts.of(room, line.ID)
		if left == nil {
			left = unknownMovedLineText(line.PageID)
		}
		left = left.straightTo(line)
		lefts[line.ID] = left
		for writer, change := range batch.typedSince(here.doc, line, left) {
			actorID := batch.writers[writer].actorID
			if allowed, err := mayWrite.to(actorID, line.PageID); err != nil {
				return nil, nil, err
			} else if !allowed {
				// Their words stand on the page they typed on (moved_line_words_left.go).
				if len(change.pieces) > 0 && actorID != "" {
					staying = append(staying, wordsLeftHere{actorID: actorID, line: line, pieces: change.pieces})
				}
				continue
			}
			if following[line.PageID] == nil {
				following[line.PageID] = map[int][]movedLineChange{}
			}
			following[line.PageID][writer] = append(following[line.PageID][writer], change)
		}
	}
	rules := movedLineRules{app: app, known: map[string]organizationDLPContentScanner{}}
	for _, pageID := range slices.Sorted(maps.Keys(following)) {
		for index, writer := range batch.writers {
			changes := following[pageID][index]
			if len(changes) == 0 {
				continue
			}
			check, err := rules.of(pageID)
			if err != nil {
				return nil, nil, err
			}
			stored, changes, refused, err := storeFollowingText(ctx, app, pageID, writer, changes, lefts, check)
			if err != nil {
				return nil, nil, err
			}
			for _, change := range refused {
				if len(change.pieces) > 0 {
					staying = append(staying, wordsLeftHere{actorID: writer.actorID, line: change.line, pieces: change.pieces})
				}
			}
			if len(changes) == 0 {
				continue
			}
			followed = append(followed, followedText{pageID: pageID, stored: stored})
			// What followed is there now, and no more here.
			if err := here.takeOut(app, writer.actorID, changes); err != nil {
				return nil, nil, err
			}
		}
	}
	if len(followed) > 0 {
		for blockID, left := range lefts {
			movedLineTexts.keepAtCommit(app, room, blockID, left)
		}
	}
	return followed, staying, nil
}

// typedBatch is the updates a room stores together, the letters each brought
// and took away, and who sent them; writers is whose the changes found in them
// are, each once.
type typedBatch struct {
	updates []attributedYgoUpdate
	typed   []crdt.ContentIDs
	sent    []lettersSent
	writers []attributedYgoUpdate
}

// writerAt is where among the batch's writers the one of an update's actor and
// connection is, there from now on.
func (batch *typedBatch) writerAt(writer ygoPersistenceActor, at time.Time) int {
	index := slices.IndexFunc(batch.writers, func(known attributedYgoUpdate) bool {
		return known.actorID == writer.ActorID && known.connection == writer.Connection
	})
	if index < 0 {
		index = len(batch.writers)
		batch.writers = append(batch.writers, attributedYgoUpdate{actorID: writer.ActorID, connection: writer.Connection})
	}
	batch.writers[index].at = laterYgoEditTime(batch.writers[index].at, at)
	return index
}

// writerOf is whose a letter the batch brought is, -1 for one it didn't: whose
// connection sent it, noted as it came, or its update's writer, where they were
// noted to have sent all of it. Any other is nobody's, and goes nowhere.
func (batch *typedBatch) writerOf(id crdt.ID) int {
	index := slices.IndexFunc(batch.typed, func(letters crdt.ContentIDs) bool { return letters.Inserts.HasID(id) })
	if index < 0 {
		return -1
	}
	update := batch.updates[index]
	if update.whole {
		return batch.writerAt(ygoPersistenceActor{ActorID: update.actorID, Connection: update.connection}, update.at)
	}
	for _, sent := range batch.sent {
		if sent.ids.HasID(id) {
			return batch.writerAt(sent.writer, update.at)
		}
	}
	return batch.writerAt(ygoPersistenceActor{}, update.at)
}

// lettersOfUpdates is the letters each update brought and took away, read
// ahead for a page lines left a while ago alone; nil for any other.
func lettersOfUpdates(room string, updates []attributedYgoUpdate) ([]crdt.ContentIDs, error) {
	if !movedLineTexts.leftAny(room) {
		return nil, nil
	}
	return readLettersOfUpdates(updates)
}

func readLettersOfUpdates(updates []attributedYgoUpdate) ([]crdt.ContentIDs, error) {
	typed := make([]crdt.ContentIDs, len(updates))
	for index, update := range updates {
		var err error
		if typed[index], err = crdt.ContentIDsFromUpdateV1(update.update); err != nil {
			return nil, err
		}
	}
	return typed, nil
}

// lineElsewhere is a line on another page than the one its text was typed in.
type lineElsewhere struct {
	ID     string `db:"id"`
	PageID string `db:"page_id"`
}

// typedLinesElsewhere is the lines updates write in, or took letters from,
// that are on another page than room's.
func typedLinesElsewhere(app core.App, room string, updates []attributedYgoUpdate, typed []crdt.ContentIDs) ([]lineElsewhere, error) {
	ids := []string{}
	for _, update := range updates {
		for _, change := range update.textChanges {
			if blockID, ok := strings.CutPrefix(change.Name, ygoBlockTextRootPrefix); ok && blockID != "" {
				ids = append(ids, blockID)
			}
		}
	}
	// A letter taken away that the line took with it changes nothing here, and its update names no text.
	deleted := []*crdt.IDSet{}
	for _, letters := range typed {
		if !letters.Deletes.IsEmpty() {
			deleted = append(deleted, letters.Deletes)
		}
	}
	if len(deleted) > 0 {
		ids = append(ids, movedLineTexts.linesMissing(room, deleted)...)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	lines := []lineElsewhere{}
	err = app.DB().NewQuery(`
		SELECT [[id]],[[page_id]] FROM {{leafen_blocks}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND +[[page_id]]!={:room}
		ORDER BY [[id]]
	`).Bind(dbx.Params{"ids": string(encoded), "room": room}).All(&lines)
	return lines, err
}

// movedLineWriters is who may write in which page now, a page a move still
// holds judged as it stands: the move is what the letters follow.
type movedLineWriters struct {
	app   core.App
	known map[[2]string]bool
}

func (writers movedLineWriters) to(actorID, pageID string) (bool, error) {
	if actorID == "" {
		return false, nil
	}
	key := [2]string{actorID, pageID}
	if allowed, known := writers.known[key]; known {
		return allowed, nil
	}
	asItStands, err := blockMovePagesAsTheyStand(writers.app, actorID, pageID)
	if err != nil {
		return false, err
	}
	_, err = authorizePageBody(asItStands, actorID, pageID, permissionWorkspaceWrite)
	if storageFailure(err) {
		return false, err
	}
	writers.known[key] = err == nil
	return err == nil, nil
}

// movedLineRules is the content rules of the organizations whose pages lines
// went to. The room they were typed in was asked its own, of the letters it
// saw: the rest of a term may stand in the line there, and the page there may
// be another organization's since.
type movedLineRules struct {
	app   core.App
	known map[string]organizationDLPContentScanner
}

func (rules movedLineRules) of(pageID string) (organizationDLPContentScanner, error) {
	if check, known := rules.known[pageID]; known {
		return check, nil
	}
	page, err := rules.app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return organizationDLPContentScanner{}, err
	}
	organizationID, err := workspaceOrganizationOf(rules.app, page.GetString("workspace"))
	if err != nil {
		return organizationDLPContentScanner{}, err
	}
	check, err := newOrganizationDLPContentScanner(rules.app, organizationID)
	if err != nil {
		return organizationDLPContentScanner{}, err
	}
	rules.known[pageID] = check
	return check, nil
}

// movedLineChange is what one update typed in a line that left, and what it
// took away of the letters that went with it, by their IDs here.
type movedLineChange struct {
	line   lineElsewhere
	pieces []crdt.TextPiece
	gone   *crdt.IDSet
}

// typedSince is what each writer changed in a line since it left. Letters the
// batch didn't bring — left there before — stay as they are.
func (batch *typedBatch) typedSince(doc *crdt.Doc, line lineElsewhere, left *movedLineText) map[int]movedLineChange {
	changes := map[int]movedLineChange{}
	of := func(writer int) movedLineChange {
		if change, ok := changes[writer]; ok {
			return change
		}
		return movedLineChange{line: line, gone: crdt.NewIDSet()}
	}
	for _, piece := range crdt.TextPiecesBut(doc.GetText(ygoBlockTextRootPrefix+line.ID), left.taken) {
		for _, run := range runsOfPiece(piece, batch.writerOf) {
			if run.of >= 0 {
				change := of(run.of)
				change.pieces = append(change.pieces, run.piece)
				changes[run.of] = change
			}
		}
	}
	for index, letters := range batch.typed {
		if gone := left.takenAway(letters.Deletes); gone != nil {
			update := batch.updates[index]
			writer := batch.writerAt(ygoPersistenceActor{ActorID: update.actorID, Connection: update.connection}, update.at)
			change := of(writer)
			change.gone = crdt.MergeIDSets(change.gone, gone)
			changes[writer] = change
		}
	}
	return changes
}

type pieceRun struct {
	piece crdt.TextPiece
	of    int
}

// runsOfPiece is a piece in runs of letters that of answers alike.
func runsOfPiece(piece crdt.TextPiece, of func(crdt.ID) int) []pieceRun {
	runs := []pieceRun{}
	from, whose := 0, 0
	for at := 0; at <= piece.Span.Len; at++ {
		next := 0
		if at < piece.Span.Len {
			next = of(crdt.ID{Client: piece.Span.ID.Client, Clock: piece.Span.ID.Clock + uint64(at)})
		}
		if at > 0 && (at == piece.Span.Len || next != whose) {
			runs = append(runs, pieceRun{piece: partOfPiece(piece, from, at-from), of: whose})
			from = at
		}
		whose = next
	}
	return runs
}

// partOfPiece is length letters of a piece from from on.
func partOfPiece(piece crdt.TextPiece, from, length int) crdt.TextPiece {
	if words, ok := piece.Insert.(string); ok && (from > 0 || length < piece.Span.Len) {
		piece.Insert = string(utf16.Decode(utf16.Encode([]rune(words))[from : from+length]))
	}
	piece.Span = crdt.TextSpan{ID: crdt.ID{Client: piece.Span.ID.Client, Clock: piece.Span.ID.Clock + uint64(from)}, Len: length}
	return piece
}

// storeFollowingText puts what one writer's update changed in lines that went
// to pageID in that page's text, stored and in its history as the writer's.
func storeFollowingText(
	ctx context.Context, app core.App, pageID string, typed attributedYgoUpdate, changes []movedLineChange,
	lefts map[string]*movedLineText, check organizationDLPContentScanner,
) (stored ygoTextStored, taken, refused []movedLineChange, err error) {
	there, err := loadBlockMoveText(app, pageID)
	if err != nil {
		return ygoTextStored{}, nil, nil, err
	}
	names := []crdt.TextChange{}
	for _, change := range changes {
		left := lefts[change.line.ID]
		if held, err := left.refusedThere(check, there.doc, change); err != nil {
			return ygoTextStored{}, nil, nil, err
		} else if held {
			refused = append(refused, change)
			continue
		}
		from, to := left.changeThere(there.doc, change)
		lefts[change.line.ID] = left.with(from, to)
		taken, names = append(taken, change), append(names, crdt.TextChange{Name: ygoBlockTextRootPrefix + change.line.ID})
	}
	if len(taken) == 0 {
		return ygoTextStored{}, nil, refused, nil
	}
	stored, err = there.storeTyped(ctx, app, typed, names)
	return stored, taken, refused, err
}

// changeThere makes a change of the line here in its text there, and gives the
// letters it put there as putThere does.
func (left *movedLineText) changeThere(doc *crdt.Doc, change movedLineChange) (from, to []crdt.TextSpan) {
	text := doc.GetText(ygoBlockTextRootPrefix + change.line.ID)
	if gone := left.idsThere(change.line, change.gone); !gone.IsEmpty() {
		doc.Transact(func(transaction *crdt.Transaction) { crdt.DeleteTextIDs(transaction, text, gone) })
	}
	return left.putThere(change.line, doc, text, change.pieces)
}

// refusedThere is whether a change would add a term the organization there
// blocks to the line's text there, tried on a copy, as a room's own write is
// (ygo_dlp_write_check.go).
func (left *movedLineText) refusedThere(check organizationDLPContentScanner, doc *crdt.Doc, change movedLineChange) (bool, error) {
	if !check.blocks() {
		return false, nil
	}
	tried := crdt.New(crdt.WithTextRoots(ygoIsBlockTextRoot))
	if err := crdt.ApplyUpdateV1(tried, crdt.EncodeStateAsUpdateV1(doc, nil), nil); err != nil {
		return false, err
	}
	text := tried.GetText(ygoBlockTextRootPrefix + change.line.ID)
	before := text.ToString()
	left.changeThere(tried, change)
	return check.enforce(text.ToString()) != nil && check.enforce(before) == nil, nil
}

// putThere puts pieces of the line's text here in its text there, each where it
// was typed, all in one go, and gives their letters here beside those there.
func (left *movedLineText) putThere(line lineElsewhere, doc *crdt.Doc, text *crdt.YText, pieces []crdt.TextPiece) (from, to []crdt.TextSpan) {
	type group struct {
		pieces []crdt.TextPiece
		at     int
	}
	// Letters typed on in a row go in a row.
	groups, after := []group{}, []*crdt.ID{}
	for index, piece := range pieces {
		if index == 0 || !sameTextID(pieces[index-1].After, piece.After) {
			groups, after = append(groups, group{}), append(after, piece.After)
		}
		last := &groups[len(groups)-1]
		last.pieces = append(last.pieces, piece)
	}
	for index, at := range left.placesThere(line, text, after) {
		groups[index].at = at
	}
	slices.SortStableFunc(groups, func(one, other group) int { return cmp.Compare(one.at, other.at) })
	writer := doc.ClientID()
	since := doc.StateVector()[writer]
	doc.Transact(func(transaction *crdt.Transaction) {
		// From the last on, so that each stands where it was found to.
		for _, group := range slices.Backward(groups) {
			for _, piece := range slices.Backward(group.pieces) {
				if words, ok := piece.Insert.(string); ok {
					text.Insert(transaction, group.at, words, piece.Attributes)
				} else {
					text.InsertEmbed(transaction, group.at, piece.Insert, piece.Attributes)
				}
			}
		}
	})
	for _, group := range groups {
		for _, piece := range group.pieces {
			from = append(from, piece.Span)
		}
	}
	for _, span := range crdt.TextSpans(text) {
		if span.ID.Client != writer || span.ID.Clock+uint64(span.Len) <= since {
			continue
		}
		if span.ID.Clock < since {
			span = crdt.TextSpan{ID: crdt.ID{Client: writer, Clock: since}, Len: span.Len - int(since-span.ID.Clock)}
		}
		to = append(to, span)
	}
	return from, to
}

func sameTextID(one, other *crdt.ID) bool {
	return one == nil && other == nil || one != nil && other != nil && *one == *other
}

// storeTyped stores what changed in the page's text as its writer's, as their
// typing in the page's own room is stored, and tells the room.
func (text *blockMoveText) storeTyped(
	ctx context.Context, app core.App, typed attributedYgoUpdate, names []crdt.TextChange,
) (ygoTextStored, error) {
	typed.update, typed.textChanges = crdt.EncodeChangesSinceV1(text.doc, text.since), names
	stored, err := storeAttributedYgoUpdatesIn(ctx, app, text.pageID, []attributedYgoUpdate{typed}, false)
	if err != nil {
		return stored, err
	}
	publishStoredYgoUpdateAfterCommit(app, text.pageID, typed.update)
	text.bytes += len(typed.update)
	if text.mark, text.marked, err = loadYgoStreamMark(app, ygoCollaborationStream, text.pageID); err != nil {
		return stored, err
	}
	if text.marked {
		ygoTextDocuments.putAtCommit(app, text.pageID, text.mark, text.doc, text.bytes)
	}
	return stored, nil
}

// takeOut takes the letters that followed their lines out of the text of the
// page they were typed in, whose history has them come and go by their writer.
func (text *blockMoveText) takeOut(app core.App, actorID string, changes []movedLineChange) error {
	names := []crdt.TextChange{}
	text.since = crdt.MarkChanges(text.doc)
	for _, change := range changes {
		followed := crdt.NewIDSet()
		for _, piece := range change.pieces {
			followed.Add(piece.Span.ID.Client, piece.Span.ID.Clock, uint64(piece.Span.Len))
		}
		root, deleted := ygoBlockTextRootPrefix+change.line.ID, 0
		words := text.doc.GetText(root)
		text.doc.Transact(func(transaction *crdt.Transaction) { deleted = crdt.DeleteTextIDs(transaction, words, followed) })
		if deleted > 0 {
			names = append(names, crdt.TextChange{Name: root})
		}
	}
	if len(names) == 0 {
		return nil
	}
	update := crdt.EncodeChangesSinceV1(text.doc, text.since)
	if err := text.store(app); err != nil {
		return err
	}
	return recordPageHistoryCollaborationUpdate(app, text.pageID, actorID, update, names)
}
