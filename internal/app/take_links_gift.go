package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// What a link gives now is decided here alone, whoever asks: another Leafen
// reading what it is or taking its file, its page's head, its maker saving
// the file. A link gives (storedTakeLink.Follows)
//
//   - what its things were as its file was made;
//   - what they are now, as its maker asked: what they read of them;
//   - what the web shows of them now, where all of them are on it.
//
// "Now" is as of when it was asked: the file given was begun to be made after
// that, or nothing had changed since it was. Where neither is so it is made
// first, and whoever asked waits, or is told to ask again. The file is known
// by what it hashes to, so what someone was shown and what they take are told
// apart where they differ.

const (
	// takeLinkWaitersMost is how many wait at once for a file to be made.
	takeLinkWaitersMost = 50
	// takeLinkAskedFor is how long one who was told to ask again is taken to
	// have asked when they first did: a thing changed without rest would
	// otherwise be given to no one.
	takeLinkAskedFor = 15 * time.Minute
	// takeLinkAskedHeader says when that was, for them to say it back (?asked=).
	takeLinkAskedHeader = "Leafen-Take-Asked"
)

// takeLinkWaits is how long whoever asks waits for the file to be made, before
// they are told to ask again. Another Leafen on the same network takes one that
// says nothing for three seconds, the connection made in them, for none at all
// (outbound.LeafenAbout).
var takeLinkWaits = 1500 * time.Millisecond

var takeLinkWaiters atomic.Int64

// takeAsk is what was asked: when, and which file where their window showed one.
type takeAsk struct {
	since  time.Time
	sha256 string
	// shown says a file was named.
	shown bool
}

var takeSHA256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func takeAskOf(request *http.Request) takeAsk {
	now, query := time.Now(), request.URL.Query()
	ask := takeAsk{since: now, sha256: query.Get("sha256"), shown: query.Has("sha256")}
	if first, err := strconv.ParseInt(query.Get("asked"), 10, 64); err == nil {
		ask.since = takeAskedSince(first, now)
	}
	return ask
}

// takeAskedSince is when one who says they first asked then is taken to have
// asked: now, where that is too long ago or hasn't come.
func takeAskedSince(first int64, now time.Time) time.Time {
	if at := time.UnixMilli(first); at.Before(now) && now.Sub(at) <= takeLinkAskedFor {
		return at
	}
	return now
}

// takeLinkLater is a link whose file is being made, or couldn't be for now.
type takeLinkLater struct{ asked time.Time }

func (takeLinkLater) Error() string { return "the link's file isn't made yet" }

// takeLinkGift is what a link gives at one moment.
type takeLinkGift struct {
	Link  storedTakeLink
	About bringin.About
	// Key is the file's name in the links' folder, Bytes its size and SHA256 what it hashes to.
	Key    string
	Bytes  int64
	SHA256 string
	// Reach is how much of the things could be had as it was made, "" where
	// the link gives what it was made of whatever becomes of them.
	Reach string
}

// tag names the file for a reading cut short to go on of the same (If-Range).
func (gift takeLinkGift) tag() string { return `"` + gift.SHA256 + `"` }

// takeLinkGiftAt is what the link a token opens gives a request now.
func takeLinkGiftAt(event *core.RequestEvent, token string, ask takeAsk) (takeLinkGift, error) {
	link, err := loadTakeLinkByToken(event.App, token)
	if err != nil {
		return takeLinkGift{}, err
	}
	return takeLinkGiftOf(event.Request.Context(), event.App, link, ask)
}

// takeLinkGiftOf is what a link gives one who asks: errTakeLinkGone for
// nothing, errTakeLinkChanged where it isn't what their window showed any
// more, takeLinkLater where it isn't made yet.
func takeLinkGiftOf(ctx context.Context, app core.App, link storedTakeLink, ask takeAsk) (takeLinkGift, error) {
	deadline, waiting := time.Now().Add(takeLinkWaits), false
	for {
		standing, err := takeLinkStandingOf(ctx, app, link)
		if err != nil {
			return takeLinkGift{}, err
		}
		if standing.Stopped != nil {
			return takeLinkGift{}, errTakeLinkGone
		}
		if link, err = followTakeLinkSite(app, link, standing); err != nil {
			return takeLinkGift{}, err
		}
		gift, gives, err := takeLinkGives(app, link, standing, ask)
		if err != nil || gives {
			return gift, err
		}
		if link.State == takeLinkFailed && (link.Follows == takeLinkAsMade || link.Mark == standing.Mark) {
			// It couldn't be made of what is there, which hasn't changed since.
			return takeLinkGift{}, errTakeLinkGone
		}
		if !waiting {
			if takeLinkWaiters.Add(1) > takeLinkWaitersMost {
				takeLinkWaiters.Add(-1)
				return takeLinkGift{}, takeLinkLater{asked: ask.since}
			}
			waiting = true
			defer takeLinkWaiters.Add(-1)
		}
		if err := waitForTakeLink(ctx, app, link, ask, deadline); err != nil {
			return takeLinkGift{}, err
		}
		if link, err = loadStandingTakeLink(app, link.ID); err != nil {
			return takeLinkGift{}, err
		}
	}
}

// takeLinkGives is the file a link has for one who asks, false where it has to be made.
func takeLinkGives(app core.App, link storedTakeLink, standing takeStanding, ask takeAsk) (takeLinkGift, bool, error) {
	gift := takeLinkGift{Link: link, Key: link.FileKey, Bytes: link.FileBytes, SHA256: link.FileSHA256}
	follows := link.Follows != takeLinkAsMade
	if follows {
		gift.Reach = standing.Reach
	}
	has := link.FileKey != "" && (!follows || takeLinkFileStands(app, link.FileKey, link.FileBytes))
	switch {
	case ask.shown && has && ask.sha256 == link.FileSHA256 && (!follows || link.Reach == standing.Reach):
	case ask.shown && !has && link.State == takeLinkPacking && !follows:
		return gift, false, nil
	case ask.shown:
		if !follows || !takeSHA256Pattern.MatchString(ask.sha256) {
			return gift, false, errTakeLinkChanged
		}
		kept, found, err := keptTakeLinkFile(app, link.ID, ask.sha256, time.Now())
		if err != nil {
			return gift, false, err
		}
		if !found || kept.Reach != standing.Reach || !takeLinkFileStands(app, kept.Key, kept.Bytes) {
			return gift, false, errTakeLinkChanged
		}
		// What it says of itself is in the file: the link's own is of another.
		gift.Key, gift.Bytes, gift.SHA256 = kept.Key, kept.Bytes, ask.sha256
		return gift, true, nil
	case !has:
		return gift, false, nil
	case follows && (link.Mark != standing.Mark || standing.Mark == "") && (link.MadeAt < ask.since.UnixMilli() || link.Reach != standing.Reach):
		return gift, false, nil
	}
	return gift, true, json.Unmarshal([]byte(link.AboutJSON), &gift.About)
}

func takeLinkFileStands(app core.App, key string, bytes int64) bool {
	info, err := os.Stat(filepath.Join(takeLinkFolder(app), key))
	return err == nil && takeLinkFilePattern.MatchString(key) && info.Mode().IsRegular() && info.Size() == bytes
}

// waitForTakeLink has a link's file made where nothing makes it, and waits
// until it is or the time to is over (takeLinkLater).
func waitForTakeLink(ctx context.Context, app core.App, link storedTakeLink, ask takeAsk, deadline time.Time) error {
	later := takeLinkLater{asked: ask.since}
	over := time.NewTimer(time.Until(deadline))
	defer over.Stop()
	if link.State == takeLinkPacking {
		// A job makes it: its maker made the link, or its file anew.
		look := time.NewTicker(100 * time.Millisecond)
		defer look.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-over.C:
				return later
			case <-look.C:
				if now, err := loadStandingTakeLink(app, link.ID); err != nil || now.State != takeLinkPacking {
					return err
				}
			}
		}
	}
	turn := takeLinkPacks.after(app, link.ID, ask.since, func(ctx context.Context, began time.Time) error {
		return packFollowingTakeLink(ctx, app, link.ID, began)
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-over.C:
		return later
	case <-turn.done:
	}
	if turn.err != nil && !errors.Is(turn.err, errTakeLinkGone) {
		app.Logger().Warn("a take link's file wasn't made for now", "linkId", link.ID, "error", turn.err)
		return later
	}
	return nil
}
