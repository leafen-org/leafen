package messenger

import (
	"context"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/signinreturn"
)

// What passes between the messenger and a service an app signs people in to
// (app_auth.go): the code someone comes back with traded for a token, whose
// it is asked, and a token whose time passed got anew. The services are
// asked by the apps' own client, at addresses plainly on the internet.

// outsideToken is what a service gave someone.
type outsideToken struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token,omitempty"`
}

// earlier is how many seconds before its time a token is got anew, so one
// given out doesn't end on its way.
const earlier = 60

// outsideWait is how long a service has to answer, from being asked to the
// last of its answer: past it, what was asked of it fails as one it refused,
// and nothing here waits on it longer.
const outsideWait = 10 * time.Second

// askToken asks a service for a token, proving the app by its secret as the
// service takes it; it answers the token, and until when it works (0 for not
// said).
func (w *web) askToken(ctx context.Context, provider appdoc.AuthProvider, secret string, form url.Values) (outsideToken, int64, error) {
	token, options := outsideToken{}, provider.Options
	basic := options.TokenConfig != nil && options.TokenConfig.Basic
	if !basic {
		form.Set("client_id", options.ClientID)
		form.Set("client_secret", secret)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, options.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return token, 0, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if basic {
		request.SetBasicAuth(url.QueryEscape(options.ClientID), url.QueryEscape(secret))
	}
	answer, err := w.askService(request)
	if err != nil {
		return token, 0, slackapi.Refuse("access_token_exchange_failed")
	}
	said, ok := answer.(map[string]any)
	if !ok {
		return token, 0, slackapi.Refuse("invalid_token_response")
	}
	token.Access, _ = said["access_token"].(string)
	token.Refresh, _ = said["refresh_token"].(string)
	if token.Access == "" {
		return token, 0, slackapi.Refuse("invalid_token_response")
	}
	expires := int64(0)
	if seconds, err := strconv.ParseFloat(appdoc.Written(said["expires_in"]), 64); err == nil && seconds > 0 {
		expires = w.now().Unix() + int64(seconds)
	}
	return token, expires, nil
}

// askService makes a request of a service and reads the JSON it answers,
// within outsideWait.
func (w *web) askService(request *http.Request) (any, error) {
	ctx, cancel := context.WithTimeout(request.Context(), outsideWait)
	defer cancel()
	request = request.WithContext(ctx)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Leafenbot 1.0 (+https://leafen.org)")
	response, err := w.appClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, mostAnswer))
	if err != nil {
		return nil, err
	}
	var answer any
	if response.StatusCode < 200 || response.StatusCode > 299 || json.Unmarshal(raw, &answer) != nil {
		return nil, slackapi.Refuse("invalid_response")
	}
	return answer, nil
}

// accountOf asks a service whose a token is.
func (w *web) accountOf(ctx context.Context, identity appdoc.AuthIdentity, token string) (string, error) {
	method, body := http.MethodGet, io.Reader(nil)
	if identity.Method == http.MethodPost {
		form := url.Values{}
		for name, value := range identity.Body {
			form.Set(name, value)
		}
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	request, err := http.NewRequestWithContext(ctx, method, identity.URL, body)
	if err != nil {
		return "", err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for name, value := range identity.Headers {
		request.Header.Set(name, value)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	answer, err := w.askService(request)
	if err != nil {
		return "", slackapi.Refuse("invalid_identity_config_response")
	}
	account := identity.AccountIn(answer)
	if account == "" {
		return "", slackapi.Refuse("external_user_identity_not_found")
	}
	return account, nil
}

// freshToken is a kept token as it works now: got anew where its time passed,
// or anyway (force).
func (w *web) freshToken(ctx context.Context, data *store.Store, one store.ExternalAuth, force bool) (outsideToken, error) {
	kept := outsideToken{}
	if err := openToken(data, one, &kept); err != nil {
		return kept, err
	}
	if !force && (one.Expires == 0 || one.Expires-earlier > w.now().Unix()) {
		return kept, nil
	}
	if kept.Refresh == "" {
		return kept, slackapi.Refuse("no_refresh_token")
	}
	app, err := data.AppByID(ctx, one.App)
	if err != nil {
		return kept, err
	}
	manifest := appdoc.Manifest{}
	if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return kept, err
	}
	provider, ok := manifest.External.OAuth2[one.Provider]
	secret, err := data.AuthSecret(ctx, one.App, one.Provider)
	if err != nil {
		return kept, err
	}
	if !ok || secret == "" {
		return kept, slackapi.Refuse("access_token_exchange_failed")
	}
	// One at a time for each token, as a service may take each refresh token
	// once; others are got anew meanwhile, and a call waiting for its turn
	// stops waiting as it ends.
	done, err := w.refreshing.take(ctx, one.ID)
	if err != nil {
		return kept, slackapi.Refuse("access_token_exchange_failed")
	}
	defer done()
	now, err := data.ExternalAuthByID(ctx, one.ID)
	if err != nil {
		return kept, found(err, "token_not_found")
	}
	if now.Secret != one.Secret {
		// Another call got it anew while this one waited.
		return kept, openToken(data, now, &kept)
	}
	token, expires, err := w.askToken(ctx, provider, secret, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {kept.Refresh}})
	if err != nil {
		return kept, slackapi.Refuse("access_token_exchange_failed")
	}
	if token.Refresh == "" {
		token.Refresh = kept.Refresh
	}
	if one.Secret, err = sealToken(data, token); err != nil {
		return kept, err
	}
	one.Expires, one.UpdatedAt = expires, w.now().Unix()
	return token, data.Write(ctx, func(writer *store.Writer) error { return writer.KeepExternalAuth(one) })
}

// serveAuthReturn is where someone comes back to from a service: the code
// they bring is traded and kept as theirs, and a page says how it went. One
// who comes back in another browser than they started in is asked first
// whose it is to be (internal/signinreturn): the address they opened may be
// another person's.
func (w *web) serveAuthReturn(response http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	if request.Method == http.MethodPost {
		waited, connect, ok := w.returns.Pressed(response, request)
		if !ok {
			w.sayAuth(response, request, authCame{why: "expired"})
			return
		}
		if query = waited; !connect {
			w.asking.take(query.Get("state"), w.now())
			w.sayAuth(response, request, authCame{why: "canceled"})
			return
		}
	} else if state := query.Get("state"); !w.returns.Same(response.Header(), request, w.authReturn(), state) && query.Get("code") != "" {
		question, why := w.authQuestion(request, state)
		if why != "" {
			w.sayAuth(response, request, authCame{why: why})
			return
		}
		w.returns.Ask(response, request, question)
		return
	}
	asked, ok := w.asking.take(query.Get("state"), w.now())
	if !ok {
		w.sayAuth(response, request, authCame{why: "expired"})
		return
	}
	w.sayAuth(response, request, w.authKept(request.Context(), asked, query))
}

// authQuestion is what someone is asked who came back with a state in a
// browser that isn't known to have started it, or why there is nothing to ask.
func (w *web) authQuestion(request *http.Request, state string) (signinreturn.Question, string) {
	question := signinreturn.Question{Language: publicLanguage(request), Icon: authIcon}
	asked, ok := w.asking.look(state, w.now())
	if !ok {
		return question, "expired"
	}
	app, provider, why := w.authFor(request.Context(), asked)
	if why != "" {
		return question, why
	}
	people, err := w.service.Data().PeopleByPK(request.Context(), asked.workspace, []int64{asked.user})
	person, found := people[asked.user]
	if err != nil || !found {
		return question, "internal_error"
	}
	question.Name, question.Email = person.RealName, person.Profile.Email
	question.Service, question.App = provider.Options.Name, app.Name
	return question, ""
}

// authFor is the app and the service someone was sent to, as they are now, or
// why there is none.
func (w *web) authFor(ctx context.Context, asked authAsked) (app store.App, provider appdoc.AuthProvider, why string) {
	data := w.service.Data()
	if data == nil {
		return app, provider, "service_unavailable"
	}
	app, err := data.AppByID(ctx, asked.app)
	manifest := appdoc.Manifest{}
	if err != nil || app.Deleted || json.Unmarshal([]byte(app.Manifest), &manifest) != nil {
		return app, provider, "app_not_found"
	}
	provider, ok := manifest.External.OAuth2[asked.provider]
	if !ok {
		return app, provider, "provider_not_found"
	}
	app.Name = manifest.Display.Name
	return app, provider, ""
}

// authCame is how a way back went: the service and the account there, or why
// nothing was kept.
type authCame struct{ service, account, why string }

// authKept keeps the token of someone who came back.
func (w *web) authKept(ctx context.Context, asked authAsked, query url.Values) authCame {
	app, provider, why := w.authFor(ctx, asked)
	if why != "" {
		return authCame{why: why}
	}
	came, data := authCame{service: provider.Options.Name}, w.service.Data()
	refused := func(err error) authCame {
		came.why = "internal_error"
		if refusal, ok := err.(*slackapi.Error); ok {
			came.why = refusal.Code
		}
		return came
	}
	code := query.Get("code")
	if code == "" {
		return refused(slackapi.Refuse("oauth2_callback_error"))
	}
	secret, err := data.AuthSecret(ctx, app.ID, asked.provider)
	if err != nil || secret == "" {
		return refused(slackapi.Refuse("missing_client_secret"))
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {w.authReturn()}}
	if asked.verifier != "" {
		form.Set("code_verifier", asked.verifier)
	}
	token, expires, err := w.askToken(ctx, provider, secret, form)
	if err != nil {
		return refused(err)
	}
	if came.account, err = w.accountOf(ctx, *provider.Options.Identity, token.Access); err != nil {
		return refused(err)
	}
	kept := store.ExternalAuth{App: app.ID, Provider: asked.provider, User: asked.user, Account: came.account, UpdatedAt: w.now().Unix(), Expires: expires}
	if kept.Secret, err = sealToken(data, token); err == nil {
		kept.ID, err = ids.Named("Et", 12)
	}
	if err == nil {
		err = data.Write(ctx, func(writer *store.Writer) error { return writer.KeepExternalAuth(kept) })
	}
	if err != nil {
		return refused(err)
	}
	return came
}

// authIcon is the picture over the pages at the return address.
const authIcon = "/service-icons/messenger-32.png"

// sayAuth answers someone who came back with how it went.
func (w *web) sayAuth(response http.ResponseWriter, request *http.Request, came authCame) {
	language := publicLanguage(request)
	words := authWords[language]
	page := map[string]string{"Language": language, "Icon": authIcon, "Title": words.done,
		"Body": strings.NewReplacer("{service}", came.service, "{account}", came.account).Replace(words.doneHelp)}
	switch came.why {
	case "":
	case "canceled":
		page["Title"], page["Body"] = words.canceled, words.canceledHelp
	case "expired":
		page["Title"], page["Body"] = words.failed, words.failedHelp
	default:
		page["Title"], page["Body"], page["Code"] = words.failed, words.failedHelp, came.why
	}
	signinreturn.Seal(response.Header())
	if came.why != "" && came.why != "canceled" {
		response.WriteHeader(http.StatusBadRequest)
	}
	_ = authPage.Execute(response, page)
}

type authSaid struct{ done, doneHelp, failed, failedHelp, canceled, canceledHelp string }

var authWords = map[string]authSaid{
	"en": {done: "You’re connected", doneHelp: "Your {service} account ({account}) is connected. Close this tab and go back to the messenger.",
		failed: "Couldn’t connect your account", failedHelp: "Close this tab and try again from the messenger.",
		canceled: "Nothing was connected", canceledHelp: "You canceled, so your account wasn’t connected. Close this tab."},
	"ko": {done: "연결되었습니다", doneHelp: "{service} 계정({account})이 연결되었습니다. 이 탭을 닫고 메신저로 돌아가세요.",
		failed: "계정을 연결하지 못했습니다", failedHelp: "이 탭을 닫고 메신저에서 다시 시도하세요.",
		canceled: "연결을 취소했습니다", canceledHelp: "계정은 연결되지 않았습니다. 이 탭을 닫으세요."},
}

var authPage = template.Must(template.New("auth").Parse(`<!doctype html>
<html lang="{{.Language}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} | Leafen</title>
<link rel="icon" type="image/png" sizes="32x32" href="{{.Icon}}">
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#fff;color:#1d1c1d;font:15px/1.46668 Lato,"Noto Sans KR",-apple-system,"Segoe UI",sans-serif}
main{max-width:440px;padding:32px;text-align:center}
h1{margin:16px 0 8px;font-size:24px;line-height:1.3}
p{margin:0;color:#616061}
code{display:block;margin-top:16px;font-size:12px}
</style>
</head>
<body><main><img src="{{.Icon}}" alt="" width="32" height="32"><h1>{{.Title}}</h1><p>{{.Body}}</p>{{if .Code}}<code>{{.Code}}</code>{{end}}</main></body>
</html>
`))
