package app

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/koreanparticles"
)

// What one of Leafen's own notices says is kept as which line of the catalog
// it is and what stands in it (saidWords), beside its words in the account's
// language: the inbox says it in the language of its screen, so an import's end
// that came in Korean reads in Japanese once the screen does, and a push, a
// mail or an agent says it in the account's language of that moment. The lines
// are web's updatesPanel.json (said), whose Korean and English the server has
// too (scripts/generate-notice-words.mjs). A notice kept before this, and one
// of a line the screen doesn't know, reads as its words were kept.

// saidLineWords is a line's words, one its English for a count of one.
type saidLineWords struct{ ko, en, one string }

// saidText is a name or an address in a line, as it is in every language.
func saidText(text string) saidWords { return saidWords{Text: text} }

// saidCount is a count in a line.
func saidCount(count int) saidWords { return saidWords{Count: &count} }

// saidDay is a day in a line, by its own zone's calendar; with its time of day
// where timed.
func saidDay(day time.Time, timed bool) saidWords {
	return saidWords{Day: day.UnixMilli(), Zone: day.Location().String(), Timed: timed}
}

// saidSentences is sentences one after another, those that say nothing left out.
func saidSentences(sentences ...saidWords) saidWords {
	return saidJoined(saysAfter, sentences)
}

// saidBeside is words beside one another ("macOS · Chrome"), those that say
// nothing left out.
func saidBeside(words ...saidWords) saidWords {
	return saidJoined(saysBeside, words)
}

func saidJoined(join func(first, then saidWords) saidWords, parts []saidWords) saidWords {
	joined := saidWords{}
	for _, part := range parts {
		switch {
		case part.nothing():
		case joined.nothing():
			joined = part
		default:
			joined = join(joined, part)
		}
	}
	return joined
}

func (words saidWords) nothing() bool {
	return words.Key == "" && words.Text == "" && words.Count == nil && words.Day == 0
}

// in is the words in the server's Korean or English.
func (words saidWords) in(language string) string {
	switch {
	case words.Key != "":
		return words.line(language)
	case words.Count != nil:
		return strconv.Itoa(*words.Count)
	case words.Day != 0:
		return words.day(language)
	}
	return words.Text
}

func (words saidWords) line(language string) string {
	kept := saidCatalog[words.Key]
	said := kept.en
	if language == accountLanguageKo {
		said = kept.ko
	} else if count := words.Of["count"].Count; kept.one != "" && count != nil && *count == 1 {
		said = kept.one
	}
	// Filled in one pass, so a name that reads as a place stays a name; what
	// follows a name has the particle that fits it.
	filled, name := strings.Builder{}, ""
	for {
		after, rest, more := strings.Cut(said, "{{")
		filled.WriteString(koreanparticles.After(name, after))
		if !more {
			return filled.String()
		}
		place, next, _ := strings.Cut(rest, "}}")
		name = "{{" + place + "}}"
		if value, given := words.Of[place]; given {
			name = value.in(language)
		}
		filled.WriteString(name)
		said = next
	}
}

// day is the words' day as the server writes one: "2026년 8월 9일 오후 3:05",
// "August 9, 2026 3:05 PM".
func (words saidWords) day(language string) string {
	location, err := time.LoadLocation(words.Zone)
	if err != nil {
		location = time.UTC
	}
	day := time.UnixMilli(words.Day).In(location)
	if language != accountLanguageKo {
		if words.Timed {
			return day.Format("January 2, 2006 3:04 PM")
		}
		return day.Format("January 2, 2006")
	}
	said := day.Format("2006년 1월 2일")
	if words.Timed {
		half := "오전"
		if day.Hour() >= 12 {
			half = "오후"
		}
		said += " " + half + " " + strconv.Itoa((day.Hour()+11)%12+1) + day.Format(":04")
	}
	return said
}

// noticeSaying is a notice of this title and line, moved from source where
// its words name Notion and it isn't.
func noticeSaying(title, line saidWords, source moveSource) noticeSaid {
	said := noticeSaid{Source: source.label, SourceTool: source.tool, SourceNames: source.names}
	if !title.nothing() {
		said.Title = &title
	}
	if !line.nothing() {
		said.Line = &line
	}
	return said
}

// titleIn is the title's words in language, kept where the notice's title is
// a name (a page's) rather than the catalog's.
func (said noticeSaid) titleIn(language, kept string) string {
	if said.Title == nil {
		return kept
	}
	return moveSourceSentence(said.Title.in(language), said.from().in(language))
}

// lineIn is titleIn for the line.
func (said noticeSaid) lineIn(language, kept string) string {
	if said.Line == nil {
		return kept
	}
	return moveSourceSentence(said.Line.in(language), said.from().in(language))
}

// from is where a notice's move came from.
func (said noticeSaid) from() moveSource {
	return moveSource{label: said.Source, tool: said.SourceTool, names: said.SourceNames}
}

// keptNoticeSaid is what is said as a notice keeps it, where its line's
// mentions stand (leafen_notifications.preview_spans): its line has none. A
// tool's names are its app's to give as it is read (noticesSaidNow).
func keptNoticeSaid(said noticeSaid) string {
	said.SourceNames = nil
	encoded, err := json.Marshal(struct {
		Said noticeSaid `json:"said"`
	}{said})
	if err != nil {
		return ""
	}
	return string(encoded)
}

// noticeSaidOf reads what a notice keeps back.
func noticeSaidOf(spans string) (noticeSaid, bool) {
	if !strings.HasPrefix(spans, `{"said":`) {
		return noticeSaid{}, false
	}
	kept := struct {
		Said noticeSaid `json:"said"`
	}{}
	if json.Unmarshal([]byte(spans), &kept) != nil {
		return noticeSaid{}, false
	}
	return kept.Said, kept.Said.Title != nil || kept.Said.Line != nil
}

// saying puts what a notice says in it: its words in the account's language,
// and what they say for every other. A notice whose title is a name has it already.
func (projection productNotificationProjection) saying(language string, title, line saidWords, source moveSource) productNotificationProjection {
	said := noticeSaying(title, line, source)
	projection.Title, projection.Preview = said.titleIn(language, projection.Title), said.lineIn(language, "")
	projection.PreviewSpans = keptNoticeSaid(said)
	return projection
}

// noticesSaidNow gives the inbox's notices what they say, and their words in
// the account's language of now, for who reads those alone.
func noticesSaidNow(app core.App, readerID string, items []notificationInboxRecord) {
	language := ""
	for index := range items {
		item := &items[index]
		said, ok := noticeSaidOf(string(item.PreviewSpans))
		if !ok {
			continue
		}
		if language == "" {
			var err error
			// dropped read: words' language only; unread, they are in English
			if language, err = serverTextLanguage(app, readerID, nil); err != nil {
				language = accountLanguageEn
			}
		}
		said.SourceNames = moveSourceHere(app, said.Source, said.SourceTool).names
		item.Said, item.PreviewSpans = &said, nil
		item.Title, item.Preview = said.titleIn(language, item.Title), said.lineIn(language, item.Preview)
	}
}
