//go:build wasip1

package main

// The people of the app, what it tells them — notices and mail —, what it does
// later and the databases it hears of, as host.go has the rest of the SDK.

//go:wasmimport extism:host/user leafen_notify
func leafenNotify(offset uint64) uint64

//go:wasmimport extism:host/user leafen_people
func leafenPeople(offset uint64) uint64

//go:wasmimport extism:host/user leafen_people_by_email
func leafenPeopleByEmail(offset uint64) uint64

//go:wasmimport extism:host/user leafen_units
func leafenUnits(offset uint64) uint64

//go:wasmimport extism:host/user leafen_later
func leafenLater(offset uint64) uint64

//go:wasmimport extism:host/user leafen_mail
func leafenMail(offset uint64) uint64

//go:wasmimport extism:host/user leafen_mail_text
func leafenMailText(offset uint64) uint64

//go:wasmimport extism:host/user leafen_calendar_file
func leafenCalendarFile(offset uint64) uint64

//go:wasmimport extism:host/user leafen_follow
func leafenFollow(offset uint64) uint64

// notify tells the person the run is for, and tell someone else, by their id;
// pressing it opens the app's page at open. A tell that names no one is refused
// ("request") and tells no one: whoever it was for is missing, not the person
// the run is for. Neither says whether it reached them, as noticeSelf and
// noticeSend do.
func notify(title, text string) error {
	_, err := noticeSelf(title, text, "")
	return err
}

func tell(person, title, text, open string) error {
	if person == "" {
		return &hostRefusal{Message: "a notice names whom it is for: notify and noticeSelf tell the person the run is for", Reason: "request", Statement: -1}
	}
	_, err := noticeSend([]string{person}, title, text, open)
	return err
}

// noticeSent is whom a notice reached, and of each of the rest why it didn't,
// so that the app reaches them another way, such as by mail: the app isn't open
// to them ("not_given"), they turned its notices off ("turned_off"), or it has
// told them enough this hour ("too_many").
type noticeSent struct {
	Told []string          `json:"told"`
	Left map[string]string `json:"left"`
}

// noticeSend tells some people, up to 20 a call, and answers whom it reached.
// To none, nil or empty, it goes to no one.
func noticeSend(people []string, title, text, open string) (noticeSent, error) {
	if len(people) == 0 {
		return noticeSent{}, nil
	}
	sent := noticeSent{}
	err := ask(leafenNotify, map[string]any{"people": people, "title": title, "text": text, "open": open}, &sent)
	return sent, err
}

// noticeSelf is noticeSend to the person the run is for; in the app's own run,
// which is for no one, it reaches no one.
func noticeSelf(title, text, open string) (noticeSent, error) {
	sent := noticeSent{}
	err := ask(leafenNotify, map[string]any{"title": title, "text": text, "open": open}, &sent)
	return sent, err
}

// notifySay tells some people the app's own words by their name in ui/locales
// ("requests.new" has a "title" and a "text"), each in the language they read,
// with values filling their {{places}}: a number named count chooses the
// plural, and a sayDate is written for each of them. An empty list tells no one.
func notifySay(people []string, say string, values map[string]any, open string) error {
	_, err := noticeSay(people, say, values, open)
	return err
}

// sayDate is a date among the values that fill the app's words, in a notice, a
// mail and a question's answer: Leafen writes it in the language of the words,
// on the clock of whom they go to. From is a time in RFC 3339 or a day
// ("2027-01-12"), and To, if any, the same: a day's is the last one. Style is
// "full", "long" if not given, "medium" or "short". TimeZone, such as
// "Asia/Seoul", is the clock of someone with no account. It needs "minLeafen":
// "1.0.2" in the manifest: an earlier Leafen refuses the call.
type sayDate struct {
	From     string `json:"from"`
	To       string `json:"to,omitempty"`
	Style    string `json:"style,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
	// TimeZoneName names the clock after the time, whoever reads it: "long",
	// "Korean Standard Time", or "shortOffset", "GMT+9".
	TimeZoneName string `json:"timeZoneName,omitempty"`
}

// noticeSay is notifySay that answers whom it reached.
func noticeSay(people []string, say string, values map[string]any, open string) (noticeSent, error) {
	if people == nil {
		people = []string{}
	}
	sent := noticeSent{}
	err := ask(leafenNotify, map[string]any{"people": people, "say": say, "values": values, "open": open}, &sent)
	return sent, err
}

// mayUse says which of some people may use the app now.
func mayUse(people ...string) (map[string]bool, error) {
	answer := struct {
		May map[string]bool `json:"may"`
	}{}
	err := ask(leafenPeople, map[string]any{"people": people}, &answer)
	return answer.May, err
}

// mayMail says to which of some people a mail of the app's goes now (the
// manifest's network.mail), as one sent this moment would: ask before your
// screen says that one comes. It is yes or no: whether someone who may use the
// app has no address or stopped its mails is theirs to say, so say only that no
// mail comes, and reach them another way. Where the app sends none at
// all, a *hostRefusal says why, as mailSend's does: with Cause "mail_off" the
// server has no mail settings, which is its administrator's to change. It needs
// "minLeafen": "1.0.2" in the manifest: an earlier Leafen refuses the call.
func mayMail(people ...string) (map[string]bool, error) {
	answer := struct {
		Mail map[string]bool `json:"mail"`
	}{}
	err := ask(leafenPeople, map[string]any{"people": people, "mail": true}, &answer)
	return answer.Mail, err
}

// peopleNames are the names of people the app knows by their IDs, of those
// whom the run finds in Leafen: one who left, or whom it doesn't find, has none.
// They are for the people who use the app, never for a guest.
func peopleNames(people ...string) (map[string]string, error) {
	answer := struct {
		Names map[string]string `json:"names"`
	}{}
	err := ask(leafenPeople, map[string]any{"people": people, "names": true}, &answer)
	return answer.Names, err
}

// peopleByEmail says whose some email addresses are that the app has already,
// from a calendar outside say, up to 100 a call: the IDs of those people, by the
// address as given. Whoever the run's person doesn't find here is left out, as is
// an address no one here has. Keep the IDs: how many different addresses an app
// may ask of in a day has an end (too_many). It takes "people": {"byEmail": true}
// and "minLeafen": "1.0.2" in the manifest, and a run for a person.
func peopleByEmail(emails ...string) (map[string]string, error) {
	answer := struct {
		People map[string]string `json:"people"`
	}{}
	err := ask(leafenPeopleByEmail, map[string]any{"emails": emails}, &answer)
	return answer.People, err
}

// laterJob is what jobLater sets to be done: the manifest's jobs name Action.
type laterJob struct {
	Action string `json:"action"`
	// ID is the app's own name for it: set again it takes the place of what
	// waits under it.
	ID string `json:"id"`
	// At is when, in RFC 3339 with its zone, up to a year ahead; "" is at once.
	At    string `json:"at,omitempty"`
	Input any    `json:"input,omitempty"`
	// Person runs it as the run's person, by what they let the app do then.
	Person bool `json:"person,omitempty"`
}

// jobLater has one of the app's actions run later, behind what people wait
// for: at least once, and up to five times where it fails, ten seconds each at
// most. It answers when it is due.
func jobLater(job laterJob) (string, error) {
	answer := struct {
		Due string `json:"due"`
	}{}
	err := ask(leafenLater, job, &answer)
	return answer.Due, err
}

// jobDrop takes away what waits under an ID.
func jobDrop(id string) error {
	return ask(leafenLater, map[string]any{"id": id, "drop": true}, &struct{}{})
}

// sqlLater is a statement of a batch (sqlBatch) that sets a job, kept or
// undone with the batch: what is due is there exactly when the data is.
func sqlLater(job laterJob) sqlStep { return sqlStep{Kind: "later", Job: &job} }

// mailLetter is a mail the app sends (the manifest's network.mail): to one of
// its people by their ID, or to an address in the language they read.
type mailLetter struct {
	Person   string
	Email    string
	Language string
	// Say names the mail's words in ui/locales — a table with "subject" and
	// "text" —, filled from Values, in the language of whom it goes to; or
	// Subject and Text are said as they are.
	Say    string
	Values map[string]any
	// Kept fills the words too: each value's name with the ID of a text one of
	// the app's people wrote (mailTextKeep).
	Kept    map[string]string
	Subject string
	Text    string
	// Open has it carry a button that opens the app there; to an address that
	// is a link of their own, which stands Days days.
	Open string
	Days int
	Date *mailDate
	// Files are the app's own files that go with it, by their IDs, 10 MB
	// together, each as it stands now: once this answered, it may be changed or
	// put in the trash.
	Files []string
}

// mailDate is a date for their calendar: ID is the app's own name for it, by
// which a later mail changes or cancels it; Start and End are RFC 3339.
type mailDate struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Start string `json:"start"`
	End   string `json:"end"`
	Place string `json:"place,omitempty"`
	// PlaceKept is the ID of a text kept (mailTextKeep), in place of Place.
	PlaceKept string `json:"placeKept,omitempty"`
	// Text is what else there is to know of it — what to bring, how to come —, up
	// to 2,000 characters on as many lines as you like, and TextKept the ID of a
	// text kept in place of it. They need "minLeafen": "1.0.2" in the manifest: an
	// earlier Leafen refuses the call.
	Text      string `json:"text,omitempty"`
	TextKept  string `json:"textKept,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
	// Organizer is the ID of one of the app's people who invites whom the mail
	// goes to: their calendar asks them to accept, and their answer goes to the
	// organizer's own mail. Whoever gets it sees the organizer's name and address,
	// so the manifest asks for it ("uses": {"invitations": "change"}) and it goes
	// as a plain date where they didn't let the app.
	Organizer string `json:"organizer,omitempty"`
}

// mailSent is what came of a mail. Link is the ID of the link it made for an
// address, "" for none: guestLinkDrop takes it back. Left says that nothing was
// sent though nothing was wrong with it, so reach them another way: the person
// can't use the app ("not_given"), or no mail of the app's goes to them
// ("no_mail").
type mailSent struct {
	Link string
	Left string
}

// mailSend sends a mail, by the server's own mail settings, behind what people
// wait for: it answers once the mail is kept to be sent. In a run that may
// come again — a webhook's, a job's — the very same mail goes once, so put
// nothing in it that is new each time, such as the time now.
func mailSend(letter mailLetter) (mailSent, error) {
	request := map[string]any{}
	if letter.Person != "" {
		request["to"] = map[string]string{"person": letter.Person}
	} else {
		request["to"] = map[string]string{"email": letter.Email, "language": letter.Language}
	}
	for name, value := range map[string]string{"say": letter.Say, "subject": letter.Subject, "text": letter.Text, "open": letter.Open} {
		if value != "" {
			request[name] = value
		}
	}
	if len(letter.Values) > 0 {
		request["values"] = letter.Values
	}
	if len(letter.Kept) > 0 {
		request["kept"] = letter.Kept
	}
	if letter.Days != 0 {
		request["days"] = letter.Days
	}
	if letter.Date != nil {
		request["ics"] = letter.Date
	}
	if len(letter.Files) > 0 {
		request["files"] = letter.Files
	}
	answer := struct {
		Link struct {
			ID string `json:"id"`
		} `json:"link"`
		Left string `json:"left"`
	}{}
	err := ask(leafenMail, request, &answer)
	return mailSent{Link: answer.Link.ID, Left: answer.Left}, err
}

// calendarFile is a date as a calendar's file, for the screen to give: save it
// there as "booking.ics". It has the name a mail with the same ID has (mailLetter.Date),
// so one who takes both has one date, and a later mail that moves it or takes it
// off changes the one from the screen too. It sends nothing, and answers in any
// run, a guest's and one that only reads among them, whether or not the server
// sends mail. Give it the date as your data has it now, Cancelled where it is: the
// latest asked for is the one a calendar goes by. From Leafen 1.0.2 on; an
// earlier one refuses it as not_here.
func calendarFile(date mailDate) (string, error) {
	answer := struct {
		Text string `json:"text"`
	}{}
	err := ask(leafenCalendarFile, date, &answer)
	return answer.Text, err
}

// mailTextKeep keeps a text the run's person wrote, up to 2,000 characters, by
// an ID of the app's own, for a mail that someone with no account sets going to
// say it (mailLetter.Kept): where to come, a meeting's address. It takes what
// the person sent in this very action's input, as they wrote it, and nothing
// the app has from elsewhere; kept again, it takes the place of what was there.
func mailTextKeep(id, text string) error {
	return ask(leafenMailText, map[string]any{"id": id, "text": text}, &struct{}{})
}

// mailTextDrop lets go of a text kept: a mail that names it isn't sent any more.
func mailTextDrop(id string) error {
	return ask(leafenMailText, map[string]any{"id": id, "drop": true}, &struct{}{})
}

// unitRead is one of the drive's departments; Parent is the one it is in.
type unitRead struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent"`
}

type unitPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// unitsRead reads the drive's departments (the manifest's units), and
// unitPeople who is in one, from after on: next is the after to go on with, ""
// at the end.
func unitsRead() ([]unitRead, error) {
	answer := struct {
		Units []unitRead `json:"units"`
	}{}
	err := ask(leafenUnits, map[string]any{}, &answer)
	return answer.Units, err
}

func unitPeople(unit, after string) (people []unitPerson, next string, err error) {
	answer := struct {
		People []unitPerson `json:"people"`
		Next   string       `json:"next"`
	}{}
	err = ask(leafenUnits, map[string]string{"unit": unit, "after": after}, &answer)
	return answer.People, answer.Next, err
}

// followed is a database the app follows for a person: the event of the
// manifest's that it runs, and its data source.
type followed struct {
	Event      string `json:"event"`
	DataSource string `json:"dataSourceId"`
}

// followDatabase has an event of the manifest's with perPerson run for the
// run's person once rows of a database of theirs changed, wherever in the
// pages it is: one the app reads as them, up to 20 for each person. It is told
// a little later and once a minute at most, however many rows changed, and
// says only that they did (told.Event): read the database again. What the app
// changes itself isn't told. A *hostRefusal "gone" is a database that isn't
// there, or that the app can't read as the person.
func followDatabase(event, dataSourceID string) error {
	return ask(leafenFollow, followed{Event: event, DataSource: dataSourceID}, &struct{}{})
}

// unfollowDatabase has it run for that database no more.
func unfollowDatabase(event, dataSourceID string) error {
	return ask(leafenFollow, map[string]any{"event": event, "dataSourceId": dataSourceID, "drop": true}, &struct{}{})
}

// followedDatabases are those the app follows for the run's person now.
func followedDatabases() ([]followed, error) {
	answer := struct {
		Follows []followed `json:"follows"`
	}{}
	err := ask(leafenFollow, map[string]any{}, &answer)
	return answer.Follows, err
}
