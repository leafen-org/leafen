package platform

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/delivery"
)

// Having no more of an app's mails. Each has a link that needs no login: it
// opens a page that asks, as mail programs and the scanners before them open
// what a mail links to, and the button there stops that app's mails to that
// address — no other app's, and no other address's. A mail program's own
// button for it (List-Unsubscribe) does the same at once. The page takes it
// back too. What is kept is the address's digest (mail_counts.go), and it
// stays as the app is removed, its data emptied and the app installed again:
// who wanted no more of it still doesn't.

// mailStopPath is where the link leads; what follows names the app and the
// address, sealed so no one makes one for an address that isn't theirs.
const mailStopPath = ownPrefix + "mail/stop/"

// mailStopAddress is the link for one app's mails to one address, a path of the server's.
func (service *Service) mailStopAddress(ctx context.Context, appID, digest string) (string, error) {
	key, err := service.mailKey(ctx)
	if err != nil {
		return "", err
	}
	return mailStopPath + base64.RawURLEncoding.EncodeToString([]byte(appID)) + "." + digest + "." + keyed(key, "stop", appID, digest), nil
}

// mailStopNamed is the app and the address a link names, false for one Leafen didn't make.
func (service *Service) mailStopNamed(request *http.Request) (appID, digest string, named bool, err error) {
	parts := strings.Split(request.PathValue("link"), ".")
	if len(parts) != 3 {
		return "", "", false, nil
	}
	id, wrong := base64.RawURLEncoding.DecodeString(parts[0])
	if wrong != nil {
		return "", "", false, nil
	}
	key, err := service.mailKey(request.Context())
	if err != nil {
		return "", "", false, err
	}
	appID, digest = string(id), parts[1]
	return appID, digest, hmac.Equal([]byte(parts[2]), []byte(keyed(key, "stop", appID, digest))), nil
}

// mailStopped says whether an address wants no more of an app's mails.
func (service *Service) mailStopped(ctx context.Context, appID, digest string) (bool, error) {
	stopped := false
	err := service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mail_stops WHERE app_id = ? AND address_key = ?)`, appID, digest).Scan(&stopped)
	return stopped, err
}

// mailStopSays are the page's words: what it asks, what it says once they are
// stopped, and of a link that isn't one.
var mailStopSays = map[string]map[string]string{
	delivery.Korean: {
		"ask": "‘{app}’ 앱의 메일을 그만 받을까요?", "askLine": "이 앱이 이 주소로 보내는 메일만 멈춥니다.", "stop": "그만 받기",
		"done": "‘{app}’ 앱의 메일을 더 보내지 않습니다.", "doneLine": "마음이 바뀌면 여기서 다시 받을 수 있습니다.", "again": "다시 받기",
		"back": "‘{app}’ 앱의 메일을 다시 보냅니다.", "anApp": "이",
		"gone": "이 링크를 사용할 수 없습니다.", "goneLine": "메일에 있는 링크를 그대로 열었는지 확인해 주세요.", "failed": "지금은 저장하지 못했습니다.", "failedLine": "잠시 뒤에 다시 열어 주세요.",
	},
	delivery.English: {
		"ask": "Stop mails from “{app}”?", "askLine": "Only this app’s mails to this address stop.", "stop": "Stop mails",
		"done": "“{app}” sends you no more mails.", "doneLine": "If you change your mind, you can have them again here.", "again": "Get them again",
		"back": "“{app}” sends you mails again.", "anApp": "This app",
		"gone": "This link can’t be used.", "goneLine": "Check that you opened the link just as the mail has it.", "failed": "It couldn’t be saved just now.", "failedLine": "Open the link again in a moment.",
	},
}

// mailStopPage asks whether to stop an app's mails, or says they are
// stopped. Opening it changes nothing.
func (service *Service) mailStopPage(response http.ResponseWriter, request *http.Request) {
	words, appID, digest, ok := service.mailStopAsked(response, request)
	if !ok {
		return
	}
	stopped, err := service.mailStopped(request.Context(), appID, digest)
	if err != nil {
		mailStopAnswer(response, http.StatusInternalServerError, words, "failed", "", "")
		return
	}
	if stopped {
		mailStopAnswer(response, http.StatusOK, words, "done", "again", "again")
		return
	}
	mailStopAnswer(response, http.StatusOK, words, "ask", "stop", "stop")
}

// stopMails stops an app's mails to an address, or with mails=again has them
// sent again: from the page's button, or a mail program's own.
func (service *Service) stopMails(response http.ResponseWriter, request *http.Request) {
	words, appID, digest, ok := service.mailStopAsked(response, request)
	if !ok {
		return
	}
	body, _ := io.ReadAll(io.LimitReader(request.Body, 4<<10))
	sent, _ := url.ParseQuery(string(body))
	statement, says, button := `INSERT INTO mail_stops (app_id, address_key, at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, "done", "again"
	args := []any{appID, digest, stamp(appNow())}
	if sent.Get("mails") == "again" {
		statement, args, says, button = `DELETE FROM mail_stops WHERE app_id = ? AND address_key = ?`, args[:2], "back", ""
	}
	if _, err := service.records().ExecContext(request.Context(), statement, args...); err != nil {
		mailStopAnswer(response, http.StatusInternalServerError, words, "failed", "", "")
		return
	}
	mailStopAnswer(response, http.StatusOK, words, says, button, button)
}

// mailStopAsked reads which app's mails to which address a link is for, and
// the page's words; it answers a link that isn't one itself.
func (service *Service) mailStopAsked(response http.ResponseWriter, request *http.Request) (words map[string]string, appID, digest string, ok bool) {
	tag := delivery.WrittenLanguage(service.languageOf(request))
	appID, digest, named, err := service.mailStopNamed(request)
	if err != nil {
		mailStopAnswer(response, http.StatusInternalServerError, namedIn(tag, ""), "failed", "", "")
		return nil, "", "", false
	}
	if !named {
		mailStopAnswer(response, http.StatusNotFound, namedIn(tag, ""), "gone", "", "")
		return nil, "", "", false
	}
	name := ""
	if app := service.appByID(appID); app != nil {
		name = oneLine(app.manifest.NameIn(tag))
	}
	return namedIn(tag, name), appID, digest, true
}

// namedIn are the page's words in a language, of an app by its name, "" for one no longer here.
func namedIn(tag, name string) map[string]string {
	said := map[string]string{"language": tag}
	for line, word := range mailStopSays[tag] {
		if name == "" {
			word = strings.NewReplacer("‘{app}’", mailStopSays[tag]["anApp"], "“{app}”", mailStopSays[tag]["anApp"]).Replace(word)
		}
		said[line] = strings.ReplaceAll(word, "{app}", name)
	}
	return said
}

func mailStopAnswer(response http.ResponseWriter, status int, words map[string]string, says, button, sends string) {
	nonce := rand.Text()
	header := response.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex")
	header.Set("Content-Security-Policy", delivery.StopPagePolicy(nonce))
	response.WriteHeader(status)
	_, _ = io.WriteString(response, delivery.StopPage{Language: words["language"], Title: words[says], Line: words[says+"Line"], Button: words[button],
		Sends: sends, Icon: `<link rel="icon" href="/favicon.ico" />`}.HTML(nonce))
}
