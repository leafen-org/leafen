package signinreturn

import (
	"embed"
	"encoding/json"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"leafen.org/leafen/internal/meant"
	sharedweb "leafen.org/leafen/shared-web"
)

// Question is what someone is asked who comes back in another browser than
// the sign-in was started in.
type Question struct {
	// Language is the one it is asked in, by its code; "" is the browser's
	// own (LanguageOf).
	Language string
	// Name is whose Leafen the account goes to, and Email their account's
	// address, which tells apart two people of one name.
	Name, Email string
	// Service is the service they signed in to, and App what will use the
	// account there, "" for nothing beside Leafen.
	Service, App string
	// Trial says the sign-in connects nothing: an administrator tries a
	// company's login, and is shown what the service says of whoever logs in.
	Trial bool
	// Icon is the address of the picture over the question.
	Icon string
}

// A page is asked in the language of the browser it is opened in, not in the
// account's: who reads it may be someone else, which is what it asks.

// readIn is the language of Leafen's a request names first, "" for none.
var readIn = func(request *http.Request) string {
	if strings.HasPrefix(strings.ToLower(request.Header.Get("Accept-Language")), "ko") {
		return "ko"
	}
	return ""
}

// ReadIn has the pages read in the languages Leafen speaks, by the server's
// one rule of which of them a request names.
func ReadIn(language func(request *http.Request) string) { readIn = language }

// LanguageOf is the language a browser is asked in, by its code: the one of
// Leafen's it reads first, English for one that names none.
func LanguageOf(request *http.Request) string {
	if language := readIn(request); language != "" {
		return language
	}
	return "en"
}

// words are the page's in one language: a connection's, and a login's that
// is only tried.
type words struct {
	title, body, app, help, connect, cancel        string
	trialTitle, trialBody, trialHelp, trialConnect string
}

// said is the page's words by language, from the catalogs the screens share
// (shared-web's signInReturn.json): each language that has them all. A page
// half in one language and half in another asks no one plainly, so one still
// lacking a line, or a name in one, reads English.
var said = func() map[string]words {
	lines := catalogs(sharedweb.SignInReturn, "signInReturn.json")
	read := map[string]words{}
	for language, each := range lines {
		if !whole(each, lines["en"]) {
			continue
		}
		read[language] = words{title: each["title"], body: each["body"], app: each["app"], help: each["help"], connect: each["connect"], cancel: each["cancel"],
			trialTitle: each["trialTitle"], trialBody: each["trialBody"], trialHelp: each["trialHelp"], trialConnect: each["trialConnect"]}
	}
	if read["en"].body == "" {
		panic("signinreturn: its English words aren't there")
	}
	return read
}()

// catalogs are a page's lines by language, a file a language.
func catalogs(kept embed.FS, name string) map[string]map[string]string {
	files, err := fs.Glob(kept, "src/locales/*/"+name)
	if err != nil {
		panic("signinreturn: its words aren't there: " + err.Error())
	}
	lines := map[string]map[string]string{}
	for _, file := range files {
		// dropped read: a language whose file doesn't read reads English, and English is held by who asks
		written, _ := kept.ReadFile(file)
		each := map[string]string{}
		_ = json.Unmarshal(written, &each)
		lines[path.Base(path.Dir(file))] = each
	}
	return lines
}

// whole says whether a language has every line English does, with the same
// names in each.
func whole(lines, english map[string]string) bool {
	for line, words := range english {
		if strings.TrimSpace(lines[line]) == "" {
			return false
		}
		for _, name := range []string{"{name}", "{service}", "{app}", "{account}", "{server}"} {
			if strings.Count(lines[line], name) != strings.Count(words, name) {
				return false
			}
		}
	}
	return true
}

// readFromRight are the languages whose page is read from the right.
var readFromRight = map[string]bool{"ar": true, "fa": true, "he": true, "ur": true}

// wayOf is the way a language's page reads.
func wayOf(language string) string {
	if readFromRight[language] {
		return "rtl"
	}
	return "ltr"
}

// Ask answers a browser that came back with the question whose Leafen it is
// for. The caller has looked its sign-in up by the state and keeps it under
// way; what the browser came with waits here, none of it on the page.
func (returns *Returns) Ask(response http.ResponseWriter, request *http.Request, question Question) {
	if question.Language == "" {
		question.Language = LanguageOf(request)
	}
	text, ok := said[question.Language]
	if !ok {
		question.Language, text = "en", said["en"]
	}
	if question.Trial {
		text.title, text.body, text.help, text.connect = text.trialTitle, text.trialBody, text.trialHelp, text.trialConnect
	}
	page := map[string]any{"Language": question.Language, "Way": wayOf(question.Language), "Icon": question.Icon, "Title": text.title, "Email": meant.OneLine(question.Email, nameMost),
		"Body": pieces(text.body, question), "Help": text.help, "Connect": text.connect, "Cancel": text.cancel,
		"Once": returns.keep(request.URL.Query()), "Path": request.URL.Path}
	if question.App != "" {
		page["App"] = pieces(text.app, question)
	}
	Seal(response.Header())
	_ = askPage.Execute(response, page)
}

const nameMost = 120

// piece is a stretch of a line: its words, or a name in it, which others
// chose and stands apart from them, Who being the one the page is about.
type piece struct{ Words, Name, Who string }

// pieces are a line cut where the names stand in it.
func pieces(line string, question Question) []piece {
	return cutAt(line, map[string]string{"name": question.Name, "service": question.Service, "app": question.App})
}

func cutAt(line string, names map[string]string) []piece {
	cut := []piece{}
	for line != "" {
		before, rest, found := strings.Cut(line, "{")
		if before != "" {
			cut = append(cut, piece{Words: before})
		}
		if !found {
			break
		}
		place, after, _ := strings.Cut(rest, "}")
		if name := meant.OneLine(names[place], nameMost); place == "name" {
			cut = append(cut, piece{Who: name})
		} else {
			cut = append(cut, piece{Name: name})
		}
		line = after
	}
	return cut
}

// Seal has a page at the return address be shown alone — in no other site's
// frame — send what it holds nowhere else, and be kept nowhere.
func Seal(header http.Header) {
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
}

var askPage = template.Must(template.New("ask").Parse(`{{define "line"}}{{range .}}
{{- if .Who}}<bdi class="who">{{.Who}}</bdi>{{else if .Name}}<bdi>{{.Name}}</bdi>{{else}}{{.Words}}{{end}}
{{- end}}{{end}}<!doctype html>
<html lang="{{.Language}}" dir="{{.Way}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} | Leafen</title>
<link rel="icon" type="image/png" sizes="32x32" href="{{.Icon}}">
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#fff;color:#1d1c1d;font:15px/1.46668 Lato,"Noto Sans KR",-apple-system,"Segoe UI",sans-serif}
main{box-sizing:border-box;width:min(100%,504px);padding:32px;text-align:center;overflow-wrap:anywhere}
main:lang(ko){word-break:keep-all}
h1{margin:16px 0 0;font-size:18px;line-height:1.4;font-weight:400}
.who{display:block;margin:8px 0;font-size:36px;line-height:1.25;font-weight:900}
p{margin:8px 0 0;color:#616061}
form{display:flex;justify-content:center;gap:12px;margin-top:24px}
button{min-width:112px;height:40px;padding:0 16px;border:1px solid #8d8d8d;border-radius:8px;background:#fff;color:#1d1c1d;font:inherit;font-weight:700;cursor:pointer}
button[value=connect]{border-color:#1d1c1d;background:#1d1c1d;color:#fff}
button:focus-visible{outline:3px solid #1264a3;outline-offset:2px}
</style>
</head>
<body><main><img src="{{.Icon}}" alt="" width="32" height="32">
<h1>{{template "line" .Body}}</h1>
{{if .Email}}<p><bdi>{{.Email}}</bdi></p>{{end}}
{{if .App}}<p>{{template "line" .App}}</p>{{end}}<p>{{.Help}}</p>
<form method="post" action="{{.Path}}"><input type="hidden" name="once" value="{{.Once}}">
<button name="answer" value="cancel">{{.Cancel}}</button><button name="answer" value="connect">{{.Connect}}</button></form></main></body>
</html>
`))
