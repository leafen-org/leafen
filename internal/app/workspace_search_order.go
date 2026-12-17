package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceSearchMatch is a search's keywords (workspace_search_keywords.go)
// as the index asks them (workspace_search_chunks.go): Exact over a title,
// Loose over a page's row, whose body words and pairs have no order, and
// Ordered, the terms whose words or pairs must stand in order, checked in the
// title or the chunks of a page Loose found.
type workspaceSearchMatch struct {
	Keywords workspaceSearchKeywords
	Exact    string
	Loose    string
	Ordered  []string
	// Any is Loose's terms each on its own, which a result's passage is
	// picked around, and AnyTerms those terms.
	Any      string
	AnyTerms []string
	// Some is the pages holding every phrase and some of the other words,
	// with those holding all; none when a page can't match only some. A
	// word before the last typed is held whole there (searchWordWholeTerm).
	// SomeTitle is those whose titles hold them.
	Some      string
	SomeTitle string
	// SomeTitleTerms and SomeLooseTerms are TitleTerms and LooseTerms as the
	// pages matching some hold them, a word before the last typed whole: a
	// page under a title holding one is found by its path (workspace_search_path.go).
	SomeTitleTerms []string
	SomeLooseTerms []string
	// LooseTerms are Loose's terms, a keyword each, which a page whose words
	// are apart is asked one at a time (workspace_search_apart.go).
	LooseTerms []string
	// TitleTerms are Exact's terms, a keyword each in LooseTerms' order, the
	// phrases first: a title holding one, the pages under it are found by
	// their path holding it (workspace_search_path.go).
	TitleTerms []string
	Phrases    int
	// Joined are the keywords' joined runs (workspaceSearchKeywords.Joined),
	// each as a phrase of whole words in order (workspace_search_joined.go).
	Joined []string
	// Every is the pages holding every keyword: Loose, or a title holding
	// them, the last number typed as the start of one of its words
	// (workspaceSearchKeywords.TitleStart), which Loose doesn't find.
	Every string
	// FormExact and FormLoose are Exact and Loose with a word of Korean held
	// by its morphemes all as well (workspace_search_korean_keywords.go),
	// FormLooseTerms Loose's terms so, a morpheme each: none when no word
	// holds morphemes. OrderedForms are, for each of Ordered, the morphemes
	// a page holding them all holds it by, none for a phrase.
	FormExact      string
	FormLoose      string
	FormLooseTerms []string
	OrderedForms   [][]string
}

// workspaceSearchTitleColumns is where the index holds a page's title: its
// words (title) and what the index adds for them (grams — a page's row holds
// its title's, its body's being in its chunks: workspace_search_projection.go),
// the pairs of a paired script among them. A title is matched there, so a word
// of such a script inside a longer run of the title ("かな" in "漢字かな") is
// the title's, as the keywords' own check holds it (holdsWord), listed above
// the pages holding it in their bodies.
const workspaceSearchTitleColumns = "{title grams}"

// workspaceSearchTitleMatch is a match expression asked of titles alone.
func workspaceSearchTitleMatch(expression string) string {
	return workspaceSearchTitleColumns + " : (" + expression + ")"
}

// workspaceSearchMatchFor reads keywords: every word as the start of a word,
// and a phrase in double quotes as exactly those words in that order. A
// phrase is ordered, even of one word: it is the
// words of a title and a body, not the parts and pairs the index adds
// (internal/searchengine), which a page's row holds with its body's
// words — no "Tarvo4291" is found by "tarvo" in quotes.
func workspaceSearchMatchFor(query string) workspaceSearchMatch {
	keywords := readWorkspaceSearchKeywords(query)
	match := workspaceSearchMatch{Keywords: keywords}
	exact, phrases, words, ordered := []string{}, []string{}, []string{}, []string{}
	someTitle, someLoose := []string{}, []string{}
	formExact, formLoose, orderedForms, anyMorphemes := []string{}, []string{}, [][]string{}, []string{}
	for _, phrase := range keywords.Phrases {
		exact = append(exact, `"`+strings.Join(phrase, " ")+`"`)
		each := make([]string, 0, len(phrase))
		for _, word := range phrase {
			each = append(each, `"`+word+`"`)
		}
		phrases = append(phrases, "{title body} : ("+strings.Join(each, " AND ")+")")
		ordered = append(ordered, `"`+strings.Join(phrase, " ")+`"`)
		someTitle, someLoose = append(someTitle, exact[len(exact)-1]), append(someLoose, phrases[len(phrases)-1])
		formExact, formLoose, orderedForms = append(formExact, exact[len(exact)-1]), append(formLoose, phrases[len(phrases)-1]), append(orderedForms, nil)
	}
	for index, word := range keywords.Words {
		term, looseTerm := searchWordTerm(word), searchWordLooseTerm(word)
		// A part before its word's last is held whole (partWhole).
		if keywords.partWhole(index) {
			term = searchWordWholeTerm(word)
			looseTerm = term
		}
		exact, words = append(exact, term), append(words, looseTerm)
		morphemes := keywords.morphemesOf(index)
		if looseTerm != term {
			ordered, orderedForms = append(ordered, term), append(orderedForms, morphemes)
		}
		// A word of keywords written as a database item's ID is held by the
		// ID's own word too, which the item's text alone holds
		// (database_unique_id_search.go); each word of the ID asking it, a
		// page holding the ID holds them all.
		if id := keywords.uniqueID(index); id != "" {
			words[len(words)-1] = "(" + looseTerm + " OR " + id + ")"
		}
		// A title holds the last number typed as the start of a word too.
		if keywords.titleStarts(index) {
			exact[len(exact)-1] = searchWordStartTerm(word)
		}
		if keywords.someWhole(index) {
			term = searchWordWholeTerm(word)
			someTitle, someLoose = append(someTitle, term), append(someLoose, term)
		} else {
			someTitle, someLoose = append(someTitle, exact[len(exact)-1]), append(someLoose, looseTerm)
		}
		// A word of Korean is held by its morphemes all as well, and among
		// the pages matching some by any of them.
		if len(morphemes) == 0 {
			formExact, formLoose = append(formExact, exact[len(exact)-1]), append(formLoose, words[len(words)-1])
			continue
		}
		formExact = append(formExact, "("+exact[len(exact)-1]+" OR "+searchMorphemesTerm(morphemes, "AND")+")")
		for _, morpheme := range morphemes {
			formLoose = append(formLoose, "("+words[len(words)-1]+" OR "+searchMorphemeTerm(morpheme)+")")
		}
		anyOf := searchMorphemesTerm(morphemes, "OR")
		someTitle[len(someTitle)-1] = "(" + someTitle[len(someTitle)-1] + " OR " + anyOf + ")"
		someLoose[len(someLoose)-1] = "(" + someLoose[len(someLoose)-1] + " OR " + anyOf + ")"
		anyMorphemes = append(anyMorphemes, anyOf)
	}
	loose := append(append([]string{}, phrases...), words...)
	match.Exact, match.Loose, match.Ordered = strings.Join(exact, " AND "), strings.Join(loose, " AND "), ordered
	match.Every = match.Loose
	if keywords.TitleStart != "" {
		match.Every = "(" + match.Loose + ") OR " + workspaceSearchTitleMatch(match.Exact)
	}
	match.TitleTerms, match.Phrases = exact, len(phrases)
	match.Joined = keywords.joinedPhrases()
	match.AnyTerms = append(append([]string{}, loose...), anyMorphemes...)
	match.Any, match.LooseTerms = strings.Join(match.AnyTerms, " OR "), loose
	if keywords.hasMorphemes() {
		match.FormExact, match.FormLooseTerms = strings.Join(formExact, " AND "), formLoose
		match.FormLoose, match.OrderedForms = strings.Join(formLoose, " AND "), orderedForms
	}
	if keywords.matchesSome() {
		match.SomeTitleTerms, match.SomeLooseTerms = someTitle, someLoose
		match.Some = "(" + strings.Join(someLoose[len(phrases):], " OR ") + ")"
		// A title is matched as the title tier matches it, its words whole
		// or as their start, a word before the last typed whole.
		match.SomeTitle = "(" + strings.Join(someTitle[len(phrases):], " OR ") + ")"
		if len(phrases) > 0 {
			match.Some = strings.Join(phrases, " AND ") + " AND " + match.Some
			match.SomeTitle = strings.Join(exact[:len(phrases)], " AND ") + " AND " + match.SomeTitle
		}
		match.SomeTitle = workspaceSearchTitleMatch(match.SomeTitle)
	}
	return match
}

// joinedOf is how workspaceSearchMatchFor joins an expression of a match out
// of its terms, for a search reading each term's rows once
// (workspace_search_row_sets.go): a row holds every term of all, and one of
// some when there are some, or else holds or; joined is false for any other
// expression, read as it is.
func (match workspaceSearchMatch) joinedOf(expression string) (all, some []string, or string, joined bool) {
	switch {
	case expression == "":
	case expression == match.Loose:
		return match.LooseTerms, nil, "", true
	case expression == match.Every:
		return match.LooseTerms, nil, workspaceSearchTitleMatch(match.Exact), true
	case expression == match.Some && match.Phrases <= len(match.SomeLooseTerms):
		return match.SomeLooseTerms[:match.Phrases], match.SomeLooseTerms[match.Phrases:], "", true
	case expression == match.FormLoose:
		return match.FormLooseTerms, nil, "", true
	}
	return nil, nil, "", false
}

// workspaceSearchOrderedPhrase is whether an ordered term is a phrase's,
// which a page matching only some keywords holds too; a word's pairs are
// in parentheses (searchWordTerm).
func workspaceSearchOrderedPhrase(term string) bool {
	return strings.HasPrefix(term, `"`)
}

// workspaceSearchOrderedPhraseWords are a phrase's words as its ordered term
// writes them (workspaceSearchMatchFor), none for a word's pairs.
func workspaceSearchOrderedPhraseWords(term string) []string {
	if !workspaceSearchOrderedPhrase(term) {
		return nil
	}
	return strings.Fields(strings.Trim(term, `"`))
}

// workspaceSearchOrderTogetherRunes is the longest page the order check asks
// with others in one look, about 16 chunks: its matching chunks all come
// back. A longer page is asked alone, the look stopping at its first.
const workspaceSearchOrderTogetherRunes = 32 << 10

// workspaceSearchKeepOrdered keeps, of matches Loose found, the pages whose
// ordered terms stand in order: in the title or the chunks of a page, or in
// the row of one indexed before chunks. A tiered search's title tiers
// already matched the title exactly; a page matching only some keywords
// holds every phrase in order, whichever words it holds.
func workspaceSearchKeepOrdered(
	app core.App, workspaceID string, ordered []string, candidates []workspaceSearchCandidate, tiered bool,
) ([]workspaceSearchCandidate, error) {
	return workspaceSearchKeepOrderedForms(app, workspaceID, ordered, nil, candidates, tiered)
}

// workspaceSearchKeepOrderedForms is workspaceSearchKeepOrdered with, for
// each ordered term, the morphemes a page holding them all holds it by
// (OrderedForms), wherever in its rows: a word of Korean held so needs no
// order.
func workspaceSearchKeepOrderedForms(
	app core.App, workspaceID string, ordered []string, forms [][]string, candidates []workspaceSearchCandidate, tiered bool,
) ([]workspaceSearchCandidate, error) {
	if len(ordered) == 0 || len(candidates) == 0 {
		return candidates, nil
	}
	phrases := 0
	for _, term := range ordered {
		if workspaceSearchOrderedPhrase(term) {
			phrases++
		}
	}
	// A page found by its path holds no keyword of its own to ask.
	asks := func(candidate workspaceSearchCandidate) bool {
		switch tier := candidate.tier(tiered); {
		case tier == workspaceSearchTierPath || tier == workspaceSearchTierSomePath:
			return false
		case workspaceSearchSomeTier(tier):
			return phrases > 0
		default:
			return !tiered || tier == workspaceSearchTierBody || tier == workspaceSearchTierBodyJoined || tier == workspaceSearchTierFormBody
		}
	}
	asked := []string{}
	for _, candidate := range candidates {
		if asks(candidate) {
			asked = append(asked, candidate.PageID)
		}
	}
	if len(asked) == 0 {
		return candidates, nil
	}
	encoded, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		PageID    string `db:"page_id"`
		Chunked   bool   `db:"chunked"`
		BodyRunes int    `db:"body_runes"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[page_id]], [[chunked]], [[body_runes]] FROM {{leafen_search_pages}} WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	// A page of a few chunks is asked with the others like it at once; a
	// longer one alone, the look stopping at its first chunk.
	chunkedPages, shortPages, longPages, wholePages := []string{}, []string{}, []string{}, []string{}
	for _, row := range rows {
		switch {
		case !row.Chunked:
			wholePages = append(wholePages, row.PageID)
		case row.BodyRunes > workspaceSearchOrderTogetherRunes:
			chunkedPages, longPages = append(chunkedPages, row.PageID), append(longPages, row.PageID)
		default:
			chunkedPages, shortPages = append(chunkedPages, row.PageID), append(shortPages, row.PageID)
		}
	}
	holds, holdsPhrases := map[string]int{}, map[string]int{}
	for index, term := range ordered {
		found := map[string]bool{}
		if index < len(forms) && len(forms[index]) > 0 {
			held, err := workspaceSearchPagesHoldingMorphemes(app, asked, forms[index])
			if err != nil {
				return nil, err
			}
			for id := range held {
				found[id] = true
			}
		}
		// A phrase of words is held in a line of a body
		// (workspace_search_line_phrases.go): the rows the index finds holding
		// it are read again, line by line.
		phrase := workspaceSearchOrderedPhraseWords(term)
		lines := []workspaceSearchFoundRow{}
		read := func(query string, match string, inLine bool) error {
			rows := []workspaceSearchFoundRow{}
			if err := app.DB().NewQuery(query).Bind(dbx.Params{"match": match}).All(&rows); err != nil {
				return err
			}
			for _, row := range rows {
				if inLine && len(phrase) > 1 {
					lines = append(lines, row)
				} else {
					found[row.PageID] = true
				}
			}
			return nil
		}
		// A phrase is whole words: the title and the body, not the parts
		// and pairs the index adds beside them (internal/searchengine).
		wholeColumns, titleColumns, bodyColumns := "", "{title grams}", "{body grams}"
		if workspaceSearchOrderedPhrase(term) {
			wholeColumns, titleColumns, bodyColumns = "{title body}", "title", "body"
		}
		const pageRows = `SELECT [[projection]].[[page_id]], [[fts]].[[rowid]] AS [[row]] FROM {{leafen_search_pages_fts}} [[fts]]
			CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
				ON [[projection]].[[fts_row]] = [[fts]].[[rowid]]
			WHERE {{leafen_search_pages_fts}} MATCH {:match}`
		const chunkRows = `SELECT [[chunk]].[[page_id]], [[fts]].[[rowid]] AS [[row]] FROM {{leafen_search_pages_fts}} [[fts]]
			CROSS JOIN {{leafen_search_chunks}} [[chunk]] ON [[chunk]].[[fts_row]] = [[fts]].[[rowid]]
			WHERE {{leafen_search_pages_fts}} MATCH {:match}`
		if len(wholePages) > 0 {
			if err := read(pageRows, workspaceSearchScopedMatch(workspaceID, workspaceSearchPagesMatch(searchPageTerms(wholePages, workspaceSearchPageToken), wholeColumns+" : ("+term+")")), true); err != nil {
				return nil, err
			}
		}
		if len(chunkedPages) > 0 {
			if err := read(pageRows, workspaceSearchScopedMatch(workspaceID,
				workspaceSearchPagesMatch(searchPageTerms(chunkedPages, workspaceSearchPageToken), titleColumns+" : ("+term+")")), false); err != nil {
				return nil, err
			}
			// Whether a page has a chunk holding the term (2026-10-19: one
			// look over every page took back every matching chunk, 468 on a
			// page typed into for hours): the short pages together, a long
			// one alone, stopping at its first. A chunk's row in the index
			// goes with the chunk, so the index alone answers; chunks are
			// indexed in pairs, so the pairs alone ask it, without the start
			// of the word every look would expand. A phrase's chunks are
			// read for it in a line, a long page's too.
			chunkScope := workspaceSearchFTSTerm("workspace_token", workspaceSearchChunkScopeToken(workspaceID))
			pairs := searchOrderedPairsTerm(term)
			if len(shortPages) > 0 {
				if err := read(chunkRows,
					chunkScope+" AND ("+workspaceSearchPagesMatch(searchPageTerms(shortPages, workspaceSearchChunkPageToken), bodyColumns+" : ("+pairs+")")+")", true); err != nil {
					return nil, err
				}
			}
			for _, pageID := range longPages {
				if found[pageID] {
					continue
				}
				match := chunkScope + " AND (" + workspaceSearchPagesMatch(searchPageTerms([]string{pageID}, workspaceSearchChunkPageToken), bodyColumns+" : ("+pairs+")") + ")"
				if len(phrase) > 1 {
					if err := read(chunkRows, match, true); err != nil {
						return nil, err
					}
					continue
				}
				holds := 0
				if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_search_pages_fts}} WHERE {{leafen_search_pages_fts}} MATCH {:match} LIMIT 1)`).
					Bind(dbx.Params{"match": match}).Row(&holds); err != nil {
					return nil, err
				}
				if holds == 1 {
					found[pageID] = true
				}
			}
		}
		lines = slices.DeleteFunc(lines, func(row workspaceSearchFoundRow) bool { return found[row.PageID] })
		inLine, err := workspaceSearchRowsHoldInALine(app, lines, [][]string{phrase}, false)
		if err != nil {
			return nil, err
		}
		for id := range inLine {
			found[id] = true
		}
		for id := range found {
			holds[id]++
			if workspaceSearchOrderedPhrase(term) {
				holdsPhrases[id]++
			}
		}
	}
	kept := make([]workspaceSearchCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		switch {
		case !asks(candidate):
		case workspaceSearchSomeTier(candidate.tier(tiered)):
			if holdsPhrases[candidate.PageID] != phrases {
				continue
			}
		case holds[candidate.PageID] != len(ordered):
			continue
		}
		kept = append(kept, candidate)
	}
	return kept, nil
}

func searchPageTerms(pageIDs []string, token func(string) string) []string {
	terms := make([]string, 0, len(pageIDs))
	for _, id := range pageIDs {
		terms = append(terms, workspaceSearchFTSTerm("page_token", token(id)))
	}
	return terms
}
