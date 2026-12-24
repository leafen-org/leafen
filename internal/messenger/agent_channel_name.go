package messenger

import (
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A code channel's name is no channel name (lower-case, no spaces) but its
// session's title: one an agent gives (at most 200 letters, the name its first
// 80, each line break an underscore), or what the message it was asked in says
// (in plain words, past 60 its first 60 and an ellipsis). Others may have the
// same name, and its first members come in with no line saying so. Its session
// renamed, it takes the new title, of at most 80 on one line, with no line in
// it either.

const (
	codeNameMost  = 80
	codeTitleMost = 200
	askedMost     = 60
)

// codeChannelName is a code channel's name of a title an agent gives it.
func codeChannelName(title string) string {
	name := strings.Map(func(letter rune) rune {
		if unicode.IsControl(letter) {
			return '_'
		}
		return letter
	}, title)
	if runes := []rune(name); len(runes) > codeNameMost {
		name = string(runes[:codeNameMost])
	}
	return name
}

// askedTitle is a code channel's title of the message it was asked in: a
// person's rich text by its words (its styles left), a message of text alone
// as it reads — its marks kept, a link by its label (else its address), a
// person or channel called on left out, a special mention as its word after
// "!" (!here), escapes undone —, every run of spaces one space, and past 60
// its first 60 and an ellipsis.
func askedTitle(message store.Stored) string {
	said := richtext.Plain(message.Blocks)
	if strings.TrimSpace(said) == "" {
		said = plainText(message.Text)
	}
	title := strings.Join(strings.Fields(said), " ")
	if runes := []rune(title); len(runes) > askedMost {
		title = string(runes[:askedMost]) + "…"
	}
	return title
}

// calledOrLinked is one of the <…> a message's text holds: what it holds, and
// its label after "|".
var calledOrLinked = regexp.MustCompile(`<([^<>|]*)(?:\|([^<>]*))?>`)

// plainText is a message's text as it reads (askedTitle says how).
func plainText(text string) string {
	text = calledOrLinked.ReplaceAllStringFunc(text, func(found string) string {
		parts := calledOrLinked.FindStringSubmatch(found)
		switch {
		case strings.HasPrefix(parts[1], "@"), strings.HasPrefix(parts[1], "#"):
			return ""
		case parts[2] != "":
			return parts[2]
		}
		return parts[1]
	})
	return unescaped.Replace(text)
}

// unescaped undoes the three escapes a message's text has.
var unescaped = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&")

// escapedText puts them in.
var escapedText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// codeNameAllowed is whether a code channel may be renamed so, by its
// session or a person: one line of at most 80, else invalid_name.
func codeNameAllowed(name string) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > codeNameMost || strings.ContainsFunc(name, unicode.IsControl) {
		return slackapi.Refuse("invalid_name")
	}
	return nil
}

// renameCodeChannel names a code channel as its session is retitled, with no
// line in it saying so (a person's renaming of it has one, as any channel's).
func (w *web) renameCodeChannel(ctx context.Context, me caller, channel store.Channel, title string) error {
	if err := codeNameAllowed(title); err != nil {
		return err
	}
	if title == channel.Name {
		return nil
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Rename(channel.PK, title) }); err != nil {
		return err
	}
	w.tellRenamed(ctx, me, channel, title)
	return nil
}
