package app

// A row's cells carry no name for their columns, only their order, and a
// change to one of them says the row's cells as its writer read them. The row
// may hold others by now: a column added, deleted or moved elsewhere, or
// empty cells the row took to be as wide as its table, while the writer's
// window was offline or as they typed.
//
// The columns that came or went are taken to stand together at one place
// among those the writer read, the place that leaves the most of the writer's
// cells as they were read; added ones at the end where that is as good as any
// other place, as a column is mostly added there, and the empty cells of a
// row are. A cell that doesn't read there as it was read stands where another
// does, when only one does.

// graphBlockCellPlaces tells where a cell a writer read stands in the row now:
// false when it may stand at one place or another, or its column is gone.
func graphBlockCellPlaces(read, current []any) func(index int) (int, bool) {
	came := len(current) - len(read)
	// Each place the columns may have come to or gone from, by how many of
	// the cells read are as they were: those before it where they stood,
	// those after it so many further on or back.
	gone, places := max(0, -came), len(read)+1-max(0, -came)
	same := func(index, at int) int {
		if graphViewValuesEqual(read[index], current[at]) {
			return 1
		}
		return 0
	}
	kept := 0
	for index := gone; index < len(read); index++ {
		kept += same(index, index+came)
	}
	most, best := kept, []int{0}
	for place := 1; came != 0 && place < places; place++ {
		kept += same(place-1, place-1) - same(place-1+gone, place-1+gone+came)
		if kept > most {
			most, best = kept, nil
		}
		if kept == most {
			best = append(best, place)
		}
	}
	if came > 0 && best[len(best)-1] == len(read) {
		best = best[len(best)-1:]
	}
	stands := func(place, index int) int {
		switch {
		case index < place:
			return index
		case index < place+gone:
			return -1
		}
		return index + came
	}
	return func(index int) (int, bool) {
		at := stands(best[0], index)
		for _, place := range best {
			if stands(place, index) != at {
				at = -1
			}
		}
		if at < 0 || same(index, at) == 0 {
			if moved := graphBlockCellOnly(current, read[index]); moved >= 0 && graphBlockCellOnly(read, read[index]) >= 0 {
				return moved, true
			}
		}
		return at, at >= 0
	}
}

// graphBlockCellOnly is where a cell that holds words stands among others,
// -1 unless at one place alone.
func graphBlockCellOnly(cells []any, cell any) int {
	if graphValueHoldsNothing(cell) {
		return -1
	}
	only := -1
	for index := range cells {
		if graphViewValuesEqual(cells[index], cell) {
			if only >= 0 {
				return -1
			}
			only = index
		}
	}
	return only
}
