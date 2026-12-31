package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/servedfiles"
)

// What a take link answers to whoever holds it, a person's browser or
// another Leafen, with no login: what it is (bringin.About), and its file,
// from any byte on. A link that gives nothing says only that, whether it was
// turned off, never was, or its maker may no longer share the thing.

const (
	// A link's file is read by takeLinkAtOnce at a time, and one address begins
	// takeLinkAMinute a minute, of all links: counted by the link, anyone could
	// keep everyone else from one many know. Past them another server waits and goes on.
	takeLinkAtOnce  = 4
	takeLinkAMinute = 30
	// takeLinkLooksEvery is how often how its things stand is looked at while
	// its file is taken, once for however many take it.
	takeLinkLooksEvery = 2 * time.Second
	takeLinkBusyWait   = 5 * time.Second
)

var takeLinkDownloads = &takeLinkReaders{
	readers: map[string]map[*takeLinkReader]bool{}, begun: newRequestHolderLimiter(takeLinkAMinute, time.Minute),
	looks: map[string]*takeLinkLook{},
}

type takeLinkReaders struct {
	mu      sync.Mutex
	readers map[string]map[*takeLinkReader]bool
	begun   *requestHolderLimiter
	looks   map[string]*takeLinkLook
}

// takeLinkLook is how a link was last found to stand while its file is taken.
type takeLinkLook struct {
	mu       sync.Mutex
	at       time.Time
	standing takeStanding
}

func registerPublicTakeRoutes(event *core.ServeEvent) {
	event.Router.Route(publicTakeAboutMethod, apiRoot+publicTakeAboutPath, readPublicTakeLink)
	event.Router.Route(publicTakeFileMethod, apiRoot+publicTakeFilePath, downloadPublicTakeLink)
	event.Router.Route(publicTakeAtMethod, apiRoot+publicTakeAtPath, findPublicTakeLink)
	registerAppDocumentRoute(event, takeLinkPagePath, servePublicTakeDocument)
	startTakeLinkSweep(event)
}

// begin counts a reading of a link's file in, or says how long to wait.
func (downloads *takeLinkReaders) begin(ctx context.Context, app core.App, gift takeLinkGift, file *os.File, by requestHolders) (*takeLinkReader, time.Duration) {
	id := gift.Link.ID
	downloads.mu.Lock()
	defer downloads.mu.Unlock()
	if len(downloads.readers[id]) >= takeLinkAtOnce {
		return nil, takeLinkBusyWait
	}
	if admitted, wait := downloads.begun.admit(by, time.Now()); !admitted {
		return nil, wait
	}
	look := downloads.looks[id]
	if look == nil {
		look = &takeLinkLook{}
		downloads.looks[id] = look
	}
	reader := &takeLinkReader{file: file, ctx: ctx, cut: make(chan struct{}), app: app, gift: gift, look: look, looked: time.Now()}
	if downloads.readers[id] == nil {
		downloads.readers[id] = map[*takeLinkReader]bool{}
	}
	downloads.readers[id][reader] = true
	return reader, 0
}

func (downloads *takeLinkReaders) end(id string, reader *takeLinkReader) {
	downloads.mu.Lock()
	defer downloads.mu.Unlock()
	delete(downloads.readers[id], reader)
	if len(downloads.readers[id]) == 0 {
		delete(downloads.readers, id)
		delete(downloads.looks, id)
	}
}

// cut ends every reading of a link's file where it is.
func (downloads *takeLinkReaders) cut(id string) {
	downloads.mu.Lock()
	defer downloads.mu.Unlock()
	for reader := range downloads.readers[id] {
		close(reader.cut)
	}
	delete(downloads.readers, id)
	delete(downloads.looks, id)
}

// takeLinkReader is a link's file as one download reads it, until it is cut.
// It shows no more of the file than reading and seeking: one seen to be a
// file is handed to the system whole, which sends it to its end past any cut.
type takeLinkReader struct {
	file *os.File
	ctx  context.Context
	cut  chan struct{}
	// What it reads of which link, and when how that stands was last looked at.
	app    core.App
	gift   takeLinkGift
	look   *takeLinkLook
	looked time.Time
}

// stands says the file may still be read: the link gives, and no less of its
// things may be had than as it was made. What can't be read for now stops nothing.
func (reader *takeLinkReader) stands() bool {
	now := time.Now()
	if now.Sub(reader.looked) < takeLinkLooksEvery {
		return true
	}
	reader.looked = now
	reader.look.mu.Lock()
	defer reader.look.mu.Unlock()
	if now.Sub(reader.look.at) >= takeLinkLooksEvery {
		// The link as it is by now: one whose thing was published since goes with its site.
		link, err := loadStandingTakeLink(reader.app, reader.gift.Link.ID)
		if errors.Is(err, errTakeLinkGone) {
			return false
		}
		standing := takeStanding{}
		if err == nil {
			standing, err = takeLinkStandingOf(reader.ctx, reader.app, link)
		}
		// dropped read: a file begun to be given while it stood; unread for now, it is looked at again two seconds on
		if err != nil {
			return true
		}
		reader.look.at, reader.look.standing = now, standing
	}
	return reader.look.standing.Stopped == nil && (reader.gift.Reach == "" || reader.gift.Reach == reader.look.standing.Reach)
}

func (reader *takeLinkReader) Seek(offset int64, whence int) (int64, error) {
	return reader.file.Seek(offset, whence)
}

func (reader *takeLinkReader) Read(data []byte) (int, error) {
	select {
	case <-reader.cut:
		return 0, errTakeLinkGone
	case <-reader.ctx.Done():
		return 0, reader.ctx.Err()
	default:
	}
	if !reader.stands() {
		return 0, errTakeLinkGone
	}
	return reader.file.Read(data)
}

func takeLinkPublicHeaders(event *core.RequestEvent) {
	header := event.Response.Header()
	header.Set("Cache-Control", "private, no-store, no-transform")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex")
	header.Set("X-Content-Type-Options", "nosniff")
	// Another Leafen reads no answer of another type (outbound.LeafenLink): a
	// refusal is one of this link's words too. A file has its own.
	header.Set("Content-Type", bringin.AboutMediaType)
}

// readPublicTakeLink answers what a link gives, before its file is asked for.
func readPublicTakeLink(event *core.RequestEvent) error {
	takeLinkPublicHeaders(event)
	ask := takeAskOf(event.Request)
	ask.shown = false
	gift, err := takeLinkGiftAt(event, event.Request.PathValue("token"), ask)
	if err != nil {
		return takeLinkError(event, err, "read")
	}
	event.Response.Header().Set("ETag", gift.tag())
	event.Response.Header().Set("Content-Type", bringin.AboutMediaType)
	event.Response.WriteHeader(http.StatusOK)
	return json.NewEncoder(event.Response).Encode(gift.About)
}

// downloadPublicTakeLink gives the file, from the byte asked for. One who was
// shown what it is names that by what it hashes to (?sha256=, which a
// browser's own download can say too), and is refused another.
func downloadPublicTakeLink(event *core.RequestEvent) error {
	takeLinkPublicHeaders(event)
	gift, err := takeLinkGiftAt(event, event.Request.PathValue("token"), takeAskOf(event.Request))
	if err != nil {
		return takeLinkError(event, err, "file")
	}
	return serveTakeLinkFile(event, gift, true)
}

// serveTakeLinkFile gives what a link gives as a file; counted says it is anyone's asking,
// who waits their turn, and not its maker's.
func serveTakeLinkFile(event *core.RequestEvent, gift takeLinkGift, counted bool) error {
	link := gift.Link
	file, err := openTakeLinkFile(event.App, gift)
	if errors.Is(err, os.ErrNotExist) {
		if err := loseTakeLinkFile(event.App, link); err != nil {
			return takeLinkError(event, err, "file-lost")
		}
		return takeLinkError(event, errTakeLinkGone, "file")
	}
	if err != nil {
		return takeLinkError(event, err, "file-open")
	}
	defer file.Close()
	var content io.ReadSeeker = file
	if counted {
		reader, wait := takeLinkDownloads.begin(event.Request.Context(), event.App, gift, file, requestAddressHolders(event))
		if reader == nil {
			event.Response.Header().Set("Retry-After", strconv.Itoa(requestWindowRetryAfter(wait)))
			return apiError(event, http.StatusTooManyRequests, errorCodeTakeLinkLimited, "Many are taking this now. Wait a little and go on.")
		}
		defer takeLinkDownloads.end(link.ID, reader)
		content = reader
	}
	// One stretch at a time: several at once would send the file many times over.
	if strings.Contains(event.Request.Header.Get("Range"), ",") {
		event.Request.Header.Del("Range")
	}
	header := event.Response.Header()
	header.Set("ETag", gift.tag())
	header.Set("Content-Type", bringin.FileMediaType)
	header.Set("Content-Disposition", servedfiles.Disposition("attachment", takeLinkFileName(link)))
	http.ServeContent(event.Response, event.Request, "", time.Time{}, content)
	return nil
}

func takeLinkFileName(link storedTakeLink) string {
	name := strings.Map(func(letter rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, letter) || letter < ' ' {
			return ' '
		}
		return letter
	}, link.Title)
	if name = strings.Trim(strings.Join(strings.Fields(name), " "), ". "); name == "" {
		name = "Leafen"
	}
	return name + bringin.Extension
}

// loseTakeLinkFile says of a link whose file is gone from the disk — data
// brought back without it — that it has to be made anew. It isn't made by
// itself: what it holds would be what is there now, which its maker hasn't
// seen. That of one that follows its things is made as it is asked for.
func loseTakeLinkFile(app core.App, link storedTakeLink) error {
	why, err := json.Marshal(takeLinkSaid{Code: errorCodeTakeLinkFileLost})
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_take_links}} SET [[state]]='failed',[[error_code]]={:why},[[file_key]]='',[[file_bytes]]=0,
			[[file_sha256]]='',[[mark]]='',[[about_json]]='',[[updated]]={:now}
		WHERE [[id]]={:id} AND [[state]]='on' AND [[file_key]]={:key}`).
		Bind(dbx.Params{"why": string(why), "now": time.Now().UnixMilli(), "id": link.ID, "key": link.FileKey}).Execute()
	return err
}

// findPublicTakeLink answers the token of the link to a published page, by
// the page's public address: whoever reads the page may take it where its
// maker lets them, and a page that isn't let go says so. A link that gives
// more than the web shows is no one's to find by it: that of a page whose
// database alone is published gives the page.
func findPublicTakeLink(event *core.RequestEvent) error {
	takeLinkPublicHeaders(event)
	pageID, err := publishedPageAt(event.App, event.Request.URL.Query().Get("address"))
	if err != nil {
		return takeLinkError(event, err, "address")
	}
	links := []storedTakeLink{}
	if err := event.App.DB().NewQuery(`SELECT ` + takeLinkColumns + ` FROM {{leafen_take_links}}
		WHERE [[state]]!='off' AND json_array_length([[things_json]])=1
			AND json_extract([[things_json]],'$[0].kind')={:kind} AND json_extract([[things_json]],'$[0].id')={:page}
		ORDER BY [[created]] DESC,[[id]]`).Bind(dbx.Params{"kind": bringin.KindPage, "page": pageID}).All(&links); err != nil {
		return takeLinkError(event, err, "find")
	}
	for _, link := range links {
		standing, err := takeLinkStandingOf(event.Request.Context(), event.App, link)
		if err != nil {
			return takeLinkError(event, err, "find-stands")
		}
		if standing.Stopped != nil || !standing.Public || link.State == takeLinkFailed && link.Mark == standing.Mark {
			continue
		}
		token, err := decryptAdministratorSetting(event.App, link.TokenSealed)
		if err != nil {
			// The server's key opens it no more (settings_key_forget.go): whoever has the link goes on by it alone.
			event.App.Logger().Warn("a take link's address isn't to be read any more", "linkId", link.ID, "error", err)
			continue
		}
		return event.JSON(http.StatusOK, publicTakeAtResponse{Token: token})
	}
	return takeLinkError(event, errTakeLinkGone, "find")
}

// publishedPageAt is the page a public address of this server's shows
// anyone: a site's or a shared page's, or the one under it its "?page=" names.
func publishedPageAt(app core.App, address string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || len(address) > 2000 {
		return "", errTakeLinkGone
	}
	path := parsed.Path
	if atRoot := pagesAddressAtRoot(path); atRoot != "" {
		path = atRoot
	}
	source, key := "", ""
	for prefix, named := range map[string]string{"/site/": publicContentSourceSite, "/share/": publicContentSourceShare} {
		if rest, under := strings.CutPrefix(path, prefix); under {
			source, key = named, strings.TrimSuffix(rest, "/")
		}
	}
	pages := []string{}
	if page := strings.TrimSpace(parsed.Query().Get("page")); page != "" {
		pages = append(pages, page)
	}
	authorization, err := authorizePublicPreview(app, source, key, pages, time.Now().UTC())
	if errors.Is(err, errPublicVisibilityNotFound) || isPermissionDenied(err) {
		return "", errTakeLinkGone
	}
	if err != nil {
		return "", err
	}
	if len(pages) == 1 {
		return pages[0], nil
	}
	return authorization.RootPageID, nil
}
