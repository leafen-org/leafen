package app

import "strings"

// A keyword of Korean holds its morphemes (workspace_search_korean.go): a
// page holding the word as written is found as ever; one holding its
// morphemes all, not the word, is listed after those (the form tiers,
// workspace_search_tiers.go), and one holding some of them among the pages
// matching some keywords: for "꿀벌" the title "벌꿀", then a page holding
// "벌꿀" in its body, then the pages holding "벌고". A keyword's morphemes
// are kept only when
// they are other than the word: "검색" is its one morpheme, which its pairs
// find already.

// searchKoreanWordMorphemes are a keyword's morphemes, a word of Hangul
// alone, when they are other than the word itself; nil otherwise.
func searchKoreanWordMorphemes(word string) []string {
	if !searchHangulWord(word) || !searchKoreanHolds(word) {
		return nil
	}
	morphemes := searchKoreanMorphemes(word)
	if len(morphemes) == 0 || len(morphemes) == 1 && morphemes[0] == word {
		return nil
	}
	return morphemes
}

// morphemesOf are the morphemes of the word at an index of Words, nil for a
// word of none (Morphemes).
func (keywords workspaceSearchKeywords) morphemesOf(index int) []string {
	if index < 0 || index >= len(keywords.Morphemes) {
		return nil
	}
	return keywords.Morphemes[index]
}

// hasMorphemes is whether a word of the keywords holds morphemes, a page
// then found by them too.
func (keywords workspaceSearchKeywords) hasMorphemes() bool {
	for index := range keywords.Words {
		if len(keywords.morphemesOf(index)) > 0 {
			return true
		}
	}
	return false
}

// morphemeSet is a text's morphemes, read once.
func (hangul *workspaceSearchHangul) morphemeSet() map[string]bool {
	if hangul.morphemes == nil {
		hangul.morphemes = map[string]bool{}
		if searchKoreanHolds(hangul.folded) {
			for _, morpheme := range searchKoreanMorphemes(hangul.folded) {
				hangul.morphemes[morpheme] = true
			}
		}
	}
	return hangul.morphemes
}

// holdsSomeMorpheme is whether a text holds one of morphemes.
func (text workspaceSearchText) holdsSomeMorpheme(morphemes []string) bool {
	if len(morphemes) == 0 || text.hangul == nil {
		return false
	}
	held := text.hangul.morphemeSet()
	for _, morpheme := range morphemes {
		if held[morpheme] {
			return true
		}
	}
	return false
}

// formsIn is whether texts hold every keyword as written or by its forms:
// every phrase in one of them, and each word in one, or, a word of Korean,
// its morphemes all among them, as a page's row in the index holds its
// title's and its body's together.
func (keywords workspaceSearchKeywords) formsIn(read []workspaceSearchText) bool {
	if keywords.empty() {
		return false
	}
	for _, phrase := range keywords.Phrases {
		held := false
		for _, text := range read {
			held = held || text.holdsPhrase(phrase)
		}
		if !held {
			return false
		}
	}
	for index := range keywords.Words {
		held := false
		for _, text := range read {
			held = held || keywords.heldIn(text, index)
		}
		if held {
			continue
		}
		morphemes := keywords.morphemesOf(index)
		if len(morphemes) == 0 {
			return false
		}
		for _, morpheme := range morphemes {
			found := false
			for _, text := range read {
				found = found || text.hangul != nil && text.hangul.morphemeSet()[morpheme]
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// matchForms is formsIn for names, as match judges them.
func (keywords workspaceSearchKeywords) matchForms(titles ...string) bool {
	read := make([]workspaceSearchText, 0, len(titles))
	for _, title := range titles {
		read = append(read, readWorkspaceSearchText(title, true))
	}
	return keywords.formsIn(read)
}

// matchPageForms is formsIn for a page's title and body, as matchPage
// judges them.
func (keywords workspaceSearchKeywords) matchPageForms(title, body string) bool {
	read := []workspaceSearchText{readWorkspaceSearchText(title, true)}
	for line := range strings.SplitSeq(body, "\n") {
		read = append(read, readWorkspaceSearchText(line, false))
	}
	return keywords.formsIn(read)
}

// searchMorphemesTerm is a match asking morphemes, joined by AND or OR.
func searchMorphemesTerm(morphemes []string, join string) string {
	terms := make([]string, 0, len(morphemes))
	for _, morpheme := range morphemes {
		terms = append(terms, searchMorphemeTerm(morpheme))
	}
	if len(terms) == 1 {
		return terms[0]
	}
	return "(" + strings.Join(terms, " "+join+" ") + ")"
}

// searchKoreanKeywordsFound adds, to where a folded line holds the words a
// highlight looks for (workspaceSearchKeywordsFound), where it holds a word
// of Korean by its morphemes (searchKoreanWordMarks), a form of the word, not
// the word as written, unless the line holds the word's morphemes all. A
// stretch where the word is found as written is none again. `of` is where
// each folded character stands in the shown line, of `shown` characters.
func searchKoreanKeywordsFound(folded []rune, of []int, shown int, words []string, found []workspaceSearchKeywordAt) []workspaceSearchKeywordAt {
	var koreanWords []searchKoreanWordAt
	for index, keyword := range words {
		wanted := searchKoreanWanted(keyword)
		if len(wanted) == 0 {
			continue
		}
		if koreanWords == nil {
			koreanWords = searchKoreanWordsIn(folded)
		}
		places, held := [][2]int{}, map[string]bool{}
		for _, word := range koreanWords {
			for _, mark := range searchKoreanWordMarks(string(folded[word.start:word.end]), wanted, held) {
				places = append(places, [2]int{word.start + mark[0], word.start + mark[1]})
			}
		}
		loose := len(held) < len(wanted)
	places:
		for _, place := range places {
			at := [2]int{of[place[0]], shown}
			if place[1] < len(folded) {
				at[1] = of[place[1]]
			}
			for _, other := range found {
				if other.word == index && other.place[0] < at[1] && at[0] < other.place[1] {
					continue places
				}
			}
			found = append(found, workspaceSearchKeywordAt{place: at, word: index, loose: loose})
		}
	}
	return found
}

// searchKoreanWanted is a keyword's morphemes as a set, none for a keyword
// of none.
func searchKoreanWanted(keyword string) map[string]bool {
	morphemes := searchKoreanWordMorphemes(keyword)
	if len(morphemes) == 0 {
		return nil
	}
	wanted := make(map[string]bool, len(morphemes))
	for _, morpheme := range morphemes {
		wanted[morpheme] = true
	}
	return wanted
}

// searchKoreanWordMarks are where a word of Korean, folded, holds some of
// the morphemes wanted, in its characters: each stretch of it read as one of
// them, stretches side by side one — "벌꿀" whole for "꿀벌", "[벌]고" for
// "벌꿀", "[얼마]를 [벌]고" for "꿀벌얼마를벌었다". The morphemes found go in
// held.
func searchKoreanWordMarks(word string, wanted, held map[string]bool) [][2]int {
	marks := [][2]int{}
	for _, span := range searchKoreanSpans(word) {
		hit := false
		for _, morpheme := range span.morphemes {
			if wanted[morpheme] {
				hit, held[morpheme] = true, true
			}
		}
		if !hit {
			continue
		}
		if last := len(marks) - 1; last >= 0 && marks[last][1] == span.start {
			marks[last][1] = span.end
		} else {
			marks = append(marks, [2]int{span.start, span.end})
		}
	}
	return marks
}

// workspaceSearchForms are where texts hold the keywords' words of Korean by
// their morphemes, for the window to mark them, which reads no morphemes
// itself (searchMarks.ts): for each keyword holding morphemes, each word of
// Korean of the texts holding some, as written folded, and its marks
// (searchKoreanWordMarks). None when no keyword holds morphemes.
func workspaceSearchForms(plainQuery string, texts ...string) map[string]map[string][][2]int {
	var forms map[string]map[string][][2]int
	for _, keyword := range workspaceSearchHighlightWords(plainQuery) {
		wanted := searchKoreanWanted(keyword)
		if len(wanted) == 0 {
			continue
		}
		for _, text := range texts {
			if !searchKoreanHolds(text) {
				continue
			}
			runes := []rune(foldSearchText(text))
			for _, at := range searchKoreanWordsIn(runes) {
				word := string(runes[at.start:at.end])
				if _, known := forms[keyword][word]; known {
					continue
				}
				marks := searchKoreanWordMarks(word, wanted, map[string]bool{})
				if len(marks) == 0 {
					continue
				}
				if forms == nil {
					forms = map[string]map[string][][2]int{}
				}
				if forms[keyword] == nil {
					forms[keyword] = map[string][][2]int{}
				}
				forms[keyword][word] = marks
			}
		}
	}
	return forms
}

// markWorkspaceSearchForms gives each result where its title, line and
// names hold the keywords' words of Korean by their morphemes.
func markWorkspaceSearchForms(plainQuery string, results []workspaceSearchResult) {
	if !searchKoreanHolds(plainQuery) {
		return
	}
	for index := range results {
		result := &results[index]
		texts := []string{result.Page.Title, result.Preview}
		if result.Database != nil {
			for _, source := range result.Database.Sources {
				texts = append(texts, source.Title)
			}
		}
		result.Forms = workspaceSearchForms(plainQuery, texts...)
	}
}
