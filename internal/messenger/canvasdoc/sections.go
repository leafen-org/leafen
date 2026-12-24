package canvasdoc

import "math/bits"

// Rewriting is the change that makes a canvas's blocks the written ones —
// those that read the same stay where they are, as many as can, with what
// hangs on them (their comments) —, and how many sections that changes.
// What it takes goes with the two's lengths added, not multiplied: what each
// block says is written once, and how they run together is kept in bits.
func Rewriting(was, written []Node) (Change, int) {
	// What a written block says, as a number the same for all that say it;
	// one of the canvas's that no written one says has none (-1).
	numbers := map[string]int32{}
	now := make([]int32, len(written))
	for at, node := range written {
		text := Markdown([]Node{node})
		number, known := numbers[text]
		if !known {
			number = int32(len(numbers))
			numbers[text] = number
		}
		now[at] = number
	}
	old := make([]int32, len(was))
	for at, node := range was {
		if number, known := numbers[Markdown([]Node{node})]; known {
			old[at] = number
		} else {
			old[at] = -1
		}
	}
	// Those the same at both ends stay.
	head, tail := 0, 0
	for head < min(len(old), len(now)) && old[head] == now[head] {
		head++
	}
	for tail < min(len(old), len(now))-head && old[len(old)-1-tail] == now[len(now)-1-tail] {
		tail++
	}
	between := runsOf(old[head:len(old)-tail], now[head:len(now)-tail], len(numbers))
	same := head + tail + between.longest(0, 0)

	stretches := []Stretch{}
	here := Stretch{}
	stays := func(node Node) {
		if len(here.Gone) > 0 || len(here.Blocks) > 0 {
			stretches = append(stretches, here)
		}
		here = Stretch{After: node.Attr("id")}
	}
	if head > 0 {
		stays(was[head-1])
	}
	fresh := Fresh(written)
	for i, j := 0, 0; i < len(between.old) || j < len(between.now); {
		switch {
		case i < len(between.old) && j < len(between.now) && between.old[i] == between.now[j]:
			stays(was[head+i])
			i, j = i+1, j+1
		case j < len(between.now) && (i == len(between.old) || between.longest(i, j+1) >= between.longest(i+1, j)):
			here.Blocks = append(here.Blocks, fresh[head+j])
			j++
		default:
			here.Gone = append(here.Gone, was[head+i].Attr("id"))
			i++
		}
	}
	stays(Node{})
	return Change{Operation: "rewrite", Stretches: stretches, Markdown: true}, max(len(was)-same, len(written)-same)
}

// runs says how long the longest run common to two lists is, from any place
// of each on. A row of the whole table of them — one place of old, every
// place of now — is a bit for each of now, from its last: a 0 where the run
// is one longer than from the place after it. A row is made of the one after
// it some 64 places at once (H. Hyyrö, "Bit-parallel LCS-length computation
// revisited", 2004), so the rows need not be kept: one in rowsApart is, and
// those between two kept are made again as they are asked for, in order.
type runs struct {
	old, now []int32
	// masks are, by what is said, the places of now that say it.
	masks [][]uint64
	// marks are the rows of each rowsApart'th place of old, and the one after
	// its last; rows those from place from on to the next mark.
	marks [][]uint64
	rows  [][]uint64
	from  int
}

const rowsApart = 64

func runsOf(old, now []int32, numbers int) *runs {
	made := &runs{old: old, now: now, masks: make([][]uint64, numbers), from: -1}
	words := (len(now) + 63) / 64
	for at, number := range now {
		if made.masks[number] == nil {
			made.masks[number] = make([]uint64, words)
		}
		place := len(now) - 1 - at
		made.masks[number][place/64] |= 1 << (place % 64)
	}
	row := make([]uint64, words)
	for at := range row {
		row[at] = ^uint64(0)
	}
	made.marks = make([][]uint64, len(old)/rowsApart+2)
	made.marks[len(made.marks)-1] = append([]uint64{}, row...)
	for i := len(old); i >= 0; i-- {
		if i < len(old) {
			made.before(row, i)
		}
		if i%rowsApart == 0 {
			made.marks[i/rowsApart] = append([]uint64{}, row...)
		}
	}
	return made
}

// before makes the row after a place of old the place's own.
func (runs *runs) before(row []uint64, i int) {
	if runs.old[i] < 0 || runs.masks[runs.old[i]] == nil {
		return
	}
	mask, carry := runs.masks[runs.old[i]], uint64(0)
	for at, word := range row {
		var sum uint64
		sum, carry = bits.Add64(word, word&mask[at], carry)
		row[at] = sum | word&^mask[at]
	}
}

// longest is how long the longest run common to old from i on and now from j
// on is.
func (runs *runs) longest(i, j int) int {
	if i >= len(runs.old) || j >= len(runs.now) {
		return 0
	}
	if from := i - i%rowsApart; from != runs.from {
		runs.fill(from)
	}
	row, left, length := runs.rows[i-runs.from], len(runs.now)-j, 0
	for at := 0; left > 0; at++ {
		word := ^row[at]
		if left < 64 {
			word &= 1<<left - 1
		}
		length, left = length+bits.OnesCount64(word), left-64
	}
	return length
}

// fill makes the rows from a mark to the next.
func (runs *runs) fill(from int) {
	if runs.rows == nil {
		runs.rows = make([][]uint64, rowsApart)
		for at := range runs.rows {
			runs.rows[at] = make([]uint64, len(runs.marks[0]))
		}
	}
	to := min(from+rowsApart, len(runs.old))
	row := runs.marks[len(runs.marks)-1]
	if to%rowsApart == 0 {
		row = runs.marks[to/rowsApart]
	}
	row = append([]uint64{}, row...)
	for i := to - 1; i >= from; i-- {
		runs.before(row, i)
		copy(runs.rows[i-from], row)
	}
	runs.from = from
}
