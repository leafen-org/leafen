package app

import (
	"fmt"
	"sort"
	"strconv"
)

// A parent's blocks are stored in their order by place: "p" and ten digits,
// and, between two of those, a suffix of digits and small letters
// (storedBlockPlace reads either as a stored place). A change gives places
// only to the blocks whose places no longer stand in that order — a block it
// put in, moved, or one whose place isn't a stored one — keeping the places
// of the longest run of blocks still in order. A block put in among others
// takes a place between its neighbours' and the blocks after it keep theirs:
// numbered one by one again, a line put in at the middle of a page of 10,000
// rewrote the places of the 5,000 after it, each inside the write that held
// the one write connection, so each line went to the server more slowly the
// longer the page.
//
// A parent's first block takes the number halfway along, so the blocks put in
// before the first take the numbers below it one by one, as those put in
// after the last take the numbers above it: numbered from 0, every line put
// in at the top of a page that grows downwards from its top (a log, minutes
// with the newest first) numbered the whole page again.

const structuralPlaceSuffixDigits = "0123456789abcdefghijklmnopqrstuvwxyz"

// maxStructuralPlaceNumber is the largest ten-digit number a place holds.
const maxStructuralPlaceNumber = 9_999_999_999

// firstStructuralPlaceNumber is the number a parent's first block takes when
// its blocks are numbered: halfway, with room before it and after it.
const firstStructuralPlaceNumber int64 = 5_000_000_000

// maxStructuralPlaceLength is the longest place a change gives: lines put in
// one after another at one spot lengthen the suffix by a letter every five
// or so, and past this the parent's blocks are numbered one by one again.
const maxStructuralPlaceLength = 11 + 24

// structuralPlaceWrite is a block's new place.
type structuralPlaceWrite struct{ id, place string }

// structuralPlaceHeld is a block's stored place, and whether a change keeps it.
type structuralPlaceHeld struct {
	id, place string
	kept      bool
}

// structuralPlacesToWrite is the new places of the blocks of order (a
// parent's blocks in their order) whose stored places (places, by id; a
// block with no row has none and is skipped) are out of their order: the
// fewest writes that leave the stored places rising in that order.
func structuralPlacesToWrite(order []string, places map[string]string) []structuralPlaceWrite {
	blocks := make([]structuralPlaceHeld, 0, len(order))
	for _, id := range order {
		if place, found := places[id]; found {
			blocks = append(blocks, structuralPlaceHeld{id: id, place: place, kept: storedStructuralPlace(place)})
		}
	}
	markRisingStructuralPlaces(blocks)
	writes := []structuralPlaceWrite{}
	low := ""
	for index := 0; index < len(blocks); index++ {
		if blocks[index].kept {
			low = blocks[index].place
			continue
		}
		// The blocks to place between two kept ones, or a kept one and an end.
		end := index
		for end < len(blocks) && !blocks[end].kept {
			end++
		}
		high := ""
		if end < len(blocks) {
			high = blocks[end].place
		}
		run, ok := structuralPlacesBetween(low, high, end-index)
		if !ok {
			return renumberedStructuralPlaces(blocks)
		}
		for offset, place := range run {
			if blocks[index+offset].place != place {
				writes = append(writes, structuralPlaceWrite{id: blocks[index+offset].id, place: place})
			}
		}
		low, index = run[len(run)-1], end-1
	}
	return writes
}

// renumberedStructuralPlaces numbers every block one by one from the number
// halfway along: for places no suffix fits between (a block put in before
// p0000000000, which a parent numbered from 0 starts with) or whose suffix has
// grown too long.
func renumberedStructuralPlaces(blocks []structuralPlaceHeld) []structuralPlaceWrite {
	writes := []structuralPlaceWrite{}
	for index, block := range blocks {
		if place := fmt.Sprintf("p%010d", firstStructuralPlaceNumber+int64(index)); block.place != place {
			writes = append(writes, structuralPlaceWrite{id: block.id, place: place})
		}
	}
	return writes
}

// markRisingStructuralPlaces keeps, of the blocks a change may keep the
// places of, the longest run whose places rise in their order; the others
// are placed again.
func markRisingStructuralPlaces(blocks []structuralPlaceHeld) {
	tails, previous := []int{}, make([]int, len(blocks))
	for index, block := range blocks {
		previous[index] = -1
		if !block.kept {
			continue
		}
		at := sort.Search(len(tails), func(tail int) bool { return blocks[tails[tail]].place >= block.place })
		if at > 0 {
			previous[index] = tails[at-1]
		}
		if at == len(tails) {
			tails = append(tails, index)
		} else {
			tails[at] = index
		}
	}
	rising := make([]bool, len(blocks))
	if len(tails) > 0 {
		for index := tails[len(tails)-1]; index >= 0; index = previous[index] {
			rising[index] = true
		}
	}
	for index := range blocks {
		blocks[index].kept = rising[index]
	}
}

// storedStructuralPlace is a place a change keeps: "p", ten digits and a
// suffix of digits and small letters that doesn't end in "0".
func storedStructuralPlace(place string) bool {
	if !storedBlockPlace(place) {
		return false
	}
	for _, char := range place[11:] {
		if !('0' <= char && char <= '9' || 'a' <= char && char <= 'z') {
			return false
		}
	}
	return len(place) == 11 || place[len(place)-1] != '0'
}

// structuralPlacesBetween is count places rising between low and high (""
// for either end), or false when they can't be made. Before the first block
// they are the numbers just below its number when there are enough.
func structuralPlacesBetween(low, high string, count int) ([]string, bool) {
	places := make([]string, 0, count)
	if low == "" && high != "" {
		if highNumber, _ := splitStructuralPlace(high); highNumber >= int64(count) {
			for offset := range int64(count) {
				places = append(places, fmt.Sprintf("p%010d", highNumber-int64(count)+offset))
			}
			return places, true
		}
	}
	for range count {
		place, ok := structuralPlaceBetween(low, high)
		if !ok || len(place) > maxStructuralPlaceLength {
			return nil, false
		}
		places = append(places, place)
		low = place
	}
	return places, true
}

// structuralPlaceBetween is a place after low and before high ("" for either
// end): the number halfway along with no blocks, the next number after low
// when that is before high, the number just before high's before the first
// block, the number halfway between them when there is room, and else low's
// number with a suffix between theirs.
func structuralPlaceBetween(low, high string) (string, bool) {
	lowNumber, lowSuffix := int64(-1), ""
	if low != "" {
		lowNumber, lowSuffix = splitStructuralPlace(low)
	}
	if low == "" && high == "" {
		return fmt.Sprintf("p%010d", firstStructuralPlaceNumber), true
	}
	if high == "" {
		if lowNumber < maxStructuralPlaceNumber {
			return fmt.Sprintf("p%010d", lowNumber+1), true
		}
		return fmt.Sprintf("p%010d", lowNumber) + structuralSuffixBetween(lowSuffix, ""), true
	}
	highNumber, highSuffix := splitStructuralPlace(high)
	switch {
	case low == "" && highNumber > 0:
		return fmt.Sprintf("p%010d", highNumber-1), true
	case highNumber-lowNumber >= 2:
		return fmt.Sprintf("p%010d", lowNumber+(highNumber-lowNumber)/2), true
	case highNumber-lowNumber == 1 && lowNumber >= 0:
		return fmt.Sprintf("p%010d", lowNumber) + structuralSuffixBetween(lowSuffix, ""), true
	case highNumber-lowNumber == 1:
		// Before the first place, p0000000000 with a suffix: before high only when it has one.
		if highSuffix == "" {
			return "", false
		}
		return fmt.Sprintf("p%010d", highNumber) + structuralSuffixBetween("", highSuffix), true
	case highNumber == lowNumber && lowSuffix < highSuffix:
		return fmt.Sprintf("p%010d", lowNumber) + structuralSuffixBetween(lowSuffix, highSuffix), true
	}
	return "", false
}

func splitStructuralPlace(place string) (int64, string) {
	number, _ := strconv.ParseInt(place[1:11], 10, 64)
	return number, place[11:]
}

// structuralPlaceNumbering is which numbers a stored place is of: 0 for those
// counted from 0, as a parent's blocks were numbered before its first took
// the number halfway along and as a program counts its own; 1 for those
// around that number; 2 for those near the end, by which no parent's blocks
// are numbered. Places of two of these say nothing of each other's order.
func structuralPlaceNumbering(place string) int64 {
	number, _ := splitStructuralPlace(place)
	return (number + firstStructuralPlaceNumber/2) / firstStructuralPlaceNumber
}

// structuralSuffixBetween is a suffix after low and before high ("" for no
// end), neither ending in "0", that ends in none either: the midpoint of
// fractional indexing over digits and small letters.
func structuralSuffixBetween(low, high string) string {
	if high != "" {
		common := 0
		for common < len(high) && suffixDigitAt(low, common) == high[common] {
			common++
		}
		if common > 0 {
			return high[:common] + structuralSuffixBetween(suffixTail(low, common), high[common:])
		}
	}
	lowDigit := 0
	if low != "" {
		lowDigit = indexOfSuffixDigit(low[0])
	}
	highDigit := len(structuralPlaceSuffixDigits)
	if high != "" {
		highDigit = indexOfSuffixDigit(high[0])
	}
	if highDigit-lowDigit > 1 {
		return string(structuralPlaceSuffixDigits[(lowDigit+highDigit+1)/2])
	}
	if len(high) > 1 {
		return high[:1]
	}
	return string(structuralPlaceSuffixDigits[lowDigit]) + structuralSuffixBetween(suffixTail(low, 1), "")
}

func suffixDigitAt(suffix string, index int) byte {
	if index < len(suffix) {
		return suffix[index]
	}
	return '0'
}

func suffixTail(suffix string, from int) string {
	if from >= len(suffix) {
		return ""
	}
	return suffix[from:]
}

func indexOfSuffixDigit(digit byte) int {
	for index := range len(structuralPlaceSuffixDigits) {
		if structuralPlaceSuffixDigits[index] == digit {
			return index
		}
	}
	return 0
}
