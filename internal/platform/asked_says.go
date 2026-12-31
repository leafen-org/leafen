package platform

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// worded is what a line says to an administrator their agent asks, in
// English and Korean, as every question of the server's to a person is.
type worded struct{ en, ko string }

func (words worded) in(language string) string {
	if strings.HasPrefix(language, "ko") {
		return words.ko
	}
	return words.en
}

func (words worded) with(language string, values ...any) string {
	return fmt.Sprintf(words.in(language), values...)
}

// deviceWords are what a screen may ask the browser for (Manifest.Device).
var deviceWords = map[string]worded{"camera": {"camera", "카메라"}, "microphone": {"microphone", "마이크"}, "geolocation": {"location", "위치"},
	"fullscreen": {"full screen", "전체 화면"}, "clipboard-write": {"writing to the clipboard", "클립보드에 쓰기"},
	deviceWakeLock: {"keeping the screen on", "화면 켜 두기"}, deviceCompute: {"computing beside its screen", "화면 뒤에서 계산하기"}}

// changeWords mark what an update asks that the version installed didn't, or asks more of.
var changeWords = map[string]worded{askedAnew: {"new", "새로"}, askedMore: {"changed", "바뀜"}}

// standsWords say what the install alone leaves off.
var standsWords = map[string]worded{askedShut: {"stays off, as you left it: you turn it on in Server admin → Apps", "꺼 둔 채로 둠 — 서버 관리 → 앱에서 켤 수 있음"},
	askedBoxed: {"left off: you turn it on yourself, in Server admin → Apps", "꺼 둔 채 설치함 — 서버 관리 → 앱에서 직접 켭니다"},
	offByAgent: {"left off", "꺼 둠"}}

// noteWords say whom a table or a set time is for (askedItem.Note).
var noteWords = map[string]worded{askedHidden: {"only the app sees it", "앱만 봄"}, askedLocked: {"people only read it", "사람은 읽기만 함"}, askedPerPerson: {"one for each person", "사람마다 따로"}}

// mayWords say what an administrator may let an app do at an address of a list of theirs (askedItem.May).
var mayWords = map[string]worded{outbound.MayRead: {"read", "읽기"}, outbound.MaySend: {"send", "보내기"}, outbound.MayPort: {"check whether a port is open", "포트 확인"}}

// notes are what an update makes of an item, and whether the install leaves it off.
func (item askedItem) notes(language string) []string {
	notes := []string{}
	for _, may := range item.May {
		notes = append(notes, mayWords[may].in(language))
	}
	if words, more := noteWords[item.Note]; more {
		notes = append(notes, words.in(language))
	}
	if words, changed := changeWords[item.Change]; changed {
		notes = append(notes, words.in(language))
	}
	if words, off := standsWords[item.Stands]; off {
		notes = append(notes, words.in(language))
	}
	return notes
}

// putIn is a line askedBy puts in itself, by what the others say.
func putIn(askedFrom) []askedItem { return nil }

// says is a line that is the same for every package that has it.
func says(words worded) func(askedFrom, []askedItem) []string {
	return func(from askedFrom, items []askedItem) []string {
		return []string{items[0].marked(from.language, words.in(from.language))}
	}
}

// counted is a line about a number.
func counted(words worded) func(askedFrom, []askedItem) []string {
	return func(from askedFrom, items []askedItem) []string {
		return []string{items[0].marked(from.language, words.with(from.language, items[0].Count))}
	}
}

// quoted is what an app's maker wrote, as a line of Leafen's own names it: in
// marks it can't close itself, on one line, so that no name passes for more
// of what Leafen says.
func quoted(language, text string) string {
	text = strings.Map(func(one rune) rune {
		if strings.ContainsRune("‘’“”‚‛„‟\"", one) {
			return '\''
		}
		return one
	}, oneLine(text))
	return worded{"“%s”", "‘%s’"}.with(language, text)
}

// allQuoted are several of them.
func allQuoted(language string, texts []string) []string {
	named := make([]string, 0, len(texts))
	for _, text := range texts {
		named = append(named, quoted(language, text))
	}
	return named
}

// named is a line that names its items.
func named(words worded) func(askedFrom, []askedItem) []string {
	return func(from askedFrom, items []askedItem) []string {
		names := []string{}
		for _, each := range items {
			name := each.Name
			if each.theirs {
				name = quoted(from.language, name)
			}
			names = append(names, each.marked(from.language, name))
		}
		return listedIn(words.in(from.language), names)
	}
}

// overWords say how a connection goes (askedItem.Over).
var overWords = map[string]worded{"tls": {"encrypted connection", "암호화된 연결"}, "https": {"encrypted connection", "암호화된 연결"}, "tcp": {"connection that isn’t encrypted", "암호화하지 않은 연결"}}

// fileWords name a kind of file as people do.
var fileWords = map[string]worded{"application/pdf": {"PDF", "PDF"}, "text/plain": {"text", "텍스트"}, "text/markdown": {"Markdown", "Markdown"}, "text/csv": {"CSV", "CSV"},
	"text/html": {"HTML", "HTML"}, "application/json": {"JSON", "JSON"}, "application/zip": {"ZIP", "ZIP"}, "image/png": {"PNG", "PNG"}, "image/jpeg": {"JPEG", "JPEG"},
	"image/gif": {"GIF", "GIF"}, "image/webp": {"WebP", "WebP"}, "image/svg+xml": {"SVG", "SVG"}, "video/mp4": {"MP4", "MP4"}, "audio/mpeg": {"MP3", "MP3"},
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   {"Word", "Word"},
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         {"Excel", "Excel"},
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": {"PowerPoint", "PowerPoint"},
	"application/x-hwp": {"HWP", "HWP"}, "application/haansofthwp": {"HWP", "HWP"}, "application/vnd.hancom.hwp": {"HWP", "HWP"},
	"application/hwp+zip": {"HWPX", "HWPX"}, "application/haansofthwpx": {"HWPX", "HWPX"}, "application/vnd.hancom.hwpx": {"HWPX", "HWPX"}}

// settingWords name an address the administrator gives, by its name in marks (quoted).
var settingWords = worded{"the address you set for %s", "%s에 정하는 주소"}

// tradesWords say where a login's tokens are given.
var tradesWords = worded{"tokens from %s", "토큰을 주는 곳 %s"}

// addressed is a line of addresses, each with what goes there.
func addressed(words worded) func(askedFrom, []askedItem) []string {
	return func(from askedFrom, items []askedItem) []string {
		names := []string{}
		for _, each := range items {
			name, notes := oneLine(each.Name), []string{}
			if each.Setting != "" {
				name = settingWords.with(from.language, quoted(from.language, each.Setting))
			}
			if words, known := overWords[each.Over]; known {
				notes = append(notes, words.in(from.language))
			}
			if each.Host != "" {
				notes = append(notes, each.Host)
			}
			if each.Trades != "" {
				notes = append(notes, tradesWords.with(from.language, each.Trades))
			}
			if each.Client != "" {
				notes = append(notes, worded{"client ID: %s", "클라이언트 ID: %s"}.with(from.language, each.Client))
			}
			if len(each.Same) > 0 {
				notes = append(notes, worded{"used by %s too", "%s에서도 씀"}.with(from.language, strings.Join(allQuoted(from.language, each.Same), ", ")))
			}
			if each.ForApp {
				notes = append(notes, worded{"the app’s own account", "앱 자신의 계정"}.in(from.language))
			}
			notes = append(notes, each.Kinds...)
			if len(each.Scopes) > 0 {
				notes = append(notes, worded{"asks it for: %s", "그 계정에 청하는 것: %s"}.with(from.language, strings.Join(each.Scopes, ", ")))
			}
			if each.Private {
				notes = append(notes, worded{"private network", "사설망"}.in(from.language))
			}
			if len(each.Secrets) > 0 {
				notes = append(notes, worded{"sends the secrets you give it: %s", "관리자가 넣는 비밀을 보냄: %s"}.with(from.language, strings.Join(each.Secrets, ", ")))
			}
			if len(each.Carries) > 0 {
				notes = append(notes, worded{"sends people’s accounts: %s", "사람의 계정 정보를 보냄: %s"}.with(from.language, strings.Join(allQuoted(from.language, each.Carries), ", ")))
			}
			if each.Mails {
				notes = append(notes, worded{"sends mail to anyone", "아무에게나 메일을 보낼 수 있음"}.in(from.language))
			}
			notes = append(notes, each.notes(from.language)...)
			names = append(names, notedIn(from.language, name, notes...))
		}
		return listedIn(words.in(from.language), names)
	}
}

// marked is what is said of an item, with what an update makes of it.
func (item askedItem) marked(language, said string) string {
	return notedIn(language, said, item.notes(language)...)
}

// notedIn is what is said with notes on it in brackets.
func notedIn(language, said string, notes ...string) string {
	if len(notes) == 0 {
		return said
	}
	gap := " "
	if strings.HasPrefix(language, "ko") {
		gap = ""
	}
	return said + gap + "(" + strings.Join(notes, " · ") + ")"
}

// saidMost is how long a line of a question gets before its names go on in
// another: a line longer than the question shows (internal/app
// personAppDetail) would leave out the names at its end.
const saidMost = 300

// listedIn is a line that names things, or as many of it as they take.
func listedIn(line string, names []string) []string {
	lines, taken := []string{}, []string{}
	for index, name := range names {
		taken = append(taken, name)
		if index+1 < len(names) && utf8.RuneCountInString(strings.Join(taken, ", ")+", "+names[index+1]) <= saidMost {
			continue
		}
		lines, taken = append(lines, fmt.Sprintf(line, strings.Join(taken, ", "))), []string{}
	}
	return lines
}

// actionSaid is an action's name, with what one opened to other apps does.
func actionSaid(item askedItem, language string) string {
	name := quoted(language, item.Name)
	switch item.Does {
	case doesRead:
		return worded{"%s (reads)", "%s(읽기)"}.with(language, name)
	case doesChange:
		return worded{"%s (changes)", "%s(바꾸기)"}.with(language, name)
	case doesFinal:
		return worded{"%s (can’t be undone)", "%s(되돌릴 수 없음)"}.with(language, name)
	}
	return name
}

// actionsSaid is a line that names actions, each with what it does.
func actionsSaid(words worded) func(askedFrom, []askedItem) []string {
	return func(from askedFrom, items []askedItem) []string {
		items = slices.Clone(items)
		for index, each := range items {
			items[index].Name, items[index].theirs = actionSaid(each, from.language), false
		}
		return named(words)(from, items)
	}
}

// sizeSaid is a size in memory as people read one.
func sizeSaid(bytes int, language string) string {
	if bytes >= 1<<20 {
		return worded{"%d MB", "%dMB"}.with(language, bytes>>20)
	}
	return worded{"%d KB", "%dKB"}.with(language, max(bytes>>10, 1))
}

// usesSaid is the line of what it does as each person who allows it.
func usesSaid(from askedFrom, items []askedItem) []string {
	names := []string{}
	for _, each := range items {
		title := each.Name
		if korean := serviceNamesKo[each.Key]; korean != "" && strings.HasPrefix(from.language, "ko") {
			title = korean
		}
		words := worded{"reads %s", "%s 읽기"}
		if each.Does == doesChange {
			words = worded{"reads and changes %s", "%s 읽고 바꾸기"}
		}
		said := words.with(from.language, title)
		if each.Key == account.AppInvitations {
			said = worded{"sends invitations by mail", "메일로 초대 보내기"}.in(from.language)
		}
		if slices.ContainsFunc(from.uses, func(of use) bool { return of.Service == each.Key && !of.Here }) {
			said = notedIn(from.language, said, worded{"not on this server", "이 서버에 없음"}.in(from.language))
		}
		names = append(names, each.marked(from.language, said))
	}
	return listedIn(worded{"As each person who allows it: %s", "허용한 사람의 이름으로: %s"}.in(from.language), names)
}
