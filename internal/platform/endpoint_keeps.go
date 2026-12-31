package platform

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/outbound"
)

// An endpoint's page that keeps things (docs/platform-apps.md "A page that
// opens with the line down"): a television's in a shop, turned off and on
// while the shop has no line, showed nothing, as a page with no origin has no
// storage and nothing it reads is kept. An answer {"packageFile", "keeps":
// true} for an HTML file goes as a page of Leafen's with the app's in a frame,
// still with no origin: the app's page in one document with what it names
// (outbound.InOne), and around it Leafen's own script (keeps/page.js), which
// keeps for it, in this browser, what it asks to have kept, and has a worker
// (keeps/worker.js) open the page as it was sent last when nothing answers.
//
// What is kept is the endpoint's, by its address, and ends with its opening:
// each opening has a name of its own (endpointOpening), which the page comes
// with and asks for as it goes on, and what was kept in another goes. Shut, or
// the app paused by an administrator, a page of that opening is told "aside":
// nothing of it is drawn or handed out, with the line down after that neither,
// and it waits there for the endpoint to open again (endpoint_aside.go). Of one
// shut for long, or the app removed, it is told "shut", and all of it goes; an
// app the server stopped by itself was shut by no one, and is waited for as one
// that fails is.
//
// The page around has Leafen's origin, so it runs that one script, named by
// its digest, and the frame goes nowhere (frame-src): what speaks to the
// script is the app's page as it is in the package.

// The header a page to keep comes with, naming the endpoint's opening, as the
// answer to how that stands does; and the one that names what the page is of.
const (
	keepsHeader      = "Leafen-Keeps"
	keepsStampHeader = "Leafen-Keeps-Stamp"
	keepsShut        = "shut"
	keepsAside       = "aside"
)

// keepsStands is where an endpoint that keeps things says how it stands, by its
// app and its key: all the page around may ask of Leafen besides the endpoint.
const keepsStands = ownPrefix + "keeps/stands/"

var (
	//go:embed keeps/store.js
	keepsStoreScript string
	//go:embed keeps/page.js
	keepsPageScript string
	//go:embed keeps/worker.js
	keepsWorkerScript string
	//go:embed keeps/pointer.js
	keepsPointerScript string
)

// endpointOpening names the opening of an app's public endpoint, "" for one
// that is shut, with the short address it has.
func (service *Service) endpointOpening(request *http.Request, app *installed, key string) (opening, short string, err error) {
	openedAt := ""
	err = service.db.QueryRowContext(request.Context(), `SELECT opened_at, short FROM endpoint_open WHERE app_id = ? AND endpoint = ?`,
		app.manifest.ID, key).Scan(&openedAt, &short)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if service.rootNameHeld(short) {
		short = ""
	}
	return openingName(app.manifest.ID, key, openedAt), short, nil
}

// openingName names an endpoint's opening by when it was: opened anew it is another.
func openingName(appID, key, openedAt string) string {
	sum := sha256.Sum256([]byte(appID + "\n" + key + "\n" + openedAt))
	return hex.EncodeToString(sum[:8])
}

// sayKeeps answers a page that keeps things how its endpoint stands, at an
// address of Leafen's: at the endpoint's own, one that is shut asks for an app
// password first. The page names the opening it is of (?was=), without which it
// is told only whether the endpoint is open. It runs nothing of the app's.
func (service *Service) sayKeeps(response http.ResponseWriter, request *http.Request) {
	outbound.SealAnswer(response.Header())
	response.Header().Set("Cache-Control", "no-store")
	stands := keepsShut
	key := request.PathValue("key")
	if app, held := service.app(request.PathValue("slug")); held && app.manifest.publicEndpoint(key) {
		opening, _, err := service.endpointOpening(request, app, key)
		aside := false
		if err == nil {
			aside, err = service.putAside(request.Context(), app, key, opening, request.URL.Query().Get("was"))
		}
		switch {
		case err != nil:
			response.WriteHeader(http.StatusInternalServerError)
			return
		case opening != "" && app.paused == pausedForRefusals:
			// Of one still open alone: one shut meanwhile is shut, and of one never opened nobody hears that its app is stopped, or here.
			response.WriteHeader(http.StatusServiceUnavailable)
			return
		case opening != "" && app.runs():
			stands = opening
		case aside:
			stands = keepsAside
		}
	}
	response.Header().Set(keepsHeader, stands)
	response.WriteHeader(http.StatusNoContent)
}

// keepsWorkerFile is the worker a page that keeps things has its browser start,
// for the endpoint's address or the short one at the server's root.
func keepsWorkerFile(response http.ResponseWriter, _ *http.Request) {
	header := response.Header()
	header.Set("Content-Type", "text/javascript; charset=utf-8")
	header.Set("Cache-Control", "no-cache")
	header.Set("Service-Worker-Allowed", "/")
	header.Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'")
	header.Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(response, keepsStoreScript+keepsWorkerScript)
}

func scriptDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// serveKept sends an endpoint's page in the page of Leafen's that keeps for
// it, and says whether it did: an endpoint that isn't open to anyone, or a
// file that isn't a page, goes as any other.
func (service *Service) serveKept(response http.ResponseWriter, request *http.Request, app *installed, endpoint endpointPart, name string, page []byte) (bool, error) {
	if !strings.HasPrefix(outbound.PageType(name), "text/html") {
		return false, nil
	}
	opening, short, err := service.endpointOpening(request, app, endpoint.Key)
	if err != nil || opening == "" {
		return false, err
	}
	told, err := json.Marshal(map[string]string{"opening": opening, "digest": app.digest, "version": app.manifest.Version, "short": short})
	if err != nil {
		return false, err
	}
	folder := endpointPath(app.manifest.Slug, endpoint.Key)
	asked, err := service.askedIn(request.Context(), app.manifest.Slug, request.PathValue("path"))
	if err != nil {
		return false, err
	}
	made, err := service.keptPages.made(strings.Join([]string{folder, name, asked, string(told)}, "\n"), func(made *pageMade) error {
		whole, err := outbound.InOne(page, name, asked, folder, func(file string) ([]byte, error) {
			content, _, err := service.file(request.Context(), app.manifest.Slug, sitePrefix+file)
			return content, err
		})
		if errors.Is(err, outbound.ErrTooLong) {
			return nil
		}
		if err != nil {
			return err
		}
		made.scripts, made.page = scriptsAround(whole), pageAround(whole, string(told))
		sum := sha256.Sum256(made.page)
		made.tag, made.gzipped = `"`+hex.EncodeToString(sum[:16])+`"`, appframe.Gzipped(made.page, gzip.DefaultCompression)
		return nil
	})
	if err != nil || made.page == nil {
		return false, err
	}
	header := response.Header()
	outbound.SealAnswer(header)
	folders, stands := service.pageFolders(request, EndpointsPrefix), service.pageFolders(request, keepsStands)
	header.Set("Content-Security-Policy", policyAround(made.scripts, service.framesOutside(request.Context(), endpoint), folders, stands))
	header.Set("Cache-Control", "no-cache")
	header.Set(keepsHeader, opening)
	header.Set(keepsStampHeader, opening+app.digest)
	header.Set("ETag", made.tag)
	if request.Header.Get("If-None-Match") == made.tag {
		response.WriteHeader(http.StatusNotModified)
		return true, nil
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	return true, appframe.WriteBody(response, request, "text/html", name, made.page, func() []byte { return made.gzipped })
}

// deepestAsked is how many folders of the path a page was asked for at say
// where the files it names are.
const deepestAsked = 4

// askedIn is the path a page was asked for at as far as it says where the files
// it names are. Anyone may ask at any path, and each that said so would have the
// page put together anew: a folder the package has none of is as any other.
func (service *Service) askedIn(ctx context.Context, slug, asked string) (string, error) {
	folder := path.Dir(asked + "x")
	if folder == "." {
		return "", nil
	}
	rows, err := service.db.QueryContext(ctx, `SELECT path FROM app_files WHERE slug = ? AND path LIKE ?`, slug, sitePrefix+"%")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	held := map[string]bool{}
	for rows.Next() {
		name := ""
		if err := rows.Scan(&name); err != nil {
			return "", err
		}
		for name = path.Dir(name); name != "."; name = path.Dir(name) {
			held[name+"/"] = true
		}
	}
	parts := strings.Split(folder, "/")
	parts, at := parts[:min(len(parts), deepestAsked)], sitePrefix
	for index, part := range parts {
		if at += part + "/"; !held[at] {
			parts[index] = "-"
		}
	}
	return strings.Join(parts, "/") + "/", rows.Err()
}

// The pages put together last are held for whoever asks next, few and small
// together, and the last whatever its size: putting a large app's together
// takes longer than its run does. One that comes out the same at another path
// is held once. One is put together at a time, as anyone may ask for them; one
// that is too long for a document (outbound.ErrTooLong) is held with no page,
// and goes as one without keeps.
const (
	mostPagesMade      = 32
	mostPagesMadeBytes = 24 << 20
)

type pageMade struct {
	key, tag, scripts string
	page, gzipped     []byte
}

type pagesMade struct {
	making sync.Mutex
	mu     sync.Mutex
	// pages are those held, the one asked for last behind.
	pages []pageMade
}

// made is the page held under a key, or put together by make.
func (held *pagesMade) made(key string, make func(made *pageMade) error) (pageMade, error) {
	if made, is := held.at(key); is {
		return made, nil
	}
	held.making.Lock()
	defer held.making.Unlock()
	made, is := held.at(key)
	if is {
		return made, nil
	}
	made.key = key
	err := make(&made)
	if err == nil {
		held.put(made)
	}
	return made, err
}

func (held *pagesMade) at(key string) (pageMade, bool) {
	held.mu.Lock()
	defer held.mu.Unlock()
	index := slices.IndexFunc(held.pages, func(each pageMade) bool { return each.key == key })
	if index < 0 {
		return pageMade{}, false
	}
	made := held.pages[index]
	held.pages = append(slices.Delete(held.pages, index, index+1), made)
	return made, true
}

func (held *pagesMade) put(made pageMade) {
	held.mu.Lock()
	defer held.mu.Unlock()
	if index := slices.IndexFunc(held.pages, func(each pageMade) bool { return each.tag == made.tag }); index >= 0 {
		made.page, made.gzipped = held.pages[index].page, held.pages[index].gzipped
	}
	held.pages = append(held.pages, made)
	counted, size, last := map[string]bool{}, 0, len(held.pages)-1
	for index := last; index >= 0; index-- {
		if each := held.pages[index]; !counted[each.tag] {
			counted[each.tag] = true
			size += len(each.page) + len(each.gzipped)
		}
		if index < last && (len(held.pages)-index > mostPagesMade || size > mostPagesMadeBytes) {
			held.pages = slices.Delete(held.pages, 0, index+1)
			return
		}
	}
}

// The ground of the page around, seen while the endpoint's page isn't drawn yet,
// each time it opens anew: the browser's white flashed on a television in a dark
// shop. It is the color the page says the screen around it has (its theme-color),
// or dark. Once it is there the frame has its white behind it again (page.js),
// for a page that draws no ground of its own.
const groundUnread = "#111"

// writtenColor is what a page's theme-color may look like to be written in a style.
var writtenColor = regexp.MustCompile(`^[a-zA-Z0-9#(),.%/ +-]{1,64}$`)

// colorAround is the declaration of a page's own color after the dark one, which
// stands where a browser can't read it; "" for none.
func colorAround(color string) string {
	if color = strings.TrimSpace(color); !writtenColor.MatchString(color) {
		return ""
	}
	return ";background-color:" + color
}

// pageAround is Leafen's page around an endpoint's.
func pageAround(whole outbound.PageInOne, told string) []byte {
	page := bytes.Buffer{}
	write := func(parts ...string) {
		for _, part := range parts {
			page.WriteString(part)
		}
	}
	viewport := whole.Viewport
	if viewport == "" {
		viewport = "width=device-width, initial-scale=1"
	}
	write(`<!doctype html><html lang="`, html.EscapeString(whole.Lang), `" data-keeps="`, html.EscapeString(told), `"><head><meta charset="utf-8">`,
		`<meta name="viewport" content="`, html.EscapeString(viewport), `"><title>`, html.EscapeString(whole.Title), `</title>`)
	if whole.Color != "" {
		write(`<meta name="theme-color" content="`, html.EscapeString(whole.Color), `">`)
	}
	if whole.Icon != "" {
		write(`<link rel="icon" href="`, html.EscapeString(whole.Icon), `">`)
	}
	// Named for a screen reader alone: a title comes up as a tip under a pointer left on the page.
	// The color stands last: one whose bracket isn't closed takes in all that is written after it.
	write(`<style>html,body{margin:0;block-size:100%;overflow:hidden}iframe{display:block;border:0;inline-size:100%;block-size:100%}`,
		`html{background-color:`, groundUnread, colorAround(whole.Color), `}</style>`,
		`<script>`, keepsStoreScript, keepsPageScript, `</script></head><body><iframe id="page" aria-label="`, html.EscapeString(whole.Title),
		`" sandbox="allow-scripts allow-forms allow-popups allow-modals allow-downloads"`,
		` allow="autoplay *; fullscreen *; picture-in-picture *; screen-wake-lock *" allowfullscreen srcdoc="`,
		html.EscapeString(string(outbound.PageWithShim(whole.Page, keepsPointerScript))), `"></iframe></body></html>`)
	return page.Bytes()
}

// scriptsAround name the scripts written in the two pages, Leafen's own and the import map.
func scriptsAround(whole outbound.PageInOne) string {
	scripts := scriptDigest(keepsStoreScript+keepsPageScript) + " " + scriptDigest(outbound.StorageShim) + " " + scriptDigest(keepsPointerScript)
	if whole.ImportMap != "" {
		scripts += " " + scriptDigest(whole.ImportMap)
	}
	return scripts
}

// policyAround is the policy of the page around and, as a page written in
// another has that one's, of the endpoint's page in it: its scripts are those
// written here by their digests, the package's in data: addresses, and the
// endpoint's own files. stands is where the page around asks how the endpoint
// stands. The app's page may ask there too, and hears the same of one open,
// shut or paused: how it stands is in a header no page of another origin reads.
// websites has the app's page hold other websites (endpoint_frames.go); the page
// around then keeps the app's frame where it is by itself (keeps/page.js).
func policyAround(scripts string, websites bool, folders, stands []string) string {
	own, frames := "'self'", "'none'"
	if websites {
		frames = "https:"
	}
	if len(folders) > 0 {
		own = strings.Join(folders, " ")
	}
	return strings.Join([]string{
		"default-src 'none'",
		"script-src " + scripts + " data: 'wasm-unsafe-eval' " + own,
		"style-src 'unsafe-inline' data: " + own,
		"img-src data: blob: " + own,
		"font-src data: " + own,
		"media-src data: blob: " + own,
		strings.Join(append([]string{"connect-src blob:", own}, stands...), " "),
		"worker-src 'self' blob:",
		"frame-src " + frames,
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'none'",
		"frame-ancestors 'none'",
	}, "; ")
}
