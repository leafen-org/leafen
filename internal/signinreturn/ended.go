package signinreturn

import (
	"html/template"
	"net/http"

	sharedweb "leafen.org/leafen/shared-web"
)

// EndedLine names a line that says how a login at another service went, of
// shared-web's signInEnded.json.
type EndedLine string

// The lines, by what they say.
const (
	Connected    EndedLine = "connected"
	Canceled     EndedLine = "canceled"
	AppFailed    EndedLine = "appFailed"
	LeafenFailed EndedLine = "leafenFailed"
	ServiceDown  EndedLine = "serviceDown"
	Confirmed    EndedLine = "confirmed"
	NotConfirmed EndedLine = "notConfirmed"
	Tested       EndedLine = "tested"
	TestOver     EndedLine = "testOver"
	Closes       EndedLine = "closes"
	Back         EndedLine = "back"
	// BackToApp is read in the computer's browser once a login the desktop app opened there is over.
	BackToApp EndedLine = "backToApp"
	// CanceledInApp is read there instead where the app gave that login up before it came back, or began it again.
	CanceledInApp EndedLine = "canceledInApp"

	DoneTitle       EndedLine = "doneTitle"
	DoneBody        EndedLine = "doneBody"
	FailedTitle     EndedLine = "failedTitle"
	FailedBody      EndedLine = "failedBody"
	CanceledTitle   EndedLine = "canceledTitle"
	CanceledBody    EndedLine = "canceledBody"
	UnfinishedTitle EndedLine = "unfinishedTitle"
	ExpiredBody     EndedLine = "expiredBody"
	RefusedBody     EndedLine = "refusedBody"
	AppGoneBody     EndedLine = "appGoneBody"
	LoginGoneBody   EndedLine = "loginGoneBody"
	BrokenBody      EndedLine = "brokenBody"
)

var ended = func() map[string]map[string]string {
	lines := catalogs(sharedweb.SignInEnded, "signInEnded.json")
	for _, line := range []EndedLine{Connected, Canceled, AppFailed, LeafenFailed, ServiceDown, Confirmed, NotConfirmed, Tested, TestOver, Closes, Back, BackToApp, CanceledInApp, DoneTitle, DoneBody,
		FailedTitle, FailedBody, CanceledTitle, CanceledBody, UnfinishedTitle, ExpiredBody, RefusedBody, AppGoneBody, LoginGoneBody, BrokenBody} {
		if lines["en"][string(line)] == "" {
			panic("signinreturn: English has no words for " + string(line))
		}
	}
	for language, each := range lines {
		if !whole(each, lines["en"]) {
			delete(lines, language)
		}
	}
	return lines
}()

// Spoken is the language a page at the return address says how a login went
// in: the browser's own, as whose Leafen it was for is asked in, or English
// where Leafen hasn't all of the page in it. Way is the way it reads.
type Spoken struct {
	Language, Way string
	lines         map[string]string
}

// In is that language for a request.
func In(request *http.Request) Spoken {
	language := LanguageOf(request)
	lines, ok := ended[language]
	if !ok {
		language, lines = "en", ended["en"]
	}
	return Spoken{Language: language, Way: wayOf(language), lines: lines}
}

// Says is a line with no names in it.
func (spoken Spoken) Says(line EndedLine) string { return spoken.lines[string(line)] }

// Told is a page of its own that says how a login went: a title and a line
// under it, the names the line has, and a code that names what went wrong.
type Told struct {
	Title, Body            EndedLine
	Service, Account, Code string
	Icon                   string
	// Status is what the page is answered with, 0 for one that went as its person meant.
	Status int
	// Next is an address of the server's the browser goes on to at once, at
	// another name of it: the form this answers may be sent on to its own alone.
	Next string
}

// Tell answers a browser with how its login went.
func Tell(response http.ResponseWriter, request *http.Request, told Told) {
	spoken := In(request)
	Seal(response.Header())
	response.Header().Set("Content-Language", spoken.Language)
	if told.Status != 0 {
		response.WriteHeader(told.Status)
	}
	_ = endedPage.Execute(response, map[string]any{"Language": spoken.Language, "Way": spoken.Way, "Icon": told.Icon, "Title": spoken.Says(told.Title),
		"Body": cutAt(spoken.Says(told.Body), map[string]string{"service": told.Service, "account": told.Account}), "Code": told.Code, "Next": told.Next})
}

var endedPage = template.Must(template.New("ended").Parse(`<!doctype html>
<html lang="{{.Language}}" dir="{{.Way}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} | Leafen</title>
<link rel="icon" type="image/png" sizes="32x32" href="{{.Icon}}">
{{if .Next}}<meta http-equiv="refresh" content="0;url={{.Next}}">
{{end}}<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#fff;color:#1d1c1d;font:15px/1.46668 Lato,"Noto Sans KR",-apple-system,"Segoe UI",sans-serif}
main{max-width:440px;padding:32px;text-align:center;overflow-wrap:anywhere}
main:lang(ko){word-break:keep-all}
h1{margin:16px 0 8px;font-size:24px;line-height:1.3}
p{margin:0;color:#616061}
code{display:block;margin-top:16px;font-size:12px}
</style>
</head>
<body><main><img src="{{.Icon}}" alt="" width="32" height="32"><h1>{{.Title}}</h1>
<p>{{range .Body}}{{if .Name}}<bdi>{{.Name}}</bdi>{{else}}{{.Words}}{{end}}{{end}}</p>
{{if .Code}}<code dir="ltr">{{.Code}}</code>{{end}}</main></body>
</html>
`))
