package platform

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"time"

	"leafen.org/leafen/internal/appfiles"
)

// An endpoint's answer {"file": "<id>"}: one of the app's own files, a film a
// shop's screen plays, sent as it is with ranges, by the drive and not through
// the app's worker. The app says who gets it, and Leafen no less than it does
// of a mail: a file that may not be downloaded, or that a data protection rule
// keeps from whom it goes to, stays (appfiles.Drive's ServeAppFileOut). The run
// is over before the bytes go, so they hold up none of the app's others; and
// they stop once the endpoint is shut, or the app or who asks may no longer.

// endpointFileLook is how often a file on its way looks whether it still may go.
const endpointFileLook = 2 * time.Second

// writtenOfFile are the headers of an answer that Leafen writes itself for a
// file, by what it is and which part of it was asked for.
var writtenOfFile = []string{"Accept-Ranges", "Content-Disposition", "Content-Range", "Content-Type", "Last-Modified", "Location"}

// serveEndpointFile answers one of the app's files as its run named it, with
// the headers the run answered.
func (service *Service) serveEndpointFile(response http.ResponseWriter, request *http.Request, endpoint endpointPart, run performance, id string,
	headers http.Header, plain func(int, string)) {
	ctx, header := request.Context(), response.Header()
	if service.doorOpen(ctx, run.app, "files") != nil {
		plain(http.StatusBadGateway, "The app's answer isn't one Leafen sends: it keeps no files here now.")
		return
	}
	asks, saveAs := run.driveRun(actor(run.app, "en").Name).files(), ""
	if kind, said, err := mime.ParseMediaType(headers.Get("Content-Disposition")); err == nil && kind == "attachment" {
		// Under the name the app calls it by where that says what the file is, as from its screen.
		if found, err := service.drive.Files.AppFiles(ctx, asks, []string{id}); err == nil && len(found) > 0 {
			if saveAs = found[0].Name; said["filename"] != "" {
				if as, why := keptAs(found[0], said["filename"]); why == nil {
					saveAs = as
				}
			}
		}
	}
	for _, name := range writtenOfFile {
		headers.Del(name)
	}
	before := header.Clone()
	for name, values := range headers {
		header[name] = values
	}
	sealEndpoint(header, endpoint, run.person.UserID == "")
	// What a file goes out under is by its kind: the drive says it.
	header.Del("Content-Security-Policy")
	sent := &whileOpen{ResponseWriter: response, still: func() bool { return service.endpointAnswers(ctx, run, endpoint.Key) }}
	err := service.drive.Files.ServeAppFileOut(sent, request, asks, id, saveAs)
	if err == nil || sent.begun {
		return
	}
	clear(header)
	for name, values := range before {
		header[name] = values
	}
	switch {
	case errors.Is(err, appfiles.ErrGone):
		plain(http.StatusNotFound, "Not found.")
	case errors.Is(err, appfiles.ErrKept):
		plain(http.StatusForbidden, "This file isn't given out here.")
	case errors.Is(err, appfiles.ErrOff):
		plain(http.StatusServiceUnavailable, "The app's files aren't there now.")
	default:
		plain(http.StatusInternalServerError, "Leafen couldn't read the file.")
	}
}

// endpointAnswers says whether an endpoint would still answer whom a run was
// for: the app there and running, the endpoint one of its own, and open to
// anyone, or the app to the person.
func (service *Service) endpointAnswers(ctx context.Context, run performance, key string) bool {
	app := service.installedAs(run.app.manifest.ID)
	if app == nil || !app.runs() {
		return false
	}
	endpoint, declared := app.manifest.endpointCalled(endpointKind + key)
	if !declared {
		return false
	}
	if run.person.UserID != "" {
		return service.mayOpenFiles(ctx, app, run.person.UserID)
	}
	opened, _, err := service.endpointStanding(ctx, app.manifest.ID, key)
	return err == nil && opened && endpoint.Public
}

// whileOpen writes an answer for as long as still says so, looked at as it
// begins and every endpointFileLook after: one that may go no further is cut
// short, which whoever reads it sees by its length.
type whileOpen struct {
	http.ResponseWriter
	still      func() bool
	looked     time.Time
	begun, cut bool
}

var errNotOpenNow = errors.New("the endpoint doesn't answer any more")

func (sent *whileOpen) Unwrap() http.ResponseWriter { return sent.ResponseWriter }

func (sent *whileOpen) WriteHeader(status int) {
	sent.begun = true
	sent.ResponseWriter.WriteHeader(status)
}

func (sent *whileOpen) Write(part []byte) (int, error) {
	sent.begun = true
	if now := time.Now(); now.Sub(sent.looked) >= endpointFileLook {
		sent.looked, sent.cut = now, sent.cut || !sent.still()
	}
	if sent.cut {
		return 0, errNotOpenNow
	}
	return sent.ResponseWriter.Write(part)
}
