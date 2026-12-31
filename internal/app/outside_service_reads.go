package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/directions"
)

// What came from outside is that wherever it came in: a channel's canvas or a
// file in the drive holds the words of someone the agent doesn't work for as a
// page does. Whether a thing did is asked here, of every service that brings
// anything in (bringin.Service's Came), and what an agent was given is noted at
// the one door every service's requests come in by (serveService), its tools'
// too: by the IDs a request names and those in its answer. A service says no
// more than which of its answers give names alone (Service's AgentReads), which
// are counted where one may tell its reader to do something (directions.In);
// one that says nothing, as the next one will, has all of its own counted.

// cameByLink are those of some things that came in by a service, of every
// service that is on: by their IDs, or by a name no ID was given with.
func cameByLink(ctx context.Context, app core.App, by account.Identity, ids, names []string) ([]bringin.Came, error) {
	came := []bringin.Came{}
	for _, service := range mountedServices {
		if len(service.BringIn.Kinds) == 0 || !ServiceOn(service.Name) || len(ids)+len(names) == 0 {
			continue
		}
		kinds := []any{}
		for _, kind := range service.BringIn.Kinds {
			kinds = append(kinds, kind.ID)
		}
		rows := []struct {
			Of      string `db:"bring_in"`
			Brought string `db:"brought_json"`
		}{}
		if err := app.DB().Select("bring_in", "brought_json").From(bringInPartsTable).
			Where(dbx.And(dbx.In("kind", kinds...), dbx.NewExp(`[[brought_json]] != ''`))).All(&rows); err != nil {
			return nil, err
		}
		parts := make([]bringin.PartIn, len(rows))
		for index, row := range rows {
			parts[index].Of = row.Of
			if err := json.Unmarshal([]byte(row.Brought), &parts[index].Brought); err != nil {
				return nil, err
			}
		}
		found, err := service.BringIn.Came(ctx, by, parts, bringin.Asked{IDs: ids, Names: names})
		if err != nil {
			return nil, err
		}
		came = append(came, found...)
	}
	return came, nil
}

// Of the IDs in a request or an answer: a whole word of one, and in an
// answer's JSON a whole value.
var (
	someThingsID  = regexp.MustCompile(`[A-Za-z0-9_-]{8,64}`)
	wholeThingsID = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)
)

var errRequestUnread = errors.New("a request's body isn't what it says it is")

// serviceNamed are the IDs a request may name something by, however they are
// written. A body its handler may read and this can't is an error.
func serviceNamed(service Service, request *http.Request) ([]string, error) {
	words := []string{request.URL.Path}
	for _, given := range request.URL.Query() {
		words = append(words, given...)
	}
	media, _, _ := strings.Cut(strings.ToLower(request.Header.Get("Content-Type")), ";")
	media = strings.TrimSpace(media)
	if media == "" || strings.HasSuffix(media, "json") || strings.HasPrefix(media, "multipart/") || media == "application/x-www-form-urlencoded" {
		said, read, err := requestWords(request)
		if err != nil {
			return nil, err
		}
		if !read {
			return nil, errRequestUnread
		}
		for _, word := range said {
			words = append(words, word.Value)
		}
	}
	ids := map[string]bool{}
	for _, one := range words {
		for _, id := range someThingsID.FindAllString(one, -1) {
			ids[id] = true
			// A path may have several in one word.
			for part := range strings.SplitSeq(id, "-") {
				if len(part) >= 8 {
					ids[part] = true
				}
			}
		}
	}
	named := make([]string, 0, len(ids))
	for id := range ids {
		named = append(named, id)
	}
	if service.AgentNames != nil {
		besides, err := service.AgentNames(request)
		if err != nil {
			return nil, err
		}
		named = append(named, besides...)
	}
	return named, nil
}

// notesServiceReads is the answer to a request of an agent's, noting what of
// it came from outside before the agent has it: its next request may come as
// soon as it does. Anyone else's is as it was.
func notesServiceReads(event *core.RequestEvent, service Service, request *http.Request) (http.ResponseWriter, error) {
	identity, _ := account.FromRequest(request)
	reader := contentReaderOf(event.App, identity.UserID)
	if reader.Agent == "" {
		return event.Response, nil
	}
	reading := account.ReadsAll
	if service.AgentReads != nil {
		reading = service.AgentReads(request)
	}
	noted := &serviceNoted{event: event, reader: reader, reading: reading, looked: map[string]bool{}}
	if reading != account.ReadsNames {
		named, err := serviceNamed(service, request)
		if noted.unread = errors.Is(err, errRequestUnread); err != nil && !noted.unread {
			return nil, err
		}
		noted.named = named
	}
	if request.Header.Get("Upgrade") != "" {
		// What is said on it isn't an answer: it is noted as it opens.
		noted.note(noted.named, nil, nil)
		return event.Response, nil
	}
	return &wordsRead{ResponseWriter: event.Response, words: jsonWords{found: noted.found}, part: noted.part,
		opens: func() {
			if noted.unread {
				keepOutsideRead(event.App, reader.Agent, "")
				return
			}
			noted.note(noted.named, nil, nil)
		}}, nil
}

// serviceNoted notes what an answer of a service's gives.
type serviceNoted struct {
	event   *core.RequestEvent
	reader  contentReader
	reading account.Reading
	named   []string
	// unread says what the request names couldn't be read, while it was answered.
	unread bool
	// looked are the IDs already asked about, ids those of a part that weren't,
	// and names what of it may tell its reader to do something.
	looked     map[string]bool
	ids, names []string
}

func (noted *serviceNoted) found(field, value string) {
	if wholeThingsID.MatchString(value) {
		// Where it gives names alone, a thing is shown by what has its ID as its
		// own: another field's is a mention.
		if (noted.reading == account.ReadsAll || field == "id" || field == "fileId") && !noted.looked[value] {
			noted.looked[value] = true
			noted.ids = append(noted.ids, value)
		}
		return
	}
	if noted.reading != account.ReadsAll && directions.In(value) && !noted.looked[value] {
		noted.looked[value] = true
		noted.names = append(noted.names, value)
	}
}

func (noted *serviceNoted) part() {
	ids, names := noted.ids, noted.names
	noted.ids, noted.names = nil, nil
	if noted.reading == account.ReadsAll {
		noted.note(ids, nil, nil)
	} else {
		noted.note(nil, ids, names)
	}
}

// note keeps that the agent was given the words of any of read, any of listed
// that is shown by a name that may tell it to do something, or such a name of
// what came in, by no ID.
func (noted *serviceNoted) note(read, listed, names []string) {
	app := noted.event.App
	came, err := cameByLink(noted.event.Request.Context(), app, account.Identity{}, slices.Concat(read, listed), names)
	if err != nil {
		// Unread, one may have been: what it sends is asked about.
		app.Logger().Error("leafen outside read: what a service gave an agent not looked up", "error", err)
		keepOutsideRead(app, noted.reader.Agent, "")
		return
	}
	for _, one := range came {
		if slices.Contains(read, one.ID) || slices.ContainsFunc(one.Shown, directions.In) {
			keepOutsideRead(app, noted.reader.Agent, one.ID)
			return
		}
	}
}
