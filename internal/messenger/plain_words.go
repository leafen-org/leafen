package messenger

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/store"
)

// reader is whom a message's plain words are written for: the one they go
// to (0 for an address no one is behind yet), who is told the names of the
// channels they may see alone, and the language, of those the server writes,
// what has no name for them is called in.
type reader struct {
	user     int64
	language string
}

// What someone and a channel a reader doesn't see are called, as the
// screens call them (privateUserInfo, privateChannelMark).
var (
	unseenPerson  = map[string]string{delivery.English: "Private user info", delivery.Korean: "비공개 사용자 정보"}
	unseenChannel = map[string]string{delivery.English: "private channel", delivery.Korean: "비공개 채널"}
)

// line is a message's words as a notice's line has them (asLine): only as
// much of the message read as the line shows.
func (service *Service) line(ctx context.Context, data *store.Store, org, text string, to reader) string {
	return asLine(service.plain(ctx, data, org, shownPart(text, mostNotice+1), to))
}

// said is a whole message as a notice's line: its words (line), or what it
// holds where it has none — a file, a card — which no one is told of as an
// empty line.
func (service *Service) said(ctx context.Context, data *store.Store, org string, message store.Stored, to reader) string {
	if text := service.line(ctx, data, org, message.Text, to); text != "" {
		return text
	}
	found, err := data.Held(ctx, []store.Stored{message})
	held, ok := found[message.ID]
	if err != nil || !ok {
		return ""
	}
	words := heldWords[to.language]
	if words == nil {
		words = heldWords[delivery.English]
	}
	if held.Count > 1 {
		return fmt.Sprintf(words["files"], held.Count)
	}
	return asLine(strings.ReplaceAll(words[held.Kind], "{name}", held.Name))
}

// heldWords say what a message without words holds, as the screens say it
// (messageHeld.ts).
var heldWords = map[string]map[string]string{
	delivery.English: {"file": "Shared {name}", "files": "Shared %d files", "section": "Shared the section {name}", "contact": "Shared {name}’s contact", "forward": "Forwarded a message"},
	delivery.Korean:  {"file": "{name} 공유함", "files": "파일 %d개 공유함", "section": "{name} 섹션 공유함", "contact": "{name} 연락처 공유함", "forward": "메시지 전달함"},
}

// shownPart is the start of a message's text that has so many of what reads
// as one letter at least: a letter, a written-out &, < or >, or a mention,
// channel or link between < and >. Plain words of it are at least as long,
// so a line cut shorter reads as that of the whole text.
func shownPart(text string, letters int) string {
	at := 0
	for count := 0; at < len(text); count++ {
		if count == letters {
			return text[:at]
		}
		if text[at] == '<' {
			if end := strings.IndexByte(text[at+1:], '>'); end > 0 {
				at += end + 2
				continue
			}
		}
		if text[at] == '&' {
			if mark := writtenOut(text[at:]); mark > 0 {
				at += mark
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(text[at:])
		at += size
	}
	return text
}

// writtenOut is how long the written-out &, < or > a text starts with is, 0
// where it starts with none.
func writtenOut(text string) int {
	for _, mark := range []string{"&lt;", "&gt;", "&amp;"} {
		if strings.HasPrefix(text, mark) {
			return len(mark)
		}
	}
	return 0
}

// plain is a message's words as they read, all of them: names for mentions
// and channels — never their IDs —, links' words. Each person and channel
// named is read once, however many times it is named.
func (service *Service) plain(ctx context.Context, data *store.Store, org, text string, to reader) string {
	names := map[string]string{}
	text = mentionText.ReplaceAllStringFunc(text, func(found string) string {
		id := mentionText.FindStringSubmatch(found)[1]
		if name, read := names[id]; read {
			return name
		}
		name := "@" + unseenPerson[to.language]
		if person, err := data.PersonByID(ctx, store.Workspace{Org: org}, id); err == nil {
			name = "@" + person.Name()
		}
		names[id] = name
		return name
	})
	named := []string{}
	for _, found := range groupText.FindAllStringSubmatch(text, -1) {
		named = append(named, found[1])
	}
	if handles, err := data.GroupHandles(ctx, org, named); err == nil && len(named) > 0 {
		text = groupText.ReplaceAllStringFunc(text, func(found string) string {
			one := groupText.FindStringSubmatch(found)
			// One gone keeps what the message called it.
			return "@" + cmp.Or(handles[one[1]], strings.TrimPrefix(one[2], "@"), one[1])
		})
	}
	text = specialText.ReplaceAllString(text, "@$1")
	channels := map[string]string{}
	text = channelText.ReplaceAllStringFunc(text, func(found string) string {
		id := channelText.FindStringSubmatch(found)[1]
		if name, read := channels[id]; read {
			return name
		}
		name := unseenChannel[to.language]
		if channel, err := data.ConversationByID(ctx, to.user, store.Workspace{Org: org}, id); err == nil && channel.Name != "" {
			name = "#" + channel.Name
		}
		channels[id] = name
		return name
	})
	return linkText.ReplaceAllString(text, "$2$3")
}

// spoken is the language a person reads Leafen in, English where it isn't
// known.
func (service *Service) spoken(ctx context.Context, data *store.Store, user int64) string {
	service.mu.RLock()
	language := service.language
	service.mu.RUnlock()
	if language == nil {
		return delivery.English
	}
	accounts, err := data.AccountsOf(ctx, []int64{user})
	if err != nil {
		return delivery.English
	}
	if tag, err := language(ctx, accounts[user]); err == nil {
		return tag
	}
	return delivery.English
}
