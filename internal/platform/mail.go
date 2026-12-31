package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/appwords"
	"leafen.org/leafen/internal/delivery"
)

// The mail an app sends (the manifest's network.mail, leafen_mail), by the
// server's own mail settings: to one of its people by who they are, whose
// address the app never learns, or to an address. Leafen writes who it is
// from, where an answer goes, its button and its end; the app writes what it
// says, in words alone.

const (
	// mailPeople lets an app write to the people who use it, and mailAnyone to any address too.
	mailPeople = "people"
	mailAnyone = "anyone"

	maxGuestsSay   = 20
	maxMailSubject = 200
	maxMailText    = 20_000
	maxMailValues  = 50
	// maxGuestValue bounds what someone with no account puts in a mail.
	maxGuestValue = 80
	maxMailFiles  = 10
	// maxMailFileBytes is how large a mail's files are together.
	maxMailFileBytes = 10 << 20
	// mailsADay is how many the server sends for all its apps in a day unless
	// the administrator raised it, half of them for one app at most, and
	// guestMailsADay how many one address is sent by people with no account.
	mailsADay      = 200
	guestMailsADay = 5
	// linkDaysMost is how many days a guest's link lasts at most.
	linkDaysMost = 366
)

// mailPart is what the manifest says of the app's mail.
type mailPart struct {
	To string `json:"to"`
	// GuestsSay are the words (sayPattern) a run someone with no account set
	// going may send: those alone, with what it fills in them kept short.
	GuestsSay []string `json:"guestsSay,omitempty"`
}

// sayPattern is a name of words in ui/locales: "mail.booked" is the table
// under "mail", then "booked". For a mail the table has "subject" and "text",
// for a notice "title" and "text".
var sayPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}(\.[A-Za-z0-9_-]{1,40}){0,5}$`)

func (manifest Manifest) checkMail(files map[string][]byte) error {
	asks := partOf(manifest.Network).Mail
	if asks == nil {
		return nil
	}
	if asks.To != mailPeople && asks.To != mailAnyone {
		return fmt.Errorf(`network.mail.to must be "people", those who use the app, or "anyone", any address`)
	}
	if len(asks.GuestsSay) == 0 {
		return nil
	}
	// A program at an endpoint that answers anyone has no account either.
	if manifest.Guests == nil && !slices.ContainsFunc(manifest.Endpoints, func(each endpointPart) bool { return each.Public }) {
		return fmt.Errorf("network.mail.guestsSay is what people with no account have sent, and the app takes none (guests, or an endpoint that is public)")
	}
	if len(asks.GuestsSay) > maxGuestsSay {
		return fmt.Errorf("network.mail.guestsSay may name at most %d", maxGuestsSay)
	}
	for index, say := range asks.GuestsSay {
		if !sayPattern.MatchString(say) || slices.Contains(asks.GuestsSay[:index], say) {
			return fmt.Errorf("network.mail.guestsSay %q must be the name of words in ui/locales, such as mail.booked, given once", say)
		}
		english := localesFolder + "en.json"
		words := wordsNamed(files[english], say)
		subject, text := words["subject"], words["text"]+words["text_other"]
		if subject == "" || text == "" {
			return fmt.Errorf("network.mail.guestsSay %s needs its words, a subject and a text: %s", say,
				appwords.Why(english, files[english], say, "subject", "text"))
		}
		if strings.Contains(subject, "{{") {
			return fmt.Errorf("network.mail.guestsSay %s has a value in its subject, which people with no account can't fill", say)
		}
	}
	return nil
}

// localesFolder is where an app keeps its words, a file a language (shared-web appWords.ts).
const localesFolder = "ui/locales/"

// wordsNamed are the words at a name in one of an app's language files.
func wordsNamed(file []byte, name string) map[string]string {
	node := any(nil)
	_ = json.Unmarshal(file, &node)
	for _, part := range strings.Split(name, ".") {
		table, _ := node.(map[string]any)
		node = table[part]
	}
	words := map[string]string{}
	table, _ := node.(map[string]any)
	for key, value := range table {
		if word, is := value.(string); is {
			words[key] = word
		}
	}
	return words
}

// mailAsked is what a worker sends leafen_mail. What it says is words of the
// app's by their name (Say), read in the language of whom it goes to, or a
// subject and a text as they are.
type mailAsked struct {
	To mailTo `json:"to"`
	saidAsked
	// Kept fills the words too, each value with the text one of the app's
	// people wrote that the platform keeps under the ID here (mail_texts.go).
	Kept    map[string]string `json:"kept,omitempty"`
	Subject string            `json:"subject,omitempty"`
	Text    string            `json:"text,omitempty"`
	// Open has the mail carry a button that opens the app there: to a person
	// the app's page, to an address a link of their own that lasts Days.
	Open string `json:"open,omitempty"`
	Days int    `json:"days,omitempty"`
	// ICS is a date for their calendar, written by Leafen.
	ICS *mailDate `json:"ics,omitempty"`
	// Files are the app's own files that go with it, by their IDs.
	Files []string `json:"files,omitempty"`
}

// mailTo is whom a mail goes to: a person who uses the app, or an address
// with the language they read, English where none is given.
type mailTo struct {
	Person   string `json:"person,omitempty"`
	Email    string `json:"email,omitempty"`
	Language string `json:"language,omitempty"`
}

// saidAsked are words of the app's by their name, with what fills them: text,
// numbers, a number count among them choosing the plural form, and dates,
// which Leafen writes for whom the words go to (says_dates.go). A notice takes
// them too (leafen_notify).
type saidAsked struct {
	Say    string         `json:"say,omitempty"`
	Values map[string]any `json:"values,omitempty"`
}

// mailDate is a date in a mail: ID is the app's own name for it, by which a
// later mail changes or cancels it.
type mailDate struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Start string `json:"start"`
	End   string `json:"end"`
	Place string `json:"place,omitempty"`
	// PlaceKept is the ID of a text kept (mail_texts.go) that says the place.
	PlaceKept string `json:"placeKept,omitempty"`
	// Text is what else there is to know of the date — what to bring, how to
	// come —, on as many lines as it has, and TextKept the ID of a text kept that says it.
	Text      string `json:"text,omitempty"`
	TextKept  string `json:"textKept,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
	// Organizer is the ID of the person who invites whom the mail goes to
	// (invitations.go), "" for a date nobody does.
	Organizer string `json:"organizer,omitempty"`
}

// mailSent is leafen_mail's answer: with the link it made for whom it went to
// by address, for the app to take it back by (leafen_guest_link).
type mailSent struct {
	Link *mailLink `json:"link,omitempty"`
	// Left says a mail wasn't sent though nothing was wrong with it, so the app
	// can reach whom it was to another way: the person can't use the app
	// (not_given, as leafen_people says too), or no mail of the app's goes
	// there (no_mail). That is all an app needs, and all it is told: not
	// whether the person has no address or stopped its mails, which is theirs
	// to say. A run someone with no account set going isn't told either.
	Left string `json:"left,omitempty"`
}

type mailLink struct {
	ID      string `json:"id"`
	Expires string `json:"expires"`
}

const mailTakes = `leafen_mail takes {"to": {"person"} or {"email", "language"}, "say", "values", "kept" or "subject", "text", "open", "days", "ics", "files"}`

// readMail reads a call of leafen_mail and holds it to the manifest and the
// rules; byGuest says someone with no account set the run going.
func readMail(payload []byte, manifest Manifest, byGuest bool) (mailAsked, error) {
	asked, lets := mailAsked{}, partOf(manifest.Network).Mail
	// What it doesn't take is told, not passed over: an app that names a cc or
	// a sender of its own would think it was heard.
	reads := json.NewDecoder(bytes.NewReader(payload))
	reads.DisallowUnknownFields()
	if reads.Decode(&asked) != nil {
		return asked, saysNo(reasonRequest, "%s", mailTakes)
	}
	switch {
	case lets == nil:
		return asked, saysNo(reasonNotDeclared, "the manifest doesn't say the app sends mail (network.mail)")
	case (asked.To.Person == "") == (asked.To.Email == ""):
		return asked, saysNo(reasonRequest, "%s", mailTakes)
	case asked.To.Email != "" && lets.To != mailAnyone:
		return asked, saysNo(reasonNotDeclared, `the manifest lets the app write to its people alone: network.mail.to "anyone" is for an address`)
	case asked.To.Email != "" && !plainAddress(asked.To.Email):
		return asked, saysNo(reasonRequest, "to.email must be one address")
	case asked.To.Language != "" && !languagePattern.MatchString(asked.To.Language):
		return asked, saysNo(reasonRequest, "to.language must be a language tag, such as ko")
	case len(asked.Open) > maxNoticeOpen:
		return asked, saysNo(reasonSize, "a mail's open is at most %d bytes", maxNoticeOpen)
	case asked.Open != "" && asked.To.Email != "" && (asked.Days < 1 || asked.Days > linkDaysMost):
		return asked, saysNo(reasonRequest, "a link in a mail to an address says for how many days it stands: days, 1–%d", linkDaysMost)
	case asked.Days != 0 && (asked.Open == "" || asked.To.Email == ""):
		return asked, saysNo(reasonRequest, "days goes with open, in a mail to an address")
	case len(asked.Files) > maxMailFiles:
		return asked, saysNo(reasonSize, "a mail carries at most %d files", maxMailFiles)
	}
	if asked.Say != "" {
		if asked.Subject != "" || asked.Text != "" {
			return asked, saysNo(reasonRequest, "a mail says words by their name (say), or a subject and a text, not both")
		}
		if err := asked.saidAsked.check(); err != nil {
			return asked, err
		}
		if err := asked.checkKept(); err != nil {
			return asked, err
		}
	} else {
		if strings.TrimSpace(asked.Subject) == "" || strings.TrimSpace(asked.Text) == "" || len(asked.Values) > 0 || len(asked.Kept) > 0 {
			return asked, saysNo(reasonRequest, "%s", mailTakes)
		}
		if utf8.RuneCountInString(asked.Subject) > maxMailSubject || utf8.RuneCountInString(asked.Text) > maxMailText {
			return asked, saysNo(reasonSize, "a mail's subject is at most %d characters and its text %d", maxMailSubject, maxMailText)
		}
	}
	if err := asked.ICS.check(); err != nil {
		return asked, err
	}
	if partOf(asked.ICS).Organizer != "" && !manifest.invites() {
		return asked, saysNo(reasonNotDeclared, `the manifest doesn't say the app invites in its people's names (uses.invitations), which ics.organizer does`)
	}
	if byGuest {
		return asked, asked.checkGuests(*lets)
	}
	return asked, nil
}

// checkGuests holds a mail someone with no account has sent to what the
// manifest lets them have said: words the administrator could read before,
// with short things filled in that lead nowhere.
func (asked mailAsked) checkGuests(lets mailPart) error {
	if asked.Say == "" || !slices.Contains(lets.GuestsSay, asked.Say) {
		return saysNo(reasonGuests, "what someone with no account sets going sends only the words network.mail.guestsSay names")
	}
	if len(asked.Files) > 0 {
		return saysNo(reasonGuests, "what someone with no account sets going sends no files")
	}
	texts := slices.Collect(maps.Values(asked.Values))
	if asked.ICS != nil {
		texts = append(texts, asked.ICS.Title, asked.ICS.Place, asked.ICS.Text)
	}
	for _, each := range texts {
		if text, is := each.(string); is && (utf8.RuneCountInString(text) > maxGuestValue || strings.ContainsAny(text, "\r\n") || leadsAway.MatchString(text)) {
			return saysNo(reasonGuests, "what someone with no account fills in is at most %d characters, on one line, with no link in it", maxGuestValue)
		}
	}
	return nil
}

// leadsAway is text a mail program would make a link of: an address with its
// scheme, one that starts with www., or a name with a path after it.
var leadsAway = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://|\bwww\.|[a-z0-9-]+\.[a-z]{2,}/`)

// plainAddress says a text is one mail address and nothing else.
func plainAddress(text string) bool {
	read, err := mail.ParseAddress(text)
	return err == nil && read.Address == text && len(text) <= 254
}

// check holds words by their name to the rules.
func (asked saidAsked) check() error {
	if !sayPattern.MatchString(asked.Say) {
		return saysNo(reasonRequest, "say must be the name of words in the app's ui/locales, such as mail.booked")
	}
	return checkValues(asked.Values)
}

// checkValues holds what fills an app's words to the rules.
func checkValues(values map[string]any) error {
	if len(values) > maxMailValues {
		return saysNo(reasonSize, "at most %d values fill words", maxMailValues)
	}
	for name, value := range values {
		switch value := value.(type) {
		case string, float64:
		case map[string]any:
			if _, err := readDate(name, value); err != nil {
				return err
			}
		default:
			return saysNo(reasonRequest, "values.%s must be text, a number or a date: %s", name, dateTakes)
		}
	}
	return nil
}

func (date *mailDate) check() error {
	if date == nil {
		return nil
	}
	_, err := time.Parse(time.RFC3339, date.Start)
	_, ended := time.Parse(time.RFC3339, date.End)
	// One a calendar takes: with an end before its start, or at it, the mail would wait and never go.
	if err != nil || ended != nil || (delivery.MailEvent{Start: date.Start, End: date.End}).Check() != nil || date.ID == "" || len(date.ID) > 200 || strings.TrimSpace(date.Title) == "" ||
		utf8.RuneCountInString(date.Title) > maxMailSubject || utf8.RuneCountInString(date.Place) > maxMailSubject || len(date.Organizer) > 200 {
		return saysNo(reasonRequest, `ics takes an "id", a "title", and a "start" and an "end" after it with their zones, such as 2026-12-24T09:00:00+09:00`)
	}
	if date.PlaceKept != "" && (date.Place != "" || len(date.PlaceKept) > maxMailTextID) {
		return saysNo(reasonRequest, `ics takes a "place", or a "placeKept", the ID of a text kept (leafen_mail_text), not both`)
	}
	if date.TextKept != "" && (date.Text != "" || len(date.TextKept) > maxMailTextID) {
		return saysNo(reasonRequest, `ics takes a "text", or a "textKept", the ID of a text kept (leafen_mail_text), not both`)
	}
	if utf8.RuneCountInString(date.Text) > maxKeptText {
		return saysNo(reasonSize, "ics takes a text of at most %d characters", maxKeptText)
	}
	return nil
}

// filled is the date with the texts kept that it names, by their IDs, where it names them.
func (date mailDate) filled(texts map[string]keptText) mailDate {
	if date.PlaceKept != "" {
		date.Place, date.PlaceKept = saidShort(string(texts[date.PlaceKept]), maxMailSubject), ""
	}
	if date.TextKept != "" {
		date.Text, date.TextKept = string(texts[date.TextKept]), ""
	}
	return date
}
