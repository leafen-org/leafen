package drive

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/store"
	v3 "leafen.org/leafen/internal/drive/v3"
	"leafen.org/leafen/internal/keptzstd"
	"leafen.org/leafen/internal/servedfiles"
	"leafen.org/leafen/internal/webscreens"
)

// The office's editors run its own engines (engine_packages.go): the drive
// runs a package's code as its own screens' under /office/, where it acts
// with the person's sign-in, and serves it to every drive person, as the
// drive is theirs — someone in no organization of the documents, who has the
// drive alone, opens their files in it too — and, with no sign-in, to
// whoever reads a file open to anyone with its link or published to the web
// (engineReader).

const engineRoot = "/office/engine/"

// EngineFrameRoute is where a frame with no origin of its own reads a
// package's files, at an address made for its person (serveEngine): a page's
// file opens in a package's screen there (engine_openers.go), and the
// documents' preview of a Word file or a deck reads the office's editors'
// faces there (app.Service's FrameRoutes). The office's own Hangul editor's
// frame gets its files through its page instead.
const EngineFrameRoute = "GET " + engineRoot + "{hash}/{person}/{file...}"

// devEngine is nil in every build but a development one, which may name a
// folder to serve the Word, Excel and PowerPoint package from (engine_dev.go).
var devEngine *enginePackage

// engineFor is the named package for a person, or for whoever was given its
// address with no sign-in (engineReader).
func (service *Service) engineFor(_ context.Context, userID, name string) (enginePackage, bool, error) {
	read, known := engines[name]
	if userID == "" || !known {
		return enginePackage{}, false, nil
	}
	if devEngine != nil && name == "office" {
		return *devEngine, true, nil
	}
	pkg, err := read()
	if err != nil {
		return enginePackage{}, false, err
	}
	return pkg, true, nil
}

// engineReader is whom a screen that asks for a package is to have its
// address for: the person signed in, or with no sign-in whoever reads the file
// it names, while that is open to anyone with the link; "" for no one. A file
// published to the web, named by its token ("published"), is read as anyone
// reads it, signed in or not, while whoever may read it there asks
// (v3/publish.go).
func (service *Service) engineReader(request *http.Request, name string) (string, error) {
	if token := request.URL.Query().Get("published"); token != "" {
		if _, open := service.api.PublishedBy(request, token); !open {
			return "", nil
		}
		return service.anyoneReads(request, name)
	}
	if identity, signedIn := account.FromRequest(request); signedIn {
		return identity.UserID, nil
	}
	file := request.URL.Query().Get("file")
	if file == "" || !v3.NoSignIn(request) {
		return "", nil
	}
	_, open, err := service.api.ReadWithNoSignIn(request.Context(), file)
	if err != nil || !open {
		return "", err
	}
	return service.anyoneReads(request, name)
}

// anyoneReads is whom a package's address is for where whoever reads a file
// reads it as anyone: no one's.
func (service *Service) anyoneReads(request *http.Request, name string) (string, error) {
	_, has, err := service.engineFor(request.Context(), v3.AnonymousID, name)
	if err != nil || !has {
		return "", err
	}
	return v3.AnonymousID, nil
}

// engineByHash is the person's package whose files are under hash.
func (service *Service) engineByHash(ctx context.Context, userID, hash string) (enginePackage, bool, error) {
	for name := range engines {
		pkg, found, err := service.engineFor(ctx, userID, name)
		if err != nil {
			return enginePackage{}, false, err
		}
		if found && pkg.Hash == hash {
			return pkg, true, nil
		}
	}
	return enginePackage{}, false, nil
}

// engineKey is the key the addresses the engines' files are given under are
// signed with: the drive's own, kept with its data, so that an address stays
// the same from day to day and when the server starts anew.
func (service *Service) engineKey(ctx context.Context) ([]byte, error) {
	data, err := service.opened()
	if err != nil {
		return nil, err
	}
	if kept := service.engines.Load(); kept != nil && kept.of == data {
		return kept.key, nil
	}
	key, err := data.KeptKey(ctx, "engines")
	if err != nil {
		return nil, err
	}
	service.engines.Store(&engineSigner{of: data, key: key})
	return key, nil
}

// engineSigner is that key as read, of the drive's file as it was opened
// then: a file opened after, put back from a backup, has its own.
type engineSigner struct {
	of  *store.Store
	key []byte
}

// engineAddress is the part of the engines' address that names whom they
// are served to, signed: a page loads the engines' modules with no sign-in
// of its own (a browser's module loading sends none). It lasts, so a browser
// keeps the files — a program anyone can have, and nothing of anyone's — and
// doesn't read them again until the package is another; whether the person
// may have the package is asked at each file all the same.
func engineAddress(key []byte, userID, hash string) string {
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "%s|%s", userID, hash)
	return userID + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// addressed is the person an engines' address names, when it is signed. What
// follows the signature after a dot is the page's own, another address of the
// same files: a module that broke as a page read it stays broken there at its
// address for as long as the page does (office-web/src/read.ts).
func addressed(key []byte, part, hash string) string {
	userID, signed, _ := strings.Cut(part, ".")
	signed, _, _ = strings.Cut(signed, ".")
	if signed == "" || !hmac.Equal([]byte(engineAddress(key, userID, hash)), []byte(userID+"."+signed)) {
		return ""
	}
	return userID
}

// serveEngine answers /office/engine/info — whether the person has a
// package (the Word, Excel and PowerPoint one, or another named by "for"), and the address
// its files are under; with no sign-in, for the file named by "file", and for
// a file published to the web named by "published"
// (engineReader) — and the files themselves under
// /office/engine/<hash>/<person>/, kept by browsers for good: a package that changed
// has another hash, and its old addresses name nothing, so a screen open on
// the old one opens the new one again. The files answer any origin: a page's
// file opens in a package's screen in a frame with no origin of its own
// (engine_openers.go), which loads them from there, while the office's own
// Hangul editor has its page read the studio's files and hand them over
// (office-web/src/hangulFrame.ts).
func (service *Service) serveEngine(response http.ResponseWriter, request *http.Request) {
	rest := strings.TrimPrefix(request.URL.Path, engineRoot)
	if request.URL.Path == engineInfoPath {
		name := request.URL.Query().Get("for")
		if name == "" {
			name = "office"
		}
		reader, err := service.engineReader(request, name)
		var pkg enginePackage
		var found bool
		if err == nil {
			pkg, found, err = service.engineFor(request.Context(), reader, name)
		}
		if err != nil {
			http.Error(response, "the editors can't be read now", http.StatusServiceUnavailable)
			return
		}
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Cache-Control", "no-store")
		answer := engineInfoWire{Available: found}
		if found {
			key, err := service.engineKey(request.Context())
			if err != nil {
				http.Error(response, "the editors can't be read now", http.StatusServiceUnavailable)
				return
			}
			answer.Base = engineRoot + pkg.Hash + "/" + engineAddress(key, reader, pkg.Hash) + "/"
			answer.Version = &pkg.Version
		}
		_ = json.NewEncoder(response).Encode(answer)
		return
	}
	if request.URL.Path == engineFileListPath {
		service.serveEngineFiles(response, request)
		return
	}
	// A blank file of a kind, from the package's own blank templates, which
	// the drive's New makes a file of.
	if name, ok := strings.CutPrefix(rest, "template/"); ok {
		service.serveTemplate(response, request, name)
		return
	}
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) != 3 || parts[2] == "" {
		http.NotFound(response, request)
		return
	}
	key, err := service.engineKey(request.Context())
	if err != nil {
		http.Error(response, "the editors can't be read now", http.StatusServiceUnavailable)
		return
	}
	pkg, found, err := service.engineByHash(request.Context(), addressed(key, parts[1], parts[0]), parts[0])
	if err != nil {
		http.Error(response, "the editors can't be read now", http.StatusServiceUnavailable)
		return
	}
	if !found {
		http.NotFound(response, request)
		return
	}
	if parts[2] == engineSizes {
		serveEngineSizes(response, engineRoot+parts[0]+"/"+parts[1]+"/", pkg)
		return
	}
	name := path.Clean("ui/" + parts[2])
	if !strings.HasPrefix(name, "ui/") {
		http.NotFound(response, request)
		return
	}
	// Only a file answers, by its own name: the file server would answer a
	// folder with the index.html in it, or a list of what it holds.
	info, err := fs.Stat(pkg.Files, name)
	if err == nil && info.IsDir() {
		http.NotFound(response, request)
		return
	}
	// So whatever way a page of the package's goes below, it goes by this name, with its policy.
	if strings.HasSuffix(name, ".html") {
		enginePagePolicy(response.Header())
	}
	if errors.Is(err, fs.ErrNotExist) {
		// One the package keeps compressed (engine_zstd.go), or one it draws with and doesn't carry, read from its
		// maker by the server (engine_fetched.go).
		if !service.serveEngineKept(response, request, pkg, name) {
			service.serveFetched(response, request, pkg, name)
		}
		return
	}
	response.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	webscreens.AnswerEveryOrigin(response.Header())
	if err == nil {
		// However it is sent, a page that keeps it for good tells by its size whether it came whole (shared-web/src/engineFiles.ts).
		keptzstd.SayUnpacked(response.Header(), info.Size())
	}
	if service.serveEngineGzipped(response, request, pkg, name) {
		return
	}
	serveEngineFile(response, request, pkg.Files, name)
}

// enginePagePolicy is a package's page's: its screen for a page's file,
// which a Leafen page frames with no origin of its own (engine_openers.go),
// and the pages that screen frames in turn, as the Hangul screen frames its
// studio. Each has no origin wherever it is opened, as an app's page has
// none — it reaches nothing of Leafen's as the server's own, and the window
// that frames it answers its calls — so it may be framed by a page with no
// origin, which no X-Frame-Options or frame-ancestors can name.
func enginePagePolicy(header http.Header) {
	header.Del("X-Frame-Options")
	header.Set("Content-Security-Policy", "sandbox allow-scripts allow-forms")
}

// serveEngineFile answers one of a package's files as it is. A screen's page
// is asked for by its own name — a page's file opens in the package's
// index.html (engine_openers.go) — so the file goes as asked, where the file
// server would send a request for an index.html on to its folder by the
// request's address.
func serveEngineFile(response http.ResponseWriter, request *http.Request, files fs.FS, name string) {
	served := request.Clone(request.Context())
	served.URL.Path = "/"
	http.ServeFileFS(response, served, files, name)
}

// blankTemplates are the packages' blank files a new file of a kind starts
// as, by the package that has each.
var blankTemplates = map[string]string{"blank.docx": "office", "blank.xlsx": "office", "blank.pptx": "office", "blank.hwpx": "hwp"}

// serveTemplate answers a blank template to a person who has its package.
func (service *Service) serveTemplate(response http.ResponseWriter, request *http.Request, name string) {
	identity, _ := account.FromRequest(request)
	which, known := blankTemplates[name]
	if !known {
		unavailable(response, http.StatusNotFound, "not_found", "There is no blank file of this kind here.")
		return
	}
	pkg, found, err := service.engineFor(request.Context(), identity.UserID, which)
	if err != nil {
		unavailable(response, http.StatusServiceUnavailable, "service_unavailable", "The editors can't be read now.")
		return
	}
	if !found {
		unavailable(response, http.StatusNotFound, "not_found", "There is no blank file of this kind here.")
		return
	}
	// Asked again each time: its address stays when the package's version brings a new one.
	response.Header().Set("Cache-Control", "private, no-cache")
	// A Word file, a spreadsheet and a presentation start in the language
	// their person reads Leafen in (engine_template_language.go).
	if kind := map[string]string{"blank.docx": docxType, "blank.xlsx": xlsxType, "blank.pptx": pptxType}[name]; kind != "" && service.checks.Language != nil {
		if code, err := service.checks.Language(request.Context(), identity.UserID); err == nil {
			if blank, err := fs.ReadFile(pkg.Files, "templates/"+name); err == nil {
				if theirs := blankInLanguage(name, blank, code); theirs != nil {
					servedfiles.ServeSignedIn(response, request, servedfiles.File{Name: name, Type: kind}, bytes.NewReader(theirs))
					return
				}
			}
		}
	}
	http.ServeFileFS(response, request, pkg.Files, "templates/"+name)
}
