package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/tryapps"
)

// The mail and the notices that would have left a server apps are tried on, as
// whoever makes an app reads them: whom each is to, in which language, what it
// says, its buttons and where they lead, and what goes along. A mail is read
// back from the very message a mail server would have been handed.

// sentThing is a mail, a push or a notice.
type sentThing struct {
	// ID names it: "mail-3", "push-4", or a notice's own.
	ID   string `json:"id"`
	Kind string `json:"kind"`
	At   string `json:"at"`
	// App is the app it is of, "" for the server's own.
	App string `json:"app,omitempty"`
	// To is the address a mail goes to, and Person whom it is to, by name.
	To     string `json:"to,omitempty"`
	Person string `json:"person,omitempty"`
	// Language is the one the app's words are in, or its person reads.
	Language string     `json:"language,omitempty"`
	Title    string     `json:"title"`
	Text     string     `json:"text"`
	Links    []sentLink `json:"links,omitempty"`
	Files    []sentFile `json:"files,omitempty"`
	// Page is a mail's page, given with one asked for alone.
	Page string `json:"page,omitempty"`
}

type sentLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
	// Button is the mail's button, and not a link in small print.
	Button bool `json:"button,omitempty"`
}

type sentFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int    `json:"size"`
	// Text is what a small file of words holds, a calendar's date.
	Text string `json:"text,omitempty"`
}

// triedMail is what a mail of an app's doesn't say itself.
type triedMail struct{ app, person, language string }

// mailTried keeps whose a mail is as it is written, by its Message-ID, on a server apps are tried on.
func (service *Service) mailTried(app *installed, id, userID, language string) {
	if tryapps.Here() == nil {
		return
	}
	service.tries.mu.Lock()
	defer service.tries.mu.Unlock()
	if service.tries.mails == nil {
		service.tries.mails = map[string]triedMail{}
	}
	service.tries.mails[strings.ToLower(id)] = triedMail{app: app.manifest.Slug, person: userID, language: language}
}

// trySent answers what would have been sent, the earliest first: ?app=<slug>
// for one app's, ?kind=mail, push or notice.
func (service *Service) trySent(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.triesHere(response, request); !ok {
		return
	}
	things, err := service.sentThings(request.Context(), request.URL.Query().Get("app"), request.URL.Query().Get("kind"))
	if err != nil {
		refuse(response, http.StatusInternalServerError, "tries_unread", err.Error())
		return
	}
	for index := range things {
		things[index].Page = ""
	}
	answer(response, map[string]any{"sent": things})
}

// trySentOne answers one of them whole.
func (service *Service) trySentOne(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.triesHere(response, request); !ok {
		return
	}
	things, err := service.sentThings(request.Context(), "", "")
	if err != nil {
		refuse(response, http.StatusInternalServerError, "tries_unread", err.Error())
		return
	}
	for _, each := range things {
		if each.ID == request.PathValue("id") {
			answer(response, map[string]any{"sent": each})
			return
		}
	}
	refuse(response, http.StatusNotFound, "sent_not_found", "Nothing was sent by that name.")
}

func (service *Service) sentThings(ctx context.Context, app, kind string) ([]sentThing, error) {
	things := []sentThing{}
	add := func(each sentThing) {
		if (app == "" || each.App == app) && (kind == "" || each.Kind == kind) {
			things = append(things, each)
		}
	}
	for _, each := range tryapps.Here().Sent(0) {
		read := sentThing{ID: each.Kind + "-" + strconv.Itoa(each.ID), Kind: each.Kind, At: each.At.UTC().Format(time.RFC3339), To: each.To}
		if each.Kind == tryapps.Push {
			push := delivery.Push{}
			_ = json.Unmarshal(each.Message, &push)
			read.Title, read.Text, read.Links = push.Title, push.Body, []sentLink{{URL: push.URL}}
			slug, isApp := strings.CutPrefix(push.URL, Prefix)
			if read.App, _, _ = strings.Cut(slug, "/"); !isApp {
				read.App = ""
			}
		} else if err := service.readSentMail(ctx, each.Message, &read); err != nil {
			return nil, err
		}
		add(read)
	}
	notices, err := service.keptNotices(ctx)
	if err != nil {
		return nil, err
	}
	for _, each := range notices {
		add(each)
	}
	slices.SortStableFunc(things, func(one, other sentThing) int { return strings.Compare(one.At, other.At) })
	return things, nil
}

// keptNotices are the apps' notices, as the people they are to have them: one
// that stands for others says how many (guest_notices.go).
func (service *Service) keptNotices(ctx context.Context) ([]sentThing, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT id, app_id, user_id, title, text, open, at FROM notices
		WHERE substr(seen_at, 1, ?) <> ? ORDER BY at, rowid`, len(foldedIn), foldedIn)
	if err != nil {
		return nil, err
	}
	notices, people, apps, opens := []sentThing{}, []string{}, []string{}, []string{}
	for rows.Next() {
		each, appID, person, open := sentThing{Kind: "notice"}, "", "", ""
		if err := rows.Scan(&each.ID, &appID, &person, &each.Title, &each.Text, &open, &each.At); err != nil {
			rows.Close()
			return nil, err
		}
		notices, people, apps, opens = append(notices, each), append(people, person), append(apps, appID), append(opens, open)
	}
	rows.Close()
	for index, person := range people {
		each := &notices[index]
		each.Person, each.Language = service.calledOf(ctx, person), service.language(ctx, person)
		said := service.withFolded(ctx, apps[index], person, each.Language, each.ID, noticeSaid{each.Title, each.Text, opens[index]})
		each.Title, each.Text = said.title, said.text
		if app, held := service.appByActor(apps[index]); held {
			each.App, each.Links = app.manifest.Slug, []sentLink{{URL: appLink(app, said.open)}}
		}
	}
	return notices, rows.Err()
}

// mailAnchor is a link in a mail's page as delivery writes one.
var mailAnchor = regexp.MustCompile(`<a href="([^"]*)" style="([^"]*)">([^<]*)</a>`)

// readSentMail reads a mail back from its message.
func (service *Service) readSentMail(ctx context.Context, message []byte, into *sentThing) error {
	read, err := mail.ReadMessage(bytes.NewReader(message))
	if err != nil {
		return fmt.Errorf("a mail that would have gone doesn't read: %w", err)
	}
	subject := strings.NewReplacer("\r\n", "", "\n", "").Replace(read.Header.Get("Subject"))
	if into.Title, err = new(mime.WordDecoder).DecodeHeader(subject); err != nil {
		into.Title = subject
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(read.Header.Get("Message-Id"), "<"), "@")
	service.tries.mu.Lock()
	whose, isApps := service.tries.mails[name]
	service.tries.mu.Unlock()
	if isApps {
		into.App, into.Language, into.Person = whose.app, whose.language, service.calledOf(ctx, whose.person)
	}
	if err := readMailPart(read.Header.Get("Content-Type"), read.Header.Get("Content-Transfer-Encoding"), "", read.Body, into); err != nil {
		return err
	}
	for _, each := range mailAnchor.FindAllStringSubmatch(into.Page, -1) {
		into.Links = append(into.Links, sentLink{Label: html.UnescapeString(each[3]), URL: html.UnescapeString(each[1]), Button: strings.Contains(each[2], "display:block")})
	}
	if into.Language == "" {
		into.Language = delivery.MailLanguageOf(into.Title + into.Text)
	}
	return nil
}

// readMailPart reads a part of a mail, and those in it.
func readMailPart(kind, encoding, disposition string, body io.Reader, into *sentThing) error {
	kind, values, err := mime.ParseMediaType(kind)
	if err != nil {
		return err
	}
	if strings.HasPrefix(kind, "multipart/") {
		parts := multipart.NewReader(body, values["boundary"])
		for {
			part, err := parts.NextRawPart()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if err := readMailPart(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part.Header.Get("Content-Disposition"), part, into); err != nil {
				return err
			}
		}
	}
	switch strings.ToLower(encoding) {
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	}
	content, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	placed, names, _ := mime.ParseMediaType(disposition)
	switch {
	case placed != "attachment" && kind == "text/plain":
		into.Text = strings.ReplaceAll(string(content), "\r\n", "\n")
	case placed != "attachment" && kind == "text/html":
		into.Page = string(content)
	case placed != "attachment" && kind == "text/calendar":
		// An invitation a mail program answers: its file, which the mail carries too, says the same.
	default:
		file := sentFile{Name: names["filename"], Type: kind, Size: len(content)}
		if kind == "text/calendar" {
			file.Text = string(content)
		}
		into.Files = append(into.Files, file)
	}
	return nil
}
