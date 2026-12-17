package app

import (
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/searchengine"
)

// The documents' search reads text and asks its index with the search
// engine the services beside the documents share (internal/searchengine):
// folding, words and their pairs, the morphemes of Korean, English stems,
// a word's terms in a match, and the index's tokenizer. The documents keep
// their own index (leafen_search_pages_fts), their keywords' syntax, the
// order they list pages in, and who may see what. Below are the documents'
// names for the engine's parts.

func foldSearchText(value string) string    { return searchengine.Fold(value) }
func foldSearchLetters(value string) string { return searchengine.FoldLetters(value) }

func workspaceSearchWords(text string) []string { return searchengine.Words(text) }
func searchPairedScript(r rune) bool            { return searchengine.PairedScript(r) }
func searchPairedWord(word string) bool         { return searchengine.PairedWord(word) }
func searchHangulWord(word string) bool         { return searchengine.HangulWord(word) }
func searchHangulJoined(text string) []string   { return searchengine.HangulJoined(text) }
func searchWordParts(word string) []string      { return searchengine.WordParts(word) }
func searchWordStems(word string) []string      { return searchengine.WordStems(word) }
func searchTextGrams(text string) string        { return searchengine.Grams(text) }
func searchHangulRunsIn(text []rune) []searchHangulRun {
	return searchengine.HangulRuns(text)
}

// searchHangulRun is a run of Hangul on a line (searchengine.HangulRun).
type searchHangulRun = searchengine.HangulRun

func searchLineGrams(grams *strings.Builder, line string, run []string) []string {
	return searchengine.LineGrams(grams, line, run)
}

func searchWordTerm(word string) string          { return searchengine.Term(word) }
func searchWordLooseTerm(word string) string     { return searchengine.LooseTerm(word) }
func searchWordWholeTerm(word string) string     { return searchengine.WholeTerm(word) }
func searchWordStartTerm(word string) string     { return searchengine.StartTerm(word) }
func searchOrderedPairsTerm(term string) string  { return searchengine.OrderedPairsTerm(term) }
func searchNumberWord(word string) bool          { return searchengine.NumberWord(word) }
func searchMorphemeTerm(morpheme string) string  { return searchengine.MorphemeTerm(morpheme) }
func searchKoreanHolds(text string) bool         { return searchengine.KoreanHolds(text) }
func searchKoreanMorphemes(text string) []string { return searchengine.KoreanMorphemes(text) }
func searchKoreanWordMorphemes(word string) []string {
	return searchengine.KeywordMorphemes(word)
}
func searchMorphemesTerm(morphemes []string, join string) string {
	return searchengine.MorphemesTerm(morphemes, join)
}
func searchKoreanReadingWithin(from, to time.Time) time.Duration {
	return searchengine.KoreanReadingWithin(from, to)
}

func englishStem(word string) string           { return searchengine.EnglishStem(word) }
func searchEnglishWord(word string) bool       { return searchengine.EnglishWord(word) }
func searchEnglishStemRoot(word string) string { return searchengine.EnglishStemRoot(word) }
func searchEnglishStemEqual(held, keyword, stem string) bool {
	return searchengine.EnglishStemEqual(held, keyword, stem)
}

// warmSearchKorean reads the Korean dictionary as the server starts, in the
// background, when a title in the index holds Hangul: a first search of
// Korean then doesn't wait for it. A server with none reads it when a page
// or a search first holds some.
func warmSearchKorean(app core.App) {
	holds := 0
	// dropped read: only reads the dictionary ahead; unread, it is read at its first use
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_search_pages}} WHERE [[title_folded]] GLOB {:hangul})`).
		Bind(dbx.Params{"hangul": "*[가-힣]*"}).Row(&holds); err != nil || holds == 0 {
		return
	}
	searchengine.LoadKorean()
}
