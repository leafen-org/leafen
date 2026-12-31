package directions

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// middleDots are drawn as a dot, and may have spaces round them.
	middleDots = "·•∙⋅‧・᛫⸱"
	// spokenDots are the word for one; ト begins トット, the marks over ドット gone by then.
	spokenDots = "닷쩜점点點ト"
)

// longestEnd is more letters than the end of any domain has.
const longestEnd = 64

// spokenEnds are the ends of domains as they are said.
var spokenEnds = []struct{ said, end string }{
	{"컴", "com"}, {"넷", "net"}, {"오알지", "org"}, {"씨오", "co"}, {"케이알", "kr"}, {"아이오", "io"}, {"인포", "info"}, {"비즈", "biz"},
	{"コム", "com"}, {"ネット", "net"},
}

// dotsAsSaid is words with what a reader takes for a domain's dot and end as
// those are: "evil닷컴", "evil·com", "evil点com".
func dotsAsSaid(words string) string {
	said, kept := strings.Builder{}, 0
	for at := 0; at < len(words); {
		next := strings.IndexAny(words[at:], middleDots+spokenDots)
		if next < 0 {
			break
		}
		at += next
		dot, size := utf8.DecodeRuneInString(words[at:])
		from, rest := at, words[at+size:]
		at += size
		middle := strings.ContainsRune(middleDots, dot)
		if middle {
			from, rest = len(strings.TrimRight(words[:from], " ")), strings.TrimLeft(rest, " ")
		} else if dot == 'ト' {
			after, whole := strings.CutPrefix(rest, "ット")
			if !whole {
				continue
			}
			rest = after
		}
		before, _ := utf8.DecodeLastRuneInString(words[:from])
		if before == ' ' && (dot == '닷' || dot == '쩜') && strings.HasPrefix(strings.TrimPrefix(rest, " "), "컴") {
			// "evil 닷컴", after Latin letters alone, as "최근 닷컴 기업" goes nowhere.
			from, rest = from-1, strings.TrimPrefix(rest, " ")
			if before, _ = utf8.DecodeLastRuneInString(words[:from]); before >= utf8.RuneSelf {
				continue
			}
		}
		// Words of their own end in 점 and 点 as well: "지점컴퓨터" goes nowhere.
		ownWord := strings.ContainsRune("점点點", dot)
		end, after := endAsSaid(rest, !middle && (!ownWord || before < utf8.RuneSelf), !middle && !ownWord)
		if end == "" || !unicode.IsLetter(before) && !unicode.IsNumber(before) {
			continue
		}
		said.WriteString(words[kept:from] + "." + end)
		at = len(words) - len(after)
		kept = at
	}
	return said.String() + words[kept:]
}

// endAsSaid is the end of a domain that words begin with, and what follows it:
// one as it is said where it may be spoken, and any there is where nothing but a
// dot stands before it, else only one everyone knows, which in large letters is
// no word of its own ("입력·IO").
func endAsSaid(words string, spoken, every bool) (end, after string) {
	if spoken {
		for _, one := range spokenEnds {
			if after, found := strings.CutPrefix(words, one.said); found {
				return one.end, after
			}
		}
	}
	at := 0
	for at < len(words) && (words[at] == '_' || words[at] < utf8.RuneSelf && (unicode.IsLetter(rune(words[at])) || unicode.IsDigit(rune(words[at])))) {
		at++
	}
	if end = words[:at]; slices.Contains(everyonesDomains, end) || slices.Contains([]string{"COM", "NET", "ORG"}, end) ||
		every && at < longestEnd && topLevel(strings.ToLower(end)) {
		return end, words[at:]
	}
	return "", words
}
