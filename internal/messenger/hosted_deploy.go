package messenger

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Deploying an app whose functions run on the server, as the Slack CLI
// deploys one (slack deploy): its manifest made or updated
// (apps.manifest.*), the app installed by whoever looks after it
// (apps.developerInstall), an address asked to upload its bundle to
// (apps.hosted.generatePresignedPost), the bundle — a zip of a file for each
// function — sent there, and then kept as the app's code
// (apps.hosted.upload); the variables its code reads are set apart
// (apps.hosted.variables.*). Who may deploy is who may install it, by the
// workspace's approval of apps: the code reaches nothing of the server's,
// so its safety doesn't rest on who is let deploy.

const (
	// bundleMost is the most a bundle is, as it is sent and as it opens —
	// within the server's default for a request's body — and functionMost
	// the most one function's file is.
	bundleMost   = 24 << 20
	functionMost = 8 << 20
	// bundleFilesMost is the most files a bundle holds.
	bundleFilesMost = 1000
	// bundleLife is how long an upload's address takes a bundle, and
	// heldLife how long a bundle sent to it waits to be kept as an app's
	// code. uploadsAtOnce is how many addresses one person has at once,
	// addressesMost how many the server has, and bundlesAtOnce how many
	// bundles it holds waiting: an address costs nothing until a bundle
	// comes, so none is held back by addresses another asked for and left.
	bundleLife    = 15 * time.Minute
	heldLife      = 2 * time.Minute
	uploadsAtOnce = 4
	addressesMost = 256
	bundlesAtOnce = 4
	// variablesMost is the most variables an app has, variableMost the most
	// one holds.
	variablesMost, variableMost = 100, 64 << 10
)

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,254}$`)

func (w *web) registerHostedDeploys(api *slackapi.API) {
	api.Handle(appsDeveloperInstallMethod, changing(w.developerInstall))
	api.Handle(appsHostedGeneratePresignedPostMethod, changing(w.hostedUploadAddress))
	api.Handle(appsHostedUploadMethod, changing(w.hostedUpload))
	api.Handle(appsHostedVariablesAddMethod, changing(w.hostedVariableAdd))
	api.Handle(appsHostedVariablesListMethod, reading(w.hostedVariableList))
	api.Handle(appsHostedVariablesRemoveMethod, changing(w.hostedVariableRemove))
}

// developerInstall installs an app into the workspace of whoever looks after
// it, for the bot's scopes its manifest asks; from a CLI logged in to a whole
// organization, over it or in one of its workspaces (hosted_org.go).
func (w *web) developerInstall(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, manifest, err := w.app(ctx, call)
	given := grant{bot: manifest.OAuth.Scopes.Bot, user: manifest.OAuth.Scopes.User}
	var teams []store.Workspace
	if err == nil && me.orgLogin {
		given.org, teams, err = w.orgLoginInstall(ctx, me, app, manifest, arg(call, "team_id"))
	}
	if err == nil && !given.org {
		err = w.mayInstallThere(ctx, me, app.ID, given.bot, given.user)
	}
	if err != nil {
		return nil, err
	}
	asked := []string{}
	if _, err := structured(call, "bot_scopes", &asked); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	for _, scope := range asked {
		if !slices.Contains(manifest.OAuth.Scopes.Bot, scope) {
			return nil, &slackapi.Error{Code: "invalid_scope", Detail: scope}
		}
	}
	if len(manifest.OAuth.Scopes.Bot)+len(manifest.OAuth.Scopes.User) == 0 {
		return nil, slackapi.Refuse("no_scopes")
	}
	installation, tokens, err := w.install(ctx, me, app, manifest, given)
	if err == nil && len(teams) > 0 {
		err = w.changeTeams(ctx, me, installation, teams, true)
	}
	if err != nil {
		return nil, err
	}
	connects, err := w.cliConnects(ctx, me, app, manifest)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(developerInstallAnswer{AppID: app.ID, TeamID: cmp.Or(installation.Workspace, installation.Org), InstallationID: installation.ID,
		APIAccessTokens: apiAccessTokensWire{AppLevel: connects, Bot: tokens["bot"], User: tokens["user"]}}), nil
}

// hostedApp is the app a deploy's call names, of whoever looks after it,
// whose functions run on the server.
func (w *web) hostedApp(ctx context.Context, call *slackapi.Call) (caller, store.App, error) {
	me, app, manifest, err := w.app(ctx, call)
	if err != nil {
		return me, app, err
	}
	if !manifest.Hosted() {
		return me, app, slackapi.Refuse("app_not_hosted")
	}
	if w.service.hostingRunner() == nil {
		// A server that runs no app's code takes none.
		return me, app, slackapi.Refuse("hosting_not_available")
	}
	return me, app, nil
}

// upload is a bundle's place, waiting for it to be sent and then kept.
type upload struct {
	app     string
	user    int64
	expires time.Time
	bundle  []byte
	// sending is while its bundle is being read.
	sending bool
}

// uploads are the places bundles are sent to, by their key.
type uploads struct {
	mu     sync.Mutex
	byKey  map[string]*upload
	byApps map[string]string
	// coming are the bundles being read as they are sent, each held in
	// memory alike: a place is taken for one before its body is read.
	coming int
}

// place gives an app a place to send its bundle to, in place of one it had.
func (kept *uploads) place(app string, user int64, now time.Time) (string, error) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if kept.byKey == nil {
		kept.byKey, kept.byApps = map[string]*upload{}, map[string]string{}
	}
	kept.forget(now)
	if old, had := kept.byApps[app]; had {
		delete(kept.byKey, old)
	}
	theirs := 0
	for _, one := range kept.byKey {
		if one.user == user {
			theirs++
		}
	}
	if theirs >= uploadsAtOnce || len(kept.byKey) >= addressesMost {
		return "", slackapi.Refuse("ratelimited")
	}
	key := newSecret("", 20)
	kept.byKey[key], kept.byApps[app] = &upload{app: app, user: user, expires: now.Add(bundleLife)}, key
	return key, nil
}

// forget lets go of the places past their time.
func (kept *uploads) forget(now time.Time) {
	for key, one := range kept.byKey {
		if now.After(one.expires) {
			delete(kept.byKey, key)
			if kept.byApps[one.app] == key {
				delete(kept.byApps, one.app)
			}
		}
	}
}

// take is the bundle sent to a place, which is gone with it.
func (kept *uploads) take(key, app string, now time.Time) ([]byte, bool) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	one := kept.byKey[key]
	if one == nil || one.app != app || one.bundle == nil || now.After(one.expires) {
		return nil, false
	}
	delete(kept.byKey, key)
	delete(kept.byApps, app)
	return one.bundle, true
}

// claim takes a place's turn to be sent its bundle, before any of the bundle
// is read: taken for a place that is waiting for one, busy while the server
// holds or reads as many as it holds at once. What it gives keeps the
// bundle read — nil for none — and lets the turn go.
func (kept *uploads) claim(key string, now func() time.Time) (keep func(bundle []byte) bool, taken, busy bool) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	kept.forget(now())
	one := kept.byKey[key]
	if one == nil || one.bundle != nil || one.sending {
		return nil, false, false
	}
	held := kept.coming
	for _, other := range kept.byKey {
		if other.bundle != nil {
			held++
		}
	}
	if held >= bundlesAtOnce {
		return nil, false, true
	}
	one.sending = true
	kept.coming++
	done := false
	return func(bundle []byte) bool {
		kept.mu.Lock()
		defer kept.mu.Unlock()
		if done {
			return false
		}
		done = true
		kept.coming--
		one.sending = false
		// A place given again or past its time while it was sent keeps
		// nothing.
		at := now()
		if bundle == nil || kept.byKey[key] != one || at.After(one.expires) {
			return false
		}
		one.bundle = bundle
		if waits := at.Add(heldLife); waits.Before(one.expires) {
			one.expires = waits
		}
		return true
	}, true, false
}

// hostedUploadAddress gives an app's maker an address to send its bundle to,
// with the fields to send beside it.
func (w *web) hostedUploadAddress(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, err := w.hostedApp(ctx, call)
	if err != nil {
		return nil, err
	}
	key, err := w.bundles.place(app.ID, me.user.PK, w.now())
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(presignedPostWire{URL: w.origin() + Prefix + "hosted-uploads/" + key, FileName: key, Fields: presignedPostFieldsWire{Key: key}}), nil
}

// serveHostedUpload takes a bundle sent to its address, by a form's file
// field as a presigned post takes it, or as the body itself. Anyone may
// send to an address, so whether it takes a bundle now is asked before any
// of the body is read, and the bundle is read once, as it comes.
func (w *web) serveHostedUpload(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost && request.Method != http.MethodPut {
		response.Header().Set("Allow", "POST, PUT")
		http.Error(response, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	keep, taken, busy := w.bundles.claim(request.PathValue("key"), w.now)
	switch {
	case busy:
		response.Header().Set("Retry-After", "30")
		http.Error(response, "The server is taking other bundles; send it again in a moment.", http.StatusServiceUnavailable)
		return
	case !taken:
		http.Error(response, "This address takes no bundle.", http.StatusForbidden)
		return
	}
	defer keep(nil)
	bundle, err := bundleSent(http.MaxBytesReader(response, request.Body, bundleMost+1<<20), request.Header.Get("Content-Type"), request.ContentLength)
	switch {
	case err != nil || len(bundle) == 0:
		http.Error(response, "The bundle wasn't read.", http.StatusBadRequest)
	case len(bundle) > bundleMost:
		http.Error(response, fmt.Sprintf("A bundle is at most %d MB.", bundleMost>>20), http.StatusRequestEntityTooLarge)
	case !keep(bundle):
		http.Error(response, "This address takes no bundle.", http.StatusForbidden)
	default:
		response.WriteHeader(http.StatusNoContent)
	}
}

// bundleSent reads a bundle as it comes, at most one byte past the most a
// bundle is: a form's file field, the others passed over unkept, or the
// body itself; as long as the body says it is, it is read into one buffer.
func bundleSent(body io.Reader, kind string, length int64) ([]byte, error) {
	if media, params, err := mime.ParseMediaType(kind); err == nil && media == "multipart/form-data" {
		form := multipart.NewReader(body, params["boundary"])
		for {
			part, err := form.NextPart()
			if err != nil {
				return nil, err
			}
			if part.FormName() == "file" {
				body = part
				break
			}
		}
	}
	read := &bytes.Buffer{}
	if length > 0 {
		read.Grow(int(min(length, bundleMost+1)) + bytes.MinRead)
	}
	_, err := read.ReadFrom(io.LimitReader(body, bundleMost+1))
	return read.Bytes(), err
}

// hostedUpload keeps the bundle sent as the app's code, once each of its
// functions reads as code that runs.
func (w *web) hostedUpload(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, err := w.hostedApp(ctx, call)
	if err != nil {
		return nil, err
	}
	bundle, sent := w.bundles.take(cmpOr(arg(call, "s3_key"), arg(call, "file_name"), arg(call, "key")), app.ID, w.now())
	if !sent {
		return nil, slackapi.Refuse("upload_not_found")
	}
	files, err := functionFiles(bundle)
	if err != nil {
		return nil, &slackapi.Error{Code: "invalid_bundle", Detail: err.Error()}
	}
	runner := w.service.hostingRunner()
	for name, code := range files {
		read := code
		if err := runner.Check(ctx, []HostedModule{{Name: runnerModule, Code: func() ([]byte, error) { return slackRunner, nil }},
			{Name: functionModule, Code: func() ([]byte, error) { return read, nil }}}); err != nil {
			var failed HostedFailed
			if errors.As(err, &failed) {
				return nil, &slackapi.Error{Code: "invalid_bundle", Detail: name + ": " + failed.Message}
			}
			return nil, err
		}
	}
	runtime := cmpOr(arg(call, "runtime"), "deno")
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		again, err := writer.DeployHosted(app.ID, runtime, files, me.user.PK, w.now())
		if err != nil {
			return err
		}
		if err := w.noteDeployment(writer, me, app.ID, map[bool]string{false: "Create", true: "Update"}[again], len(bundle)); err != nil {
			return err
		}
		return w.audit(writer, me, "app_deployed", map[string]any{"type": "app", "app": map[string]any{"id": app.ID, "name": app.Name}}, map[string]any{"runtime": runtime})
	}); err != nil {
		return nil, err
	}
	return slackapi.Answer(hostedUploadAnswer{AppID: app.ID}), nil
}

// functionFiles are the files of a bundle that are its functions, by their
// names in it: each one module, as the Slack CLI bundles them.
func functionFiles(bundle []byte) (map[string][]byte, error) {
	read, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		return nil, errors.New("the bundle isn't a zip file")
	}
	if len(read.File) > bundleFilesMost {
		return nil, fmt.Errorf("a bundle holds at most %d files", bundleFilesMost)
	}
	files, total := map[string][]byte{}, 0
	for _, file := range read.File {
		name := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(file.Name, "\\", "/")), "/")
		if !strings.HasPrefix(name, "functions/") || path.Ext(name) != ".js" || file.FileInfo().IsDir() {
			continue
		}
		if file.UncompressedSize64 > functionMost {
			return nil, fmt.Errorf("%s is larger than %d MB", name, functionMost>>20)
		}
		opened, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("%s isn't read", name)
		}
		code, err := io.ReadAll(io.LimitReader(opened, functionMost+1))
		_ = opened.Close()
		if err != nil || len(code) > functionMost {
			return nil, fmt.Errorf("%s isn't read", name)
		}
		if total += len(code); total > bundleMost {
			return nil, fmt.Errorf("the bundle opens to more than %d MB", bundleMost>>20)
		}
		files[name] = code
	}
	if len(files) == 0 {
		return nil, errors.New("the bundle holds no function (functions/<callback_id>.js)")
	}
	return files, nil
}

// hostedVariableAdd sets variables the app's code reads, each by its name
// and value, in place of those of their names.
func (w *web) hostedVariableAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, err := w.hostedApp(ctx, call)
	if err != nil {
		return nil, err
	}
	given := []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}{}
	if set, err := structured(call, "variables", &given); err != nil || !set || len(given) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	kept, err := me.data.HostedVariables(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	sealed := map[string]store.Secret{}
	for _, one := range given {
		if !variableName.MatchString(one.Name) || len(one.Value) > variableMost {
			return nil, &slackapi.Error{Code: "invalid_arguments", Detail: one.Name}
		}
		if _, there := kept[one.Name]; !there {
			kept[one.Name] = store.Secret{}
		}
		if sealed[one.Name], err = me.data.Seal(one.Value); err != nil {
			return nil, err
		}
	}
	if len(kept) > variablesMost {
		return nil, slackapi.Refuse("too_many_variables")
	}
	return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error {
		for name, value := range sealed {
			if err := writer.SetHostedVariable(app.ID, name, value); err != nil {
				return err
			}
		}
		return nil
	})
}

// hostedVariableList names the variables the app's code reads, not what
// they hold.
func (w *web) hostedVariableList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, err := w.hostedApp(ctx, call)
	if err != nil {
		return nil, err
	}
	kept, err := me.data.HostedVariables(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for name := range kept {
		names = append(names, name)
	}
	slices.Sort(names)
	return slackapi.Answer(hostedVariablesAnswer{VariableNames: names}), nil
}

// hostedVariableRemove lets variables go, by their names.
func (w *web) hostedVariableRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, err := w.hostedApp(ctx, call)
	if err != nil {
		return nil, err
	}
	names := listArg(call, "variable_names")
	if len(names) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	gone := 0
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, name := range names {
			there, err := writer.RemoveHostedVariable(app.ID, name)
			if err != nil {
				return err
			}
			if there {
				gone++
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if gone == 0 {
		return nil, slackapi.Refuse("variable_not_found")
	}
	return slackapi.Result{}, nil
}
