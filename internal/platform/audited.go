package platform

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"leafen.org/leafen/internal/account"
)

// What the server's administrator does to the installed apps, themself or by
// their agent with their yes, and what the server does to them by itself, is
// in the server's audit log, a line for each (account.Administered). The line
// is kept where the change is made, once it is made — by whichever way in it
// came, a press in Server admin, a request answered in the inbox, the app's
// own page, an agent's tool —, so one that failed keeps none; and a line that
// can't be kept never undoes the change, but says so in the server's log.
//
// None goes without: a change that was answered as done and kept no line, as
// one added later whose line no one wrote yet, keeps one that names its route
// (audited). What only looked, or found everything as it was asked to be,
// says so (nothingChanged).

// noted keeps a line of what was done, by whom: an account, or "" for the server itself.
func (service *Service) noted(ctx context.Context, by string, line account.Administered) {
	if lines := linesOf(ctx); lines != nil {
		lines.kept.Store(true)
	}
	if service.checks.NoteAdministered == nil {
		return
	}
	line.By = by
	if err := service.checks.NoteAdministered(ctx, line); err != nil {
		panicLog.Warn("leafen audit: a change of an app kept no line", "service", Name, "app", line.App.ID, "what", line.What, "error", err)
	}
}

// turned keeps a line of what went from one way to another, and none where it stands as it was.
func (service *Service) turned(ctx context.Context, by string, line account.Administered) {
	if line.From == line.To && len(line.Opened)+len(line.Shut) == 0 {
		nothingChanged(ctx)
		return
	}
	service.noted(ctx, by, line)
}

// audited is an installed app as a line names it.
func (app *installed) audited() account.AdministeredApp {
	return account.AdministeredApp{ID: app.whole.ID, Names: app.whole.Name, Version: app.whole.Version}
}

// audited is an app removed, whose data is kept, as a line names it.
func (app removed) audited() account.AdministeredApp {
	return account.AdministeredApp{ID: app.AppID, Names: app.Name}
}

// onOff is a switch as a line says it.
func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// keptLines says whether a request kept a line of what it did, or changed nothing.
type keptLines struct{ kept, nothing atomic.Bool }

type keptLinesKey struct{}

func linesOf(ctx context.Context) *keptLines {
	lines, _ := ctx.Value(keptLinesKey{}).(*keptLines)
	return lines
}

// nothingChanged says of a request that it changed nothing: it only looked,
// or what it asked for was so already.
func nothingChanged(ctx context.Context) {
	if lines := linesOf(ctx); lines != nil {
		lines.nothing.Store(true)
	}
}

// onlyLooks is a route that takes something sent to be looked at, and changes nothing.
func onlyLooks(serve http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		nothingChanged(request.Context())
		serve(response, request)
	}
}

// audited serves the platform's requests, and keeps a line, by its route, of
// a change to the administration that was answered as done and kept none.
func (service *Service) audited(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodOptions}, request.Method) || !strings.HasPrefix(request.URL.Path, ownPrefix+"api/") {
			next.ServeHTTP(response, request)
			return
		}
		lines, answered := &keptLines{}, &answeredAs{ResponseWriter: response}
		ctx := context.WithValue(request.Context(), keptLinesKey{}, lines)
		served := request.WithContext(ctx)
		next.ServeHTTP(answered, served)
		identity, known := account.FromContext(ctx)
		if !known || !answered.done() || lines.kept.Load() || lines.nothing.Load() {
			return
		}
		// The route as it is registered, never the address asked for, which may have a name in it.
		service.noted(ctx, identity.UserID, account.Administered{What: account.AppChanged, To: served.Pattern})
	})
}

// answeredAs is a response whose status is known once it was given.
type answeredAs struct {
	http.ResponseWriter
	status int
}

func (answered *answeredAs) WriteHeader(status int) {
	if answered.status == 0 {
		answered.status = status
	}
	answered.ResponseWriter.WriteHeader(status)
}

func (answered *answeredAs) Write(body []byte) (int, error) {
	if answered.status == 0 {
		answered.status = http.StatusOK
	}
	return answered.ResponseWriter.Write(body)
}

// Unwrap lets a response controller reach the response beneath.
func (answered *answeredAs) Unwrap() http.ResponseWriter { return answered.ResponseWriter }

// done says it was answered as done.
func (answered *answeredAs) done() bool { return answered.status >= 200 && answered.status < 400 }
