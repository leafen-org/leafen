package app

import (
	"maps"
	"slices"
	"strings"
	"unicode"
)

// A name an operation doesn't read is one of two things. One is plainly
// meant for a name it does read and wasn't given — conditions for filters,
// expires for expiresAt, single_use for singleUse, restrictd for restricted —
// and leaving it out does something else than was asked: a query answers
// every row, a link never expires, a member reaches everything. The other
// asks nothing of the operation: a note of the sender's own, a field of what
// it read sent back with the rest. The first is told apart here, so that it
// can be refused where the second has always gone on
// (api_agent_unknown_fields.go, database_query_names.go).

// misnamedFields are the names operations give what narrows or orders what
// they answer or change, beside the names other APIs give the same.
var misnamedFields = []struct{ asked, reads []string }{
	{asked: []string{"filter", "filters", "filterby", "filtergroup", "quickfilter", "quickfilters", "where", "condition", "conditions", "criteria"},
		reads: []string{"filter", "filters", "filtergroup", "where", "conditions", "pagefilter"}},
	{asked: []string{"sort", "sorts", "sortby", "order", "orders", "orderby", "ordering"}, reads: []string{"sort", "sorts", "sortby", "order", "orderby"}},
	{asked: []string{"search", "searchtext", "searchquery", "query", "q", "keyword", "keywords", "term"}, reads: []string{"search", "query", "q"}},
	{asked: []string{"since", "from", "after", "start", "startdate", "begin"}, reads: []string{"since"}},
	{asked: []string{"until", "to", "before", "end", "enddate"}, reads: []string{"until"}},
	{asked: misnamedArchived, reads: []string{"archivescope"}},
	{asked: []string{"op", "operation", "comparator", "comparison"}, reads: []string{"operator"}},
	{asked: []string{"val"}, reads: []string{"value"}},
}

var misnamedArchived = []string{"archived", "onlyarchived", "includearchived"}

// namesAsked are the names of an object that ask something, sorted. One held
// empty — a filter of null, a list of none, a search of no letters — asks
// for what the operation does without it, so it is neither meant for a name
// that is read nor given in the place of one; and what isn't archived is what
// a query answers unasked.
func namesAsked(object map[string]any) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(object)), func(name string) bool {
		switch held := object[name].(type) {
		case nil:
			return true
		case string:
			return held == ""
		case []any:
			return len(held) == 0
		case map[string]any:
			return len(held) == 0
		case bool:
			return !held && falseAsksNothing(name)
		}
		return false
	})
}

// falseAsksNothing is whether a name held false asks for what is done without it.
func falseAsksNothing(name string) bool {
	return slices.Contains(misnamedArchived, fieldPlain(name))
}

// misnamedField is the name of reads that name is plainly meant for, or "".
// given tells a name the request also gave: nothing is meant for that one.
func misnamedField(name string, reads []string, given func(string) bool) string {
	words := fieldWords(name)
	joined := strings.Join(words, "")
	if joined == "" {
		return ""
	}
	left := make([]string, 0, len(reads))
	for _, read := range reads {
		if !given(read) {
			left = append(left, read)
		}
	}
	// The same words, in one or many or with another join, the name cut short
	// by its last word — view for viewId, expires for expiresAt — or with an
	// id to it the name read has none of: actorId for actor.
	for _, read := range left {
		of := fieldWords(read)
		if joined == strings.Join(of, "") ||
			len(joined) >= 3 && len(of) == len(words)+1 && slices.Equal(of[:len(words)], words) ||
			len(words) == len(of)+1 && words[len(of)] == "id" && slices.Equal(words[:len(of)], of) {
			return read
		}
	}
	plain := fieldPlain(name)
	for _, kind := range misnamedFields {
		if !slices.Contains(kind.asked, plain) {
			continue
		}
		for _, read := range left {
			if slices.Contains(kind.reads, fieldPlain(read)) {
				return read
			}
		}
	}
	// A letter wrong, missing, added or out of its place, or an ending left
	// off: filterGruop, restrict for restricted.
	for _, read := range left {
		other := fieldPlain(read)
		if min(len(plain), len(other)) < 5 {
			continue
		}
		longer, shorter := max(len(plain), len(other)), min(len(plain), len(other))
		if oneLetterApart(plain, other) || longer-shorter <= 2 && len(fieldWords(read)) == len(words) &&
			(strings.HasPrefix(plain, other) || strings.HasPrefix(other, plain)) {
			return read
		}
	}
	return ""
}

var fieldJoins = strings.NewReplacer("_", "", "-", "")

// fieldPlain is a name in small letters without what joins its words.
func fieldPlain(name string) string {
	return fieldJoins.Replace(strings.ToLower(name))
}

// fieldWords are a name's words — userIds, user_ids and user-id alike — in
// small letters, each as one of what it names.
func fieldWords(name string) []string {
	words, word, letters := []string{}, []rune{}, []rune(name)
	end := func() {
		if len(word) == 0 {
			return
		}
		one := strings.ToLower(string(word))
		if len(one) > 3 && strings.HasSuffix(one, "s") && !strings.HasSuffix(one, "ss") || one == "ids" {
			one = strings.TrimSuffix(one, "s")
		}
		words, word = append(words, one), word[:0]
	}
	for index, letter := range letters {
		if !unicode.IsLetter(letter) && !unicode.IsDigit(letter) {
			end()
			continue
		}
		if index > 0 && unicode.IsUpper(letter) && (!unicode.IsUpper(letters[index-1]) || index+1 < len(letters) && unicode.IsLower(letters[index+1])) {
			end()
		}
		word = append(word, letter)
	}
	end()
	return words
}

// oneLetterApart tells two names that differ by one letter — another, one
// more or one less — or by two beside each other changed about.
func oneLetterApart(one, other string) bool {
	if len(one) > len(other) {
		one, other = other, one
	}
	at := 0
	for at < len(one) && one[at] == other[at] {
		at++
	}
	switch len(other) - len(one) {
	case 0:
		return at == len(one) || one[at+1:] == other[at+1:] ||
			at+1 < len(one) && one[at] == other[at+1] && one[at+1] == other[at] && one[at+2:] == other[at+2:]
	case 1:
		return one[at:] == other[at+1:]
	}
	return false
}
