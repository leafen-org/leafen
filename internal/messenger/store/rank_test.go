package store

import "testing"

// As BM25 has it: a message saying the words more often for its length ranks
// first — "budgets budget budgeting" (three in three), then a lone "budget"
// (one in one) before a long message saying it twice; equal ones keep the
// newer first; the limit cuts the rest.
func TestRankOrdersByMatchWithinTheWindow(t *testing.T) {
	found := []Stored{ // newest first, as the window reads them
		{TS: 5, Text: "budget meeting notes, nothing else of the budget"},
		{TS: 4, Text: "the budget for the long quarter plan and everything else the team wants"},
		{TS: 3, Text: "budget"},
		{TS: 2, Text: "budgets budget budgeting"},
		{TS: 1, Text: "budget"},
	}
	ranked := rank(found, []string{"budget"}, nil, 0, 4)
	order := []int64{}
	for _, message := range ranked {
		order = append(order, message.TS)
	}
	want := []int64{2, 3, 1, 5}
	if len(order) != len(want) {
		t.Fatalf("rank kept %v, want %v", order, want)
	}
	for index := range want {
		if order[index] != want[index] {
			t.Fatalf("rank ordered %v, want %v", order, want)
		}
	}
}

// A word of a script searched by its pairs counts where it stands inside a
// longer run of letters.
func TestRankCountsPairedWordsInsideRuns(t *testing.T) {
	found := []Stored{{TS: 2, Text: "회의록 정리"}, {TS: 1, Text: "회의 회의록 회의실"}}
	ranked := rank(found, []string{"회의"}, nil, 0, 2)
	if ranked[0].TS != 1 {
		t.Fatalf("the message saying 회의 three times ranked %v", ranked)
	}
}
