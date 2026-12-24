// Package drive is Leafen Drive: a drive — My Drive, shared drives, sharing,
// versions, trash, search — and the office editors that open its Word, Excel,
// PowerPoint and Hangul files in place. It is a service beside the documents
// (internal/app) and never imports them: who a request is comes from
// internal/account, the server's further checks about a person come as
// account.Checks when its routes are wired, and its data is its own file,
// drive.db (internal/drive/store). The organization its people and shared
// drives are in — units, settings, allowlisted domains — is the one the family
// of services shares (internal/directory), which the drive is handed; the admin
// console that changes it is in the drive's screens, and its API answers under
// the drive's path.
//
// It answers under two paths, each mounted by the program's entry:
//
//   - /drive/ — the drive's screens and its API (/drive/v3/, in Google Drive
//     API v3's shape);
//   - /office/ — the per-kind entrances and editors (/office/document,
//     /office/spreadsheets, /office/presentation, /office/hwp) and the WOPI
//     host editors reach files through (/office/wopi/).
//
// Its file is registered with the server's set of data files (DataFile), so
// the server opens it at its start and every backup, restore, replica and
// upgrade carries it; while it can't be opened, both paths answer that the
// drive is under maintenance. Until the server's administrator turns the
// drive on, every path under both answers as if nothing were there.
package drive

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	driveweb "leafen.org/leafen/drive-web"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/directory"
	directoryv1 "leafen.org/leafen/internal/directory/v1"
	"leafen.org/leafen/internal/drive/store"
	v3 "leafen.org/leafen/internal/drive/v3"
	"leafen.org/leafen/internal/drive/wopi"
	"leafen.org/leafen/internal/filetext"
	"leafen.org/leafen/internal/pdfpages"
	"leafen.org/leafen/internal/storedfiles"
	"leafen.org/leafen/internal/webscreens"
	officeweb "leafen.org/leafen/office-web"
)

// Name is the drive's name among the server's services and data files: the
// office editors' paths belong to it too, since they share its file.
const Name = "drive"

// Config is what the program's entry tells the drive.
type Config struct {
	// Enabled says whether the drive answers. Nil, or false, keeps every
	// path under /drive/ and /office/ answering as a path that isn't there.
	Enabled func(context.Context) bool
	// Office says whether the office's editors answer beside the drive; nil
	// is always. Off, the drive's files open in no editor — the office's or
	// one outside Leafen, which answer under its path — and the drive's API
	// names none, never reading the editors' package.
	Office func(context.Context) bool
	// Directory is the organization the family's services share, one for the
	// server. Its file is registered with the server's data files before
	// the drive's, and the drive's doesn't open while it isn't open.
	Directory *directory.Directory
	// Outside calls the addresses people's programs ask to be told at
	// (v3's channels): it reaches public addresses alone, by the server's
	// one rule of what it calls for someone. Nil, no one is told.
	Outside *http.Client
	// Within answers a call found inside a request, one of a batch's, as if
	// it had come alone: through all the server asks of a request before
	// the drive has it, by the sign-in of the whole. Nil, no batch is taken.
	Within func(whole, call *http.Request, answer http.ResponseWriter)
	// InstalledApps lists the apps installed on the server that open or make
	// files in the drive: for a person, those they may use; with all, every
	// one that does or uses the drive, for its administrator
	// (v3.InstalledApp). Nil, none is offered.
	InstalledApps func(ctx context.Context, userID string, all bool) ([]v3.InstalledApp, error)
	// AppPeople says who may use and who manages an installed app, whose own
	// files the drive keeps (app_places.go). None, no one sees any.
	AppPeople v3.AppPeople
	// Secrets are what the drive's secrets are sealed and opened with, the
	// server's own key (store.Keys). None, it keeps none it has to give again.
	Secrets store.Keys
	// Screens are people's open screens of the server, which the drive tells
	// that something of theirs changed (v3.Screens). None, none is told.
	Screens v3.Screens
}

// devInstalledApps stands in for the server's list of installed apps on a
// development build where it lists none (apps_dev.go); nil on every other.
var devInstalledApps func(ctx context.Context, userID string, all bool) ([]v3.InstalledApp, error)

// Service is the drive and its office editors on one server.
type Service struct {
	config Config

	mu   sync.RWMutex
	data *store.Store
	// openings is whether its file is open, with handlers of its own each time (ready).
	openings datafiles.Openings

	console http.Handler
	api     *v3.API
	host    *wopi.Host
	// checks are the server's, for the opening its routes were made in, checked (stop.go's use).
	checks   account.Checks
	checked  *datafiles.Opening
	files    *storedfiles.Area
	delivery *delivery.Server
	engines  atomic.Pointer[engineSigner]
	fetched  fetched
	// made says the handlers (api) were made; inFlight counts the requests
	// under way that may write, which the server's stop lets end (stop.go).
	made     atomic.Bool
	inFlight atomic.Int64
}

// New makes the drive for a server.
func New(config Config) *Service {
	service := &Service{config: config}
	if config.Directory != nil {
		config.Directory.Serve(directory.Service{Name: Name, Settings: v3.Settings(config.Directory), Holds: service.holdsInUnit})
	}
	return service
}

// holdsInUnit is what the drive still has in a unit, which the directory asks.
func (service *Service) holdsInUnit(ctx context.Context, unit string) (string, error) {
	data, err := service.opened()
	if err != nil {
		return "", err
	}
	return v3.HoldsInUnit(ctx, data.DB(), unit)
}

// opened is the drive's data, an error while its file isn't open.
func (service *Service) opened() (*store.Store, error) {
	service.mu.RLock()
	defer service.mu.RUnlock()
	if service.data == nil {
		return nil, errors.New("drive: its file isn't open")
	}
	return service.data, nil
}

// DataFile is the drive's file for the server's set of data files
// (datafiles.Register): drive.db, opened by the server as it starts.
func (service *Service) DataFile() datafiles.File {
	return datafiles.File{
		Service: Name,
		Name:    store.FileName,
		Newest:  store.Newest(),
		Version: func(ctx context.Context, db *sql.DB) (int, error) { return store.ReadVersion(ctx, db) },
		Open:    service.open, Close: service.close, Stored: datafiles.QueryStored(v3.StoredKeysQuery),
		Kept: datafiles.QueryKept(v3.KeptQuery), Called: datafiles.QueryCalled(v3.CalledQuery),
		CopiedLast: true,
		Made:       datafiles.QueryMade(`SELECT applied_time, EXISTS (SELECT 1 FROM files) FROM drive_migrations ORDER BY version LIMIT 1`),
		// What it keeps sealed with the server's key it lets go of, the key
		// lost for good (store/forget.go).
		Unopened: store.Unopened,
		// While it can't be opened, its API answers as its other errors do.
		Unavailable: unavailable,
	}
}

// unavailable answers a request the drive can't take now — while it is
// under maintenance, or one the whole server refuses — as the drive's API
// answers an error (v3): the code and message, and in errors the domain
// and reason the Drive API gives for the status — usageLimits'
// rateLimitExceeded for too many requests, authError for a sign-in or key it
// doesn't take (401), insufficientPermissions for a change by a key that only
// reads (403), uploadTooLarge for a body past what its route takes (413),
// storageQuotaExceeded for one the server's disk has no room for (507), as the
// drive's own uploads say it, so a program stops sending rather than trying
// again; backendError for the rest.
func unavailable(response http.ResponseWriter, status int, code, message string) {
	domain, reason := "global", "backendError"
	if status == http.StatusTooManyRequests {
		domain, reason = "usageLimits", "rateLimitExceeded"
	} else if known := map[int]string{http.StatusUnauthorized: "authError", http.StatusForbidden: "insufficientPermissions", http.StatusNotFound: "notFound",
		http.StatusRequestEntityTooLarge: "uploadTooLarge", http.StatusInsufficientStorage: "storageQuotaExceeded"}[status]; known != "" {
		reason = known
	}
	// A yes passed on for a request that isn't waiting lacks no permission.
	if code == datafiles.ApprovalRefused {
		reason = "approvalRefused"
	}
	response.Header().Set("Content-Type", "application/json; charset=UTF-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(v3.ErrorAnswer(status, domain, reason, message))
}

// StoreFilesIn gives the drive its area of the server's stored files, where
// the content of its files is kept; the program's entry registers the area
// (storedfiles.Register with Holds) where it registers DataFile, so the
// server and its commands see the same.
func init() {
	// The words of office and PDF files reach the drive's search as they
	// reach the documents', through the server's one reader.
	v3.ExtractText = func(ctx context.Context, mimeType, name string, source io.ReaderAt, size int64) (filetext.Reading, error) {
		kind := filetext.SearchKindOf(mimeType, name)
		if kind == "" {
			return filetext.Reading{}, nil
		}
		return filetext.ReadContext(ctx, kind, source, size)
	}
	v3.ReadsText = func(mimeType, name string) bool { return filetext.KindOf(mimeType, name) != "" }
	v3.SearchesText = func(mimeType, name string) bool { return filetext.SearchKindOf(mimeType, name) != "" }
}

// UseDelivery takes the server's delivery, which sends the drive's
// notices by mail and push: the server hands it as it starts.
func (service *Service) UseDelivery(server *delivery.Server) {
	service.mu.Lock()
	service.delivery = server
	service.mu.Unlock()
	// The drive's outboxes run once its file is open: now, or as it opens.
	service.ready()
}

func (service *Service) StoreFilesIn(area storedfiles.Area) {
	service.files = &area
}

// Holds says whether the drive's records still point to bytes of its area:
// the stored files' clean-up asks it. While the drive's file isn't open the
// answer is an error, which keeps the bytes.
func (service *Service) Holds(ctx context.Context, key string) (bool, error) {
	data, err := service.opened()
	if err != nil {
		return false, err
	}
	return v3.Holds(ctx, data.DB(), key)
}

// open opens the drive's file at path, bringing it to this build's version.
func (service *Service) open(ctx context.Context, path string) error {
	data, err := store.OpenWith(ctx, path, service.config.Directory, service.config.Secrets)
	if err != nil {
		return err
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.data != nil {
		service.data.Close()
	}
	service.data = data
	service.openings.Begin()
	// In the folder the server keeps its work in, which backups leave out
	// and a start clears of what has lain a day (datafiles.Scratch).
	pdfpages.UseCache(datafiles.Scratch(filepath.Dir(path), "pdf-engine"))
	// The fonts the editors' package reads from their makers, kept with the data (engine_fetched.go).
	service.fetched.keepIn(filepath.Join(filepath.Dir(path), "office-fonts"))
	return nil
}

// DriveRoutes is the handler for /drive/, given the server's checks about a
// person (app.Service's Routes).
func (service *Service) DriveRoutes(checks account.Checks) http.Handler {
	service.use(checks)
	if service.config.Directory != nil {
		service.config.Directory.UseAccounts(checks)
	}
	// Imports a server that stopped left unfinished go on as it starts.
	if service.config.Enabled != nil && service.config.Enabled(context.Background()) && service.ready() {
		service.api.ResumeImports()
	}
	return service.gate(http.HandlerFunc(service.serveDrive))
}

// OfficeRoutes is the handler for /office/. Its file is the drive's, so it
// is under maintenance whenever the drive is (the server guards the drive's
// own paths by its name).
func (service *Service) OfficeRoutes(checks account.Checks) http.Handler {
	service.use(checks)
	warmEngines()
	return datafiles.Guard(Name, service.gate(http.HandlerFunc(service.serveOffice)))
}

// enabled says whether the server has the drive on now.
func (service *Service) enabled(ctx context.Context) bool {
	return service.config.Enabled != nil && service.config.Enabled(ctx)
}

// gate answers nothing while the drive is off.
func (service *Service) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if !service.enabled(request.Context()) {
			http.NotFound(response, request)
			return
		}
		if !service.ready() {
			http.Error(response, "Leafen Drive is unavailable", http.StatusServiceUnavailable)
			return
		}
		service.counted(flowing(unlisted(next))).ServeHTTP(response, request)
	})
}

// ready says whether the server has the drive's file open and its routes
// made, making the drive's handlers on them the first time each opening.
func (service *Service) ready() bool {
	opening := service.openings.Now()
	service.mu.RLock()
	data, checks, checked := service.data, service.checks, service.checked
	service.mu.RUnlock()
	if opening.Err() != nil || checked != opening {
		return false
	}
	opening.Once(func() {
		service.api = v3.New(data, service.config.Directory, checks, service.files)
		service.api.EndWith(opening)
		service.console = directoryv1.New(service.config.Directory, checks, directoryAt)
		service.api.UseOutside(service.config.Outside)
		service.api.UseScreens(service.config.Screens)
		service.api.UseWithin(service.config.Within)
		installed := service.config.InstalledApps
		if devInstalledApps != nil {
			// A development build tries the apps' screens with the stand-in
			// where the server lists none — the platform off, or no app
			// installed yet; a real app listed is what it shows.
			server := installed
			installed = func(ctx context.Context, userID string, all bool) ([]v3.InstalledApp, error) {
				if server != nil {
					apps, err := server(ctx, userID, all)
					if err != nil || len(apps) > 0 {
						return apps, err
					}
				}
				return devInstalledApps(ctx, userID, all)
			}
		}
		service.api.UseInstalledApps(installed)
		service.api.UseAppPeople(service.config.AppPeople)
		service.api.UseEditors(func(ctx context.Context, userID, pack string) (bool, error) {
			if service.config.Office != nil && !service.config.Office(ctx) {
				return false, nil
			}
			_, found, err := service.engineFor(ctx, userID, pack)
			return found, err
		})
		service.host = wopi.New(service.api)
		service.mu.RLock()
		server := service.delivery
		service.mu.RUnlock()
		if server != nil {
			service.api.UseDelivery(server)
		}
		service.made.Store(true)
	})
	return true
}

// directoryAt is where the family's directory answers its API: under the
// drive's path while the admin console is in the drive's screens.
var directoryAt = directoryv1.Contracted

func (service *Service) serveDrive(response http.ResponseWriter, request *http.Request) {
	if directoryAt.Hold(request.URL.Path) && !v3.IsLog(request.URL.Path) {
		if !service.api.ConsoleLets(response, request) {
			return
		}
		service.console.ServeHTTP(response, request)
		if request.Method != http.MethodGet && request.Method != http.MethodHead {
			// Where a data protection rule holds goes by the organization.
			service.api.Changed()
		}
		return
	}
	if strings.HasPrefix(request.URL.Path, v3.Root) || strings.HasPrefix(request.URL.Path, v3.UploadRoot) ||
		strings.HasPrefix(request.URL.Path, v3.UploadAlias) || strings.HasPrefix(request.URL.Path, v3.ActivityRoot) ||
		strings.HasPrefix(request.URL.Path, v3.LabelsRoot) ||
		strings.HasPrefix(request.URL.Path, "/drive/admin/") || strings.HasPrefix(request.URL.Path, "/drive/v1/") ||
		strings.HasPrefix(request.URL.Path, v3.TakeoutPath) || strings.HasPrefix(request.URL.Path, v3.DavRoot) ||
		strings.HasPrefix(request.URL.Path, v3.ImportPath) || strings.HasPrefix(request.URL.Path, v3.ContentPath) || strings.HasPrefix(request.URL.Path, v3.PublishedPath) ||
		strings.HasPrefix(request.URL.Path, v3.ThumbnailPath) || strings.HasPrefix(request.URL.Path, v3.ArchivePath) ||
		request.URL.Path == v3.BatchPath || request.URL.Path == v3.BatchAlias {
		service.api.ServeHTTP(response, request)
		return
	}
	// The Drive API's upload path holds uploads only, and no screen.
	if !strings.HasPrefix(request.URL.Path, "/drive/") {
		http.NotFound(response, request)
		return
	}
	screens("/drive/").ServeHTTP(response, request)
}

func (service *Service) serveOffice(response http.ResponseWriter, request *http.Request) {
	if strings.HasPrefix(request.URL.Path, wopi.Root) {
		ended := service.api.Arrived()
		service.host.ServeHTTP(response, request)
		ended()
		if request.Method != http.MethodGet {
			service.api.Changed()
		}
		return
	}
	if strings.HasPrefix(request.URL.Path, engineRoot) {
		service.serveEngine(response, request)
		return
	}
	if request.URL.Path == "/office/" || request.URL.Path == "/office" {
		// The documents' home, the address's query kept: an ask it carries
		// (the start screen's to offer the office's install) reaches its page.
		home := "/office/document"
		if request.URL.RawQuery != "" {
			home += "?" + request.URL.RawQuery
		}
		http.Redirect(response, request, home, http.StatusFound)
		return
	}
	// The kinds' homes and the editors' pages are the office's own screens, an app apart from the drive's; its engines are
	// WebAssembly, and the Hangul editor's frame opens from the files its page hands it (office-web/public/hangul-frame.js).
	office := webscreens.Screens{Prefix: "/office/", Dist: officeweb.Dist(), Missing: officeweb.MissingBuildPage, WebAssembly: true, FrameScripts: []string{"hangul-frame.js"}}
	// A file published to the web reads in any site's page that embeds it, as the publish window's code has it.
	if strings.HasPrefix(request.URL.Path, publishedPage) {
		office.Framing = publishedFraming
	}
	office.ServeHTTP(response, request)
}

// publishedPage is where the office shows a file published to the web, and
// publishedFraming every page that may hold it in a frame: any site's, and
// the packaged clients' (whose addresses are no network scheme "*" matches).
const publishedPage = "/office/p/"

var publishedFraming = append([]string{"*"}, appframe.PackagedOrigins...)

// screens answers the drive's screens under prefix, as every service's
// screens are answered (webscreens): the drive's web app reads the address
// itself, its files named under /drive/. Its preview draws Hangul files with
// rhwp, which is WebAssembly.
func screens(prefix string) webscreens.Screens {
	return webscreens.Screens{Prefix: prefix, Dist: driveweb.Dist(), Missing: driveweb.MissingBuildPage, WebAssembly: true}
}
