package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where a new block given a position and no afterId goes, as
// docs/developers.md says: its position orders it among the blocks the same
// change places by position, and they go after the blocks already there;
// "a0" puts one first, and no position at all puts it last. Blocks of one
// change given the same position stand in the order they were sent, as those
// given none do: a program that writes "a0", or "a1", on every block of a
// page means them in its own order (2026-12-15: three so given stood 3,2,1).
//
// A position in the stored form ("p" and ten digits, or one extended) is a
// place as blocks read back with, and says where among the parent's blocks:
//
//   - a place of theirs that none of them has sorts among them;
//   - a number counted from 0, where theirs go from the number halfway along
//     (content_graph_structure_places.go), is that many blocks from the
//     start: as a parent's blocks were numbered before, and as a program
//     counts the ones it writes;
//   - any other — a place one of them has already, as another page's blocks
//     written here with the places they had there — is the writer's own
//     order, as any other position is.
//
// Compared as they are, a first block numbered halfway along stood after
// every one counted from 0 that came after it (2026-12-13: a page's lines
// written with p0000000000, p0000000001, ... had their first line last).
//
// A change's blocks are found by the positions they were given, whatever
// place they took (2026-11-11: on an empty page the first of several took
// p0000000000, which sorts after "b1", and the others went in before it).
// Nor are they the parent's own to it: one the change put first stays before
// those it places after it (a line given "a0" and a database given
// p0000000000 in one change on an empty page stood the database first).
// The old "aN" count — N blocks in — is gone (2026-11-15): "a7" to "a1" sent
// one change each stood 7,1,6,2,5,3,4, and "b2" then "b1" in one change, or
// two children placed under a toggle with a child, stood the wrong way round.

// A block a change placed by position and the position it was given.
type givenPlace struct{ position, id string }

// positionPlaces keeps, for each parent, the blocks a change placed by
// position: those placed first ("a0"), those in the writer's own order, the
// block those went after, and those placed among the stored blocks; and the
// parents that held no stored block when the change first placed one there.
// least is, for each parent, the smallest place counted from 0 of the blocks
// the change places there (countedInPositionOrder).
type positionPlaces struct {
	first, last, among map[string][]givenPlace
	base               map[string]*string
	empty              map[string]bool
	least              map[string]string
}

func newPositionPlaces() *positionPlaces {
	return &positionPlaces{
		first: map[string][]givenPlace{}, last: map[string][]givenPlace{}, among: map[string][]givenPlace{},
		base: map[string]*string{}, empty: map[string]bool{}, least: map[string]string{},
	}
}

// placedFirst says whether position is the "a0" that puts a block first.
func placedFirst(position string) bool {
	count, err := strconv.Atoi(strings.TrimPrefix(position, "a"))
	return strings.HasPrefix(position, "a") && err == nil && count <= 0
}

// put is the block a new block given only its position goes after, nil for
// its parent's start, and the place it keeps there, "" when it takes one made
// for where it stands. The change's later blocks find it by its position.
func (places *positionPlaces) put(
	app core.App, orders *structuralOrderView, owner, pageID, parentID string, block *graphBlock, deleted map[string]struct{},
) (*string, string, error) {
	given := givenPlace{position: block.Position, id: block.ID}
	if given.position == "" {
		after, err := lastInOrder(orders, parentID, nil)
		return after, "", err
	}
	if placedFirst(given.position) {
		after := givenUpTo(places.first[parentID], given.position, deleted)
		places.first[parentID] = append(places.first[parentID], given)
		return after.blockID(), "", nil
	}
	after, found := givenUpTo(places.last[parentID], given.position, deleted).blockID(), false
	if after == nil && storedBlockPlace(given.position) && !places.empty[parentID] {
		var among bool
		var err error
		if after, found, among, err = places.storedSpot(app, orders, owner, pageID, parentID, given.position, deleted); err != nil {
			return nil, "", err
		}
		if among {
			places.among[parentID] = append(places.among[parentID], given)
			return after, given.position, nil
		}
	}
	if after == nil && !found {
		var err error
		if after, err = places.standingLast(orders, parentID, deleted); err != nil {
			return nil, "", err
		}
	}
	places.last[parentID] = append(places.last[parentID], given)
	// The first blocks of a parent keep their places when the parent's own
	// would be of the same numbers: the next change's are compared with them.
	if places.empty[parentID] && storedBlockPlace(given.position) && structuralPlaceNumbering(given.position) == 1 {
		return after, given.position, nil
	}
	return after, "", nil
}

// storedSpot is where a position in the stored form puts a new block: right
// after the block it returns, or at its parent's start with none, when found;
// among the stored blocks, keeping its place, when among. Neither for the
// writer's own order, which goes after the blocks already there.
func (places *positionPlaces) storedSpot(
	app core.App, orders *structuralOrderView, owner, pageID, parentID, position string, deleted map[string]struct{},
) (after *string, found, among bool, err error) {
	last, err := storedBlockUpTo(app, owner, pageID, parentID, lastStoredPlace, places.first[parentID])
	if err != nil {
		return nil, false, false, err
	}
	if last == nil {
		places.empty[parentID] = true
		return nil, false, false, nil
	}
	numbering := structuralPlaceNumbering(position)
	if numbering != structuralPlaceNumbering(last.position) {
		if numbering != 0 {
			return nil, false, false, nil
		}
		after, err = places.countedBlock(orders, parentID, position, deleted)
		return after, err == nil, false, err
	}
	before, err := storedBlockUpTo(app, owner, pageID, parentID, position, nil)
	if err != nil {
		return nil, false, false, err
	}
	own := givenUpTo(places.among[parentID], position, deleted)
	if before == nil || before.position < position || own != nil && own.position == position {
		if own != nil && (before == nil || own.position >= before.position) {
			before = own
		}
		return before.blockID(), true, true, nil
	}
	// One of the blocks has the place: the writer's own order, after the
	// change's block before it.
	if own != nil || numbering != 0 {
		return own.blockID(), own != nil, false, nil
	}
	// Counted from 0 among blocks numbered so too: before the block that
	// has the number, that many from the start. The numbers after it are
	// the writer's count no more once a block is put in between, so the
	// parent's blocks take theirs from halfway along, as they do when one
	// goes in before its first.
	index, err := orders.indexOf(parentID, before.id)
	if err != nil {
		return nil, false, false, err
	}
	if index < 0 {
		return nil, false, false, graphStructureAuthorityError()
	}
	if index > 0 {
		id := orders.orders[parentID].ids[index-1]
		after = &id
	}
	places.base[parentID] = after
	return after, true, false, moveStoredPlacesHalfway(app, owner, pageID, parentID)
}

// countedBlock is the block that many from a parent's start, as position
// counts from 0, or its last when it holds fewer; nil for its start. The
// blocks the change put in the writer's own order aren't counted: the first
// of them was, and the others stand around it. Those it put first aren't
// either, and stay before it. The count is the change's smallest there,
// whichever of its blocks counts it first.
func (places *positionPlaces) countedBlock(
	orders *structuralOrderView, parentID, position string, deleted map[string]struct{},
) (*string, error) {
	if base := places.base[parentID]; base != nil && !isDeleted(deleted, *base) {
		return base, nil
	}
	entry, err := orders.entry(parentID)
	if err != nil {
		return nil, err
	}
	if least, given := places.least[parentID]; given && least < position {
		position = least
	}
	count, suffix := splitStructuralPlace(position)
	if suffix != "" {
		count++
	}
	own, first := givenIDs(places.last[parentID]), givenIDs(places.first[parentID])
	var after *string
	for _, id := range entry.ids {
		if _, placed := first[id]; placed {
			after = &id
			continue
		}
		if count == 0 {
			break
		}
		if _, passed := own[id]; !passed {
			after, count = &id, count-1
		}
	}
	places.base[parentID] = after
	return after, nil
}

// standingLast is the last of the blocks there before this change placed any
// by position after them, read once: the change's own go after it in their
// order. One the change deleted meanwhile, or none yet, is read again as the
// last block not among them — those it placed first ("a0") included.
func (places *positionPlaces) standingLast(
	orders *structuralOrderView, parentID string, deleted map[string]struct{},
) (*string, error) {
	if base := places.base[parentID]; base != nil && !isDeleted(deleted, *base) {
		return base, nil
	}
	base, err := lastInOrder(orders, parentID, givenIDs(places.last[parentID]))
	if err != nil {
		return nil, err
	}
	places.base[parentID] = base
	return base, nil
}

func isDeleted(deleted map[string]struct{}, id string) bool {
	_, gone := deleted[id]
	return gone
}

func givenIDs(places []givenPlace) map[string]struct{} {
	ids := make(map[string]struct{}, len(places))
	for _, place := range places {
		ids[place.id] = struct{}{}
	}
	return ids
}

// blockID is the block's ID, nil for none.
func (place *givenPlace) blockID() *string {
	if place == nil {
		return nil
	}
	id := place.id
	return &id
}

// givenUpTo is the block among places whose given position comes last up to
// position, or nil: of several given the same, the one sent last.
func givenUpTo(places []givenPlace, position string, deleted map[string]struct{}) *givenPlace {
	var found *givenPlace
	for index := range places {
		place := &places[index]
		if isDeleted(deleted, place.id) || place.position > position {
			continue
		}
		if found == nil || place.position >= found.position {
			found = place
		}
	}
	return found
}

// lastInOrder is the last block of the parent's order now, passing over
// those in skip, or nil.
func lastInOrder(orders *structuralOrderView, parentID string, skip map[string]struct{}) (*string, error) {
	entry, err := orders.entry(parentID)
	if err != nil {
		return nil, err
	}
	for index := len(entry.ids) - 1; index >= 0; index-- {
		if _, passed := skip[entry.ids[index]]; passed {
			continue
		}
		id := entry.ids[index]
		return &id, nil
	}
	return nil, nil
}

// storedPlaceGlob and lastStoredPlace are the form a stored place begins with
// and a bound after every one.
const (
	storedPlaceGlob = "p[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]*"
	lastStoredPlace = "p:"
)

// storedBlockUpTo is a parent's block stored last by its place up to a place,
// that place included, passing over those in skip, or nil.
func storedBlockUpTo(app core.App, owner, pageID, parentID, place string, skip []givenPlace) (*givenPlace, error) {
	ids := make([]string, 0, len(skip))
	for _, passed := range skip {
		ids = append(ids, passed.id)
	}
	passed, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	found := givenPlace{}
	err = app.DB().NewQuery(`
		SELECT [[id]], [[position]] FROM {{leafen_blocks}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[parent_id]] = {:parentId}
			AND [[position]] >= 'p0' AND [[position]] <= {:place} AND [[position]] GLOB {:form}
			AND [[id]] NOT IN (SELECT [[value]] FROM json_each({:passed}))
		ORDER BY [[position]] DESC, [[id]] DESC LIMIT 1
	`).Bind(dbx.Params{
		"owner": owner, "pageId": pageID, "parentId": parentID, "place": place, "form": storedPlaceGlob, "passed": string(passed),
	}).Row(&found.id, &found.position)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &found, nil
}

// moveStoredPlacesHalfway has a parent's blocks numbered from 0 numbered from
// halfway along instead, each keeping its order.
func moveStoredPlacesHalfway(app core.App, owner, pageID, parentID string) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_blocks}}
		SET [[position]] = 'p' || (CAST(substr([[position]], 2, 10) AS INTEGER) + {:halfway}) || substr([[position]], 12)
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[parent_id]] = {:parentId}
			AND [[position]] GLOB {:form}
	`).Bind(dbx.Params{
		"owner": owner, "pageId": pageID, "parentId": parentID,
		"halfway": firstStructuralPlaceNumber, "form": storedPlaceGlob,
	}).Execute()
	return err
}

// storedBlockPlace says whether position begins with a stored place, "p" and
// ten digits.
func storedBlockPlace(position string) bool {
	if len(position) < 11 || position[0] != 'p' {
		return false
	}
	for _, digit := range position[1:11] {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// countedInPositionOrder is the change's operations with the new blocks that
// count their place from 0 (a stored place of the numbers counted from 0,
// given no block to go after) taken, under each parent, in the order of
// their places, each in a slot one of them was sent in: blocks of one change
// stand by the places they are given in whatever order they were sent, and
// the first of them counts its place from the parent's start (countedBlock).
// Sent the largest first (2026-12-21: p0000000001 then p0000000000 on a page
// with a block), the first counted one went past the blocks there and the
// rest stood around it, after them. One another operation of the change
// names (as its parent, or the block it goes after) before the slot it would
// take keeps the order they were sent in, as all of them then do, the first
// of them counting from the smallest place (countedBlock). A block whose
// metadata can't be read is left where it was sent: the change stops at it
// as it goes.
func (places *positionPlaces) countedInPositionOrder(
	operations []graphOperation, explicitStart map[string]struct{}, metadata *structuralMetadataView,
) []graphOperation {
	slots := map[string][]int{}
	for index, operation := range operations {
		block := operation.Block
		if operation.Kind != graphOperationKindUpsertBlock || block == nil || block.AfterID != nil ||
			!storedBlockPlace(block.Position) || structuralPlaceNumbering(block.Position) != 0 {
			continue
		}
		if _, start := explicitStart[block.ID]; start {
			continue
		}
		if _, exists, err := metadata.get(block.ID); err != nil || exists {
			continue
		}
		parentID := ""
		if block.ParentID != nil {
			parentID = *block.ParentID
		}
		slots[parentID] = append(slots[parentID], index)
		if least, given := places.least[parentID]; !given || block.Position < least {
			places.least[parentID] = block.Position
		}
	}
	var ordered []graphOperation
	takes := map[string]int{}
	for _, indexes := range slots {
		sorted := slices.Clone(indexes)
		slices.SortStableFunc(sorted, func(left, right int) int {
			return strings.Compare(operations[left].Block.Position, operations[right].Block.Position)
		})
		if slices.Equal(sorted, indexes) {
			continue
		}
		if ordered == nil {
			ordered = slices.Clone(operations)
		}
		for slot, from := range sorted {
			ordered[indexes[slot]] = operations[from]
			takes[operations[from].Block.ID] = indexes[slot]
		}
	}
	if ordered == nil {
		return operations
	}
	for index, operation := range ordered {
		for _, named := range operationBlockNames(operation) {
			if slot, moved := takes[named]; moved && index < slot {
				return operations
			}
		}
	}
	return ordered
}

// operationBlockNames is the blocks an operation places a block by: its
// parent and the block it goes after.
func operationBlockNames(operation graphOperation) []string {
	names := []string{}
	for _, name := range []*string{blockField(operation.Block, true), blockField(operation.Block, false)} {
		if name != nil {
			names = append(names, *name)
		}
	}
	if operation.Move != nil {
		for _, name := range []*string{operation.Move.ParentID, operation.Move.AfterID} {
			if name != nil {
				names = append(names, *name)
			}
		}
	}
	return names
}

func blockField(block *graphBlock, parent bool) *string {
	if block == nil {
		return nil
	}
	if parent {
		return block.ParentID
	}
	return block.AfterID
}
