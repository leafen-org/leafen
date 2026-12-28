package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/gorilla/websocket"
)

// A visitor's open tab — at a share link, on a site or at a view link —
// follows what it shows: a change made in the page meanwhile reaches it
// within about a second, without its reading anything again. The tab holds a
// socket, which over HTTP/1.1 takes none of the browser's six connections, and
// says over it, never in an address, what it is at and the pages it shows with
// the marks of what it read of each (public_content_shown.go). The server
// reads each page once for all who follow it through the same source, as any
// visitor's read of it goes — the same authorization, the same projection —
// and tells them what of it changed: {"pageId", "read"} with the page as a
// read answers it, of its graph only the items that changed, and "gone", the
// keys of those no longer there; "whole" where a tab was behind and is given
// all of it, "again" where that is too much and it is to read the page again;
// and "ended" once the source shows the page no more. Nothing is said of a
// change that leaves what they are shown as it was, and nothing ever of who
// is writing or where. (2026-12-27: a page opened by its link stayed as it was
// first read until it was loaded again.)

const publicContentFollowPath = "/public-content/changes"

const (
	// publicContentVisitorsMost bounds the sockets of visitors the server
	// holds, publicContentVisitorsAddress those from one address.
	publicContentVisitorsMost    = 4000
	publicContentVisitorsAddress = 500
	// publicContentVisitorWords is how many words a visitor's socket holds for
	// a slow line; one further behind is closed, and opens again.
	publicContentVisitorWords = 16
	// publicContentVisitorSays is how many times a minute a tab may say which
	// pages it shows: each page anew costs a read of it.
	publicContentVisitorSays = 60
	publicContentVisitorPing = 25 * time.Second
	publicContentVisitorGone = 70 * time.Second
)

var publicContentFollowUpgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

// publicContentVisitor is one open tab's socket.
type publicContentVisitor struct {
	words chan *websocket.PreparedMessage
	close context.CancelFunc
}

// say hands the visitor a word, closing the socket of one that takes none.
func (visitor *publicContentVisitor) say(word *websocket.PreparedMessage) {
	select {
	case visitor.words <- word:
	default:
		visitor.close()
	}
}

func servePublicContentFollow(event *core.RequestEvent) error {
	if !socketOriginAllowed(event.Request, socketOriginsOf(event.App)) {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "This page can't open the public page's changes.")
	}
	follows := publicContentFollowsOf(event.App)
	leave, admitted := follows.admit(requestLimitHolder(event))
	if !admitted {
		event.Response.Header().Set("Retry-After", collaborationSocketRetryAfter)
		return apiError(event, http.StatusTooManyRequests, errorCodeRateLimited, "Too many visitors follow public pages now. Try again shortly.")
	}
	defer leave()
	conn, err := publicContentFollowUpgrader.Upgrade(event.Response, event.Request, nil)
	if err != nil {
		return nil
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(event.Request.Context())
	defer cancel()
	visitor := &publicContentVisitor{words: make(chan *websocket.PreparedMessage, publicContentVisitorWords), close: cancel}
	defer follows.forget(visitor)
	conn.SetReadLimit(maxPublicContentRequestBytes)
	heard := func() { _ = conn.SetReadDeadline(time.Now().Add(publicContentVisitorGone)) }
	heard()
	conn.SetPongHandler(func(string) error { heard(); return nil })
	opener := viewLinkOpenerOf(event)
	go func() {
		defer cancel()
		runGuarded(event.App, "public content follow", func() {
			says := newRequestWindowLimiter(publicContentVisitorSays, time.Minute)
			var source publicContentFollowSource
			for {
				kind, message, err := conn.ReadMessage()
				if err != nil {
					return
				}
				heard()
				if allowed, _ := says.admitN("", 1, time.Now()); !allowed || kind != websocket.TextMessage {
					return
				}
				if !follows.take(event.App, visitor, &source, message, opener) {
					return
				}
			}
		})
	}()
	ping := time.NewTicker(publicContentVisitorPing)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case word := <-visitor.words:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WritePreparedMessage(word); err != nil {
				return nil
			}
		case <-ping.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
				return nil
			}
		}
	}
}

// take follows and leaves the pages a visitor's word names; the first word
// says what the visitor is at, and none after it may say another. It reports
// whether the socket goes on.
func (follows *publicContentFollows) take(
	app core.App, visitor *publicContentVisitor, source *publicContentFollowSource, message []byte, opener viewLinkOpener,
) bool {
	var word publicContentFollowWord
	if err := json.Unmarshal(message, &word); err != nil {
		return false
	}
	if kind := strings.TrimSpace(word.SourceKind); kind != "" {
		if source.kind != "" {
			return false
		}
		*source = publicContentFollowSource{kind: kind, name: strings.TrimSpace(word.Token), secret: strings.TrimSpace(word.Secret)}
		if kind == publicContentSourceSite {
			source.name = strings.TrimSpace(word.SiteSlug)
		}
		if kind != publicContentSourceView {
			source.secret = ""
		}
	}
	if source.kind == "" {
		return false
	}
	for _, pageID := range word.Leave {
		follows.leave(visitor, pageID)
	}
	for _, page := range word.Follow {
		at := *source
		at.pageID = strings.TrimSpace(page.PageID)
		if at.pageID == "" || follows.followed(visitor, at.pageID) >= maxPublicContentFollowedPages {
			return false
		}
		now := time.Now().UTC()
		// A wrong secret counts here as at a read, so following is no way round it.
		var err error
		if at.kind == publicContentSourceView {
			err = admitViewLinkSecret(app, at.name, at.secret, opener, now)
		}
		if err == nil {
			request := at.request()
			_, _, _, err = authorizePublicContentPage(app, &request, at.secret, now)
		}
		if err != nil {
			if !publicContentEnded(err) {
				return false
			}
			visitor.say(publicContentWord(publicContentChange{PageID: at.pageID, Ended: true}))
			continue
		}
		follows.follow(visitor, at, page.Marks)
	}
	return true
}

// publicContentEnded says whether a read was refused because the source shows
// the page to no one, or not to this visitor, rather than for a fault.
func publicContentEnded(err error) bool {
	return errors.Is(err, errPublicContentNotFound) || errors.Is(err, errPublicVisibilityNotFound) || errors.Is(err, errPublicContentInvalid) ||
		errors.Is(err, errViewLinkSecretRequired) || errors.Is(err, errViewLinkSecretWrong)
}

// publicContentWord is a word made once for all it is said to.
func publicContentWord(change publicContentChange) *websocket.PreparedMessage {
	encoded, err := json.Marshal(change)
	if err == nil {
		var word *websocket.PreparedMessage
		if word, err = websocket.NewPreparedMessage(websocket.TextMessage, encoded); err == nil {
			return word
		}
	}
	// What a read answers with always encodes; a word that doesn't is a defect (runGuarded).
	panic(err)
}

// changeOrAgain is change, or the word to read the page again where all of it
// is too much to say at once.
func (reading *publicContentReading) changeOrAgain(app core.App, pageID string, before *publicContentShown) publicContentChange {
	if before != nil || !reading.tooMany {
		change, err := reading.change(app, pageID, before)
		if err == nil {
			return change
		}
		app.Logger().Warn("a followed public page's change wasn't made", "error", err.Error())
	}
	return publicContentChange{PageID: pageID, Again: true}
}

// change is what a page shows now, whole or, of its graph, only the items that
// aren't as they were before with the keys of those gone.
func (reading *publicContentReading) change(app core.App, pageID string, before *publicContentShown) (publicContentChange, error) {
	whole := before == nil
	read := reading.head
	read.Mark, read.Graph = "", make([]graphReadItem, 0, len(reading.keys))
	read.GraphNextCursor, read.GraphHasMore = nil, false
	// The pages listed go only where they changed: an empty list is as before.
	if !whole && reading.shown.pages == before.pages {
		read.Pages, read.PagesNextCursor, read.PagesHasMore = []publicContentPageSummary{}, nil, false
	}
	for _, key := range reading.keys {
		if !whole {
			if mark, had := before.items[key]; had && mark == reading.shown.items[key] {
				continue
			}
		}
		read.Graph = append(read.Graph, reading.items[key])
	}
	var err error
	if read.Pictures, err = publicPictureSignatures(app, read); err != nil {
		return publicContentChange{}, err
	}
	change := publicContentChange{PageID: pageID, Mark: reading.shown.mark, Whole: whole, Read: &read}
	if !whole {
		for key := range before.items {
			if _, still := reading.shown.items[key]; !still {
				change.Gone = append(change.Gone, key)
			}
		}
		slices.Sort(change.Gone)
	}
	return change, nil
}
