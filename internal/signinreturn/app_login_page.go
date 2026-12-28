package signinreturn

import (
	"html/template"
	"net/http"

	sharedweb "leafen.org/leafen/shared-web"
)

// The page a browser is left at on its person's own computer, where the
// Leafen app takes what an app's login comes back with (app_login.go,
// desktop/app_logins.go). It names the server that gets it by the address the
// app knows, first and apart from the words; what that server says of the
// login, whose account it is and which app has it, comes after, and only once
// it has it.

var appLoginSaid = func() map[string]map[string]string {
	lines := catalogs(sharedweb.AppLoginReturn, "appLoginReturn.json")
	if lines["en"]["body"] == "" {
		panic("signinreturn: the page of an app's login has no English words")
	}
	for language, each := range lines {
		if !whole(each, lines["en"]) {
			delete(lines, language)
		}
	}
	return lines
}()

// AppLoginCame is what came of an app's login, as the page that asked for it
// says: Connected, and whose account and which app where the server said; or
// Held, where another account than that one is connected still, and its person
// chooses in Leafen which it is to be.
type AppLoginCame struct {
	Connected, Held bool
	Account, App    string
}

// AskServer asks whether a server gets what the browser came back with. The
// page is a form's alone, sent to itself with the value once, which nothing
// else has; its buttons take no press in the moment it shows.
func AskServer(response http.ResponseWriter, request *http.Request, server, once string) {
	language, lines := appLoginLines(request)
	sealSame(response.Header(), language)
	_ = appLoginAsk.Execute(response, map[string]any{"Language": language, "Way": wayOf(language), "Title": lines["title"], "Server": server,
		"Body": lines["body"], "Help": lines["help"], "Connect": lines["connect"], "Cancel": lines["cancel"],
		"Once": once, "Path": request.URL.Path})
}

// TellServer says what came of it: nil for a login let be.
func TellServer(response http.ResponseWriter, request *http.Request, server string, came *AppLoginCame) {
	language, lines := appLoginLines(request)
	sealSame(response.Header(), language)
	page := map[string]any{"Language": language, "Way": wayOf(language), "Title": lines["canceledTitle"], "Body": []piece{{Words: lines["canceledBody"]}}}
	switch {
	case came == nil:
	case !came.Connected:
		page["Title"], page["Body"] = lines["failedTitle"], []piece{{Words: lines["failedBody"]}}
	default:
		title, said := "done", "Body"
		if came.Held {
			title = "held"
		}
		if came.Account == "" {
			said = "Unnamed"
		}
		page["Title"], page["Body"] = lines[title+"Title"], cutAt(lines[title+said], map[string]string{"account": came.Account, "app": came.App})
		page["At"] = cutAt(lines["doneServer"], map[string]string{"server": server})
	}
	_ = appLoginTold.Execute(response, page)
}

func appLoginLines(request *http.Request) (string, map[string]string) {
	language := LanguageOf(request)
	if lines, ok := appLoginSaid[language]; ok {
		return language, lines
	}
	return "en", appLoginSaid["en"]
}

// sealSame is Seal for a page that sends its form to itself: the browser says
// whose page sent it only where the page's policy lets its own address be told
// to itself.
func sealSame(header http.Header, language string) {
	Seal(header)
	header.Set("Referrer-Policy", "same-origin")
	header.Set("Content-Language", language)
}

const appLoginLook = `body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#fff;color:#1d1c1d;font:15px/1.46668 Lato,"Noto Sans KR",-apple-system,"Segoe UI",sans-serif}
main{box-sizing:border-box;width:min(100%,504px);padding:32px;text-align:center;overflow-wrap:anywhere}
main:lang(ko){word-break:keep-all}
h1{margin:0 0 8px;font-size:24px;line-height:1.3}
p{margin:8px 0 0;color:#616061}
bdi{color:#1d1c1d;font-weight:700}
.server{display:block;margin:16px 0;padding:12px 16px;border:1px solid #1d1c1d;border-radius:8px;font-size:18px;line-height:1.4}
form{display:flex;justify-content:center;gap:12px;margin-top:24px;pointer-events:none;opacity:.5;animation:ready 0s .7s forwards}
@keyframes ready{to{pointer-events:auto;opacity:1}}
button{min-width:112px;height:40px;padding:0 16px;border:1px solid #8d8d8d;border-radius:8px;background:#fff;color:#1d1c1d;font:inherit;font-weight:700;cursor:pointer}
button[value=connect]{border-color:#1d1c1d;background:#1d1c1d;color:#fff}
button:focus-visible{outline:3px solid #1264a3;outline-offset:2px}`

const appLoginHead = `<!doctype html>
<html lang="{{.Language}}" dir="{{.Way}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} | Leafen</title>
<style>` + appLoginLook + `</style>
</head>
<body><main><h1>{{.Title}}</h1>
`

var appLoginAsk = template.Must(template.New("askServer").Parse(appLoginHead + `<bdi class="server" dir="ltr">{{.Server}}</bdi>
<p>{{.Body}}</p>
<p>{{.Help}}</p>
<form method="post" action="{{.Path}}"><input type="hidden" name="once" value="{{.Once}}">
<button name="answer" value="cancel">{{.Cancel}}</button><button name="answer" value="connect">{{.Connect}}</button></form></main></body>
</html>
`))

var appLoginTold = template.Must(template.New("toldServer").Parse(appLoginHead + `<p>{{range .Body}}{{if .Name}}<bdi>{{.Name}}</bdi>{{else}}{{.Words}}{{end}}{{end}}</p>
{{if .At}}<p>{{range .At}}{{if .Name}}<bdi dir="ltr">{{.Name}}</bdi>{{else}}{{.Words}}{{end}}{{end}}</p>
{{end}}</main></body>
</html>
`))
