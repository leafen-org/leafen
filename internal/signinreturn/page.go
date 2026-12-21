package signinreturn

import (
	"html/template"
	"net/http"
	"strings"
)

// Question is what someone is asked who comes back in another browser than
// the sign-in was started in.
type Question struct {
	// Language is "ko" for Korean, English for any other; "" is the
	// browser's own (LanguageOf).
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

// LanguageOf is the language a browser is asked in: "ko" for one that reads
// Korean first, "en" for any other.
func LanguageOf(request *http.Request) string {
	if strings.HasPrefix(strings.ToLower(request.Header.Get("Accept-Language")), "ko") {
		return "ko"
	}
	return "en"
}

type words struct{ title, before, after, app, help, connect, cancel string }

var said = map[string]words{
	"en": {title: "Connect an account", before: "Connect your {service} account to the Leafen of", after: "",
		app:  "The {app} app will use this account.",
		help: "Select Connect only if you started this yourself. If the name isn’t yours, select Cancel.", connect: "Connect", cancel: "Cancel"},
	"ko": {title: "계정 연결", before: "", after: "님의 리펜에 {service} 계정을 연결합니다",
		app:  "{app} 앱이 이 계정을 사용합니다.",
		help: "본인이 시작한 것이 맞으면 연결을 누르세요. 본인의 이름이 아니면 취소를 누르세요.", connect: "연결", cancel: "취소"},
}

var triedWords = map[string]words{
	"en": {title: "Test a login", before: "Show what {service} says about you to", after: "",
		help: "Select Show only if you’re testing this login yourself. If the name isn’t yours, select Cancel.", connect: "Show", cancel: "Cancel"},
	"ko": {title: "로그인 테스트", before: "", after: "님에게 {service}에 있는 내 이름과 이메일을 보여 줍니다",
		help: "본인이 로그인을 테스트하는 중이면 보여 주기를 누르세요. 본인의 이름이 아니면 취소를 누르세요.", connect: "보여 주기", cancel: "취소"},
}

// Ask answers a browser that came back with the question whose Leafen it is
// for. The caller has looked its sign-in up by the state and keeps it under
// way; what the browser came with waits here, none of it on the page.
func (returns *Returns) Ask(response http.ResponseWriter, request *http.Request, question Question) {
	if question.Language == "" {
		question.Language = LanguageOf(request)
	}
	asks := said
	if question.Trial {
		asks = triedWords
	}
	text, ok := asks[question.Language]
	if !ok {
		question.Language, text = "en", asks["en"]
	}
	filled := strings.NewReplacer("{service}", question.Service, "{app}", question.App)
	page := map[string]string{"Language": question.Language, "Icon": question.Icon, "Title": text.title, "Name": question.Name, "Email": question.Email,
		"Before": filled.Replace(text.before), "After": filled.Replace(text.after), "Help": text.help, "Connect": text.connect, "Cancel": text.cancel,
		"Once": returns.keep(request.URL.Query()), "Path": request.URL.Path}
	if question.App != "" {
		page["App"] = filled.Replace(text.app)
	}
	Seal(response.Header())
	_ = askPage.Execute(response, page)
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

var askPage = template.Must(template.New("ask").Parse(`<!doctype html>
<html lang="{{.Language}}">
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
<h1>{{.Before}} <bdi class="who">{{.Name}}</bdi> {{.After}}</h1>
{{if .Email}}<p><bdi>{{.Email}}</bdi></p>{{end}}
{{if .App}}<p>{{.App}}</p>{{end}}<p>{{.Help}}</p>
<form method="post" action="{{.Path}}"><input type="hidden" name="once" value="{{.Once}}">
<button name="answer" value="cancel">{{.Cancel}}</button><button name="answer" value="connect">{{.Connect}}</button></form></main></body>
</html>
`))
