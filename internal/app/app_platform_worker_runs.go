//go:build !leafen_noapps

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// Running an app's worker functions (docs/app-platform.md 10·11): each run
// is recorded with its trigger and outcome; the worker reaches Leafen only
// through host functions the server answers — its log, the organizations
// it serves, the native API as the app's account in its own workspace, and
// the relay. The calls that wait their turn — hooks, data events, schedules
// and automations — are run by app_platform_worker_queue.go.

const (
	appRunMaxHostCalls = 200
	appRunMaxLogBytes  = 16 << 10
)

// appRunTimeout bounds one run of a worker that declares no time of its
// own; checks shorten it.
var appRunTimeout = 10 * time.Second

// appWorkerRunLimits is one run's time and memory: what its worker declares
// (up to a minute and 256 MB), the platform's otherwise; a phone keeps to
// its smaller memory.
func appWorkerRunLimits(worker appManifestWorker) (time.Duration, uint32) {
	timeout, pages := appRunTimeout, appWorkerLimits.memoryPages
	if worker.TimeoutSeconds > 0 {
		timeout = time.Duration(min(worker.TimeoutSeconds, 60)) * time.Second
	}
	if worker.MemoryMB > 0 {
		pages = min(uint32(min(worker.MemoryMB, 256))*16, appWorkerLimits.maxMemoryPages)
	}
	return timeout, pages
}

type appWorkerHost struct {
	ctx context.Context
	// waits is when what the run waits for from outside is over, zero where
	// that isn't known (answerBy).
	waits time.Time
	// ends is done once the run is ended while a host call of it goes on.
	ends     context.Context
	app      core.App
	install  storedAppInstall
	manifest appManifest
	run      appRun
	logs     appRunLog
	calls    int
	// The run's sockets (app_platform_sockets.go).
	sockets *outbound.Sockets
	// A long-running worker's run, counted by the minute instead
	// (app_platform_long_runs.go).
	long        *appLongRun
	minute      int64
	minuteCalls int
	// A room loop's room (app_platform_room_loops.go).
	roomLoop *appRoomLoop
	// The person's credentials the run fills (app_platform_credentials.go).
	credentials *outbound.Credentials
	// What the run changed besides page history (app_platform_run_effects.go).
	effects appRunEffects
}

// credentialFiller fills the credentials of the person the run is for — an
// action run as them or a per-person schedule — and of no one otherwise.
func (host *appWorkerHost) credentialFiller() *outbound.Credentials {
	if host.credentials == nil {
		person := ""
		if host.run.Person != nil {
			person = host.run.Person.OwnerID
		}
		host.credentials = newAppCredentialFiller(host.app, host.install, host.manifest, person)
	}
	return host.credentials
}

// appRun is one run of a worker function: what triggered it, for whom, and
// whose authority its API calls carry — the app's account in the run's
// organization, or the person's own app token for an action run as them.
type appRun struct {
	Trigger, Ref, Subject string
	Worker, Function      string
	Input                 []byte
	Tenancy               string
	Person                *userKeyAuthority
	// actsFor is the agent it runs for, none for a person's (outside_app_acts.go).
	actsFor madeWay
	// Undoes is the run this one takes back, "" for any other
	// (app_run_undos.go).
	Undoes string
}

// appRunBoundError is a run's bound passed: it ends the run, as its time and
// memory do, rather than reaching the module as a refusal.
type appRunBoundError string

func (bound appRunBoundError) Error() string { return string(bound) }

func (host *appWorkerHost) answer(name string, payload []byte) ([]byte, error) {
	host.calls++
	if host.long != nil {
		if minute := time.Now().Unix() / 60; minute != host.minute {
			host.minute, host.minuteCalls = minute, 0
		}
		host.minuteCalls++
		if host.minuteCalls > appLongRunCallsPerMinute {
			return nil, appRunBoundError(fmt.Sprintf("more than %d host calls in a minute", appLongRunCallsPerMinute))
		}
	} else if host.calls > appRunMaxHostCalls {
		return nil, appRunBoundError(fmt.Sprintf("more than %d host calls in one run", appRunMaxHostCalls))
	}
	switch name {
	case "leafen_socket_open", "leafen_socket_write", "leafen_socket_read", "leafen_socket_close":
		return host.socket(name, payload)
	case "leafen_wait":
		return host.wait(payload)
	case "leafen_room_next":
		return host.roomNext(payload)
	case "leafen_room_send":
		return host.roomSend(payload)
	case "leafen_log":
		host.logs.write(payload)
		return []byte("{}"), nil
	case "leafen_tenancies":
		workspaces, err := loadAppWorkspacesOn(host.app, host.install.ID)
		if err != nil {
			return nil, err
		}
		listed := []map[string]string{}
		for _, workspace := range workspaces {
			listed = append(listed, map[string]string{"tenancy": workspace.TenancyKey, "workspaceId": workspace.WorkspaceID})
		}
		return json.Marshal(listed)
	case "leafen_api":
		return host.api(payload)
	case "leafen_kv":
		request := appKVRequest{}
		if err := json.Unmarshal(payload, &request); err != nil {
			return nil, errors.New("leafen_kv takes a store command")
		}
		tenancy, err := appRunRequestTenancy(host, request.Tenancy)
		if err != nil {
			return nil, err
		}
		if tenancy == "" {
			return nil, errors.New("leafen_kv needs the organization when the run has none")
		}
		result, err := runAppKV(host.manifest, host.install.ID, tenancy, "app:"+host.run.Subject, request, time.Now())
		if err != nil {
			return json.Marshal(map[string]string{"error": err.Error()})
		}
		return json.Marshal(map[string]any{"result": result})
	case "leafen_notify":
		request := appNoticeRequest{}
		if err := json.Unmarshal(payload, &request); err != nil {
			return nil, errors.New("leafen_notify takes a person, a text and a path")
		}
		tenancy, err := appRunRequestTenancy(host, request.Tenancy)
		if err != nil {
			return nil, err
		}
		if err := sendAppNotice(host.app, host.install, host.manifest, tenancy, request, time.Now()); err != nil {
			return json.Marshal(map[string]string{"error": err.Error()})
		}
		return []byte(`{"ok":true}`), nil
	case "leafen_files_join":
		return host.joinFiles(payload)
	case "leafen_relay":
		input := appRelayInput{}
		if err := json.Unmarshal(payload, &input); err != nil {
			return nil, errors.New("leafen_relay takes a relay request")
		}
		ctx, done := host.waiting()
		defer done()
		answer, err := runAppRelay(ctx, appRelayCall{App: host.app, Install: host.install, Manifest: host.manifest,
			PersonID: host.run.Subject, Tenancy: host.run.Tenancy, Strict: appStrictFor(host.app, host.run.Tenancy),
			Credentials: host.credentialFiller()}, input)
		if err != nil {
			return json.Marshal(map[string]string{"error": err.Error()})
		}
		return json.Marshal(answer)
	}
	return nil, fmt.Errorf("no host function %s", name)
}

// answerBy answers a host call by the engine's ctx of it, which knows when the run ends.
func (host *appWorkerHost) answerBy(ctx context.Context, name string, payload []byte) ([]byte, error) {
	host.waits, _ = appengine.WaitsUntil(ctx)
	host.ends = ctx
	return host.answer(name, payload)
}

// waiting is the ctx the run waits for an answer from outside by.
func (host *appWorkerHost) waiting() (context.Context, context.CancelFunc) {
	ctx, done := context.WithCancel(host.ctx)
	if host.ends != nil {
		context.AfterFunc(host.ends, done)
	}
	if host.waits.IsZero() {
		return ctx, done
	}
	until, over := context.WithDeadline(ctx, host.waits)
	return until, func() { over(); done() }
}

// api calls the native API as the app's account, in its workspace of the
// organization the worker names.
func (host *appWorkerHost) api(payload []byte) ([]byte, error) {
	request := struct {
		Tenancy string          `json:"tenancy"`
		Method  string          `json:"method"`
		Path    string          `json:"path"`
		Query   string          `json:"query"`
		Body    json.RawMessage `json:"body"`
	}{}
	if err := json.Unmarshal(payload, &request); err != nil || !strings.HasPrefix(request.Path, "/") || strings.Contains(request.Path, "..") {
		return nil, errors.New("leafen_api takes a tenancy, a method and a path")
	}
	call := func(authority userKeyAuthority) ([]byte, error) {
		authority.actsFor = host.run.actsFor
		result, err := callNativeOperation(host.ctx, authority, request.Method, request.Path, request.Query, request.Body, "")
		if err != nil {
			return nil, err
		}
		noteAppRunRefusal(host.ctx, result)
		host.effects.note(request.Method, request.Path, result)
		return json.Marshal(nativeOperationAppAnswer(result))
	}
	// An action run as the person reaches what their app token reaches.
	if host.run.Person != nil {
		return call(*host.run.Person)
	}
	if request.Tenancy == "" {
		request.Tenancy = host.run.Tenancy
	}
	workspaces, err := loadAppWorkspaces(host.app, host.install.ID)
	if err != nil {
		return nil, err
	}
	for _, workspace := range workspaces {
		if workspace.TenancyKey != request.Tenancy {
			continue
		}
		if err := appRunsIn(host.app, host.install.ID, workspace.TenancyKey); err != nil {
			return nil, err
		}
		connectionID, err := appAccountConnection(host.app, host.install, host.manifest, workspace)
		if err != nil {
			return nil, err
		}
		return call(userKeyAuthority{
			ConnectionID: connectionID, OwnerID: workspace.AccountID, Scope: userKeyScopeStructure,
			WorkspaceIDs: []string{workspace.WorkspaceID}, Created: time.Now().UnixMilli(), AppInstallID: host.install.ID,
			TenancyKey: workspace.TenancyKey, AppAccount: true,
		})
	}
	return nil, fmt.Errorf("the app has no workspace for %s", request.Tenancy)
}

// runAppWorker runs a function and records the run; a long-running
// worker's run (long) has a worker of its own for up to an hour. The run's
// ID is "" for one that ended before the function was called.
func runAppWorker(ctx context.Context, app core.App, install storedAppInstall, manifest appManifest, run appRun, long *appLongRun) ([]byte, string, error) {
	return runAppWorkerWith(ctx, app, install, manifest, run, long, nil)
}

// appStillRuns says whether a call that waited for its app's worker still
// goes: not one of an app stopped, revoked or removed meanwhile, as none
// begins for it any more. Where that can't be read it doesn't run, and is
// answered as busy: nothing of it ran, and it may be made again.
func appStillRuns(app core.App, installID, tenancyKey string) error {
	now, err := loadAppInstall(app, installID)
	switch {
	case errors.Is(err, errAppInstallNotFound), err == nil && (now.Status != "active" || now.RemovedAt != 0):
		return errAppWorkerHalted
	case err != nil:
		return errAppWorkerBusy
	}
	if err := appRunsIn(app, installID, tenancyKey); err != nil && !errors.Is(err, errAppTurnedOff) {
		return errAppWorkerBusy
	} else if err != nil {
		return err
	}
	return nil
}

// runAppWorkerWith runs it as a room's loop too when roomLoop is given.
func runAppWorkerWith(ctx context.Context, app core.App, install storedAppInstall, manifest appManifest, run appRun, long *appLongRun,
	roomLoop *appRoomLoop) ([]byte, string, error) {
	if err := appRunsIn(app, install.ID, run.Tenancy); err != nil {
		return nil, "", err
	}
	module, resident := "", ""
	timeout, pages := appRunTimeout, appWorkerLimits.memoryPages
	for _, worker := range manifest.Workers {
		if worker.Name == run.Worker {
			module = worker.Module
			timeout, pages = appWorkerRunLimits(worker)
			// An endpoint's calls keep a resident worker's instance.
			if worker.Resident && run.Trigger == "endpoint" {
				resident = install.ID + "/" + worker.Name
			}
		}
	}
	wasm, err := loadAppPackageFile(app, install.PackageHash, module)
	if module == "" || err != nil {
		return nil, "", refusedUnlessStorage(fmt.Errorf("the app has no worker %s", run.Worker), err)
	}
	inputDigest := sha256.Sum256(run.Input)
	runID := security.RandomString(20)
	connection, err := appRunConnection(app, install, run)
	if err != nil {
		return nil, "", err
	}
	started := time.Now()
	record := dbx.Params{
		"id": runID, "install_id": install.ID, "trigger": run.Trigger, "trigger_ref": run.Ref, "subject": run.Subject, "worker": run.Worker,
		"function": run.Function, "input_hash": hex.EncodeToString(inputDigest[:]), "status": "running", "created": started.UnixMilli(),
		"tenancy": run.Tenancy, "connection_id": connection, "undo_input": appRunUndoInput(manifest, run),
		"place": appRunPlace(run), "pages_recorded": 1,
	}
	keepsOutput := appRunHasUndo(manifest, run)
	if keepsOutput {
		record["undo_output"] = ""
	}
	if err := insertAppRun(app, run, runID, record); err != nil {
		return nil, "", err
	}
	host := &appWorkerHost{ctx: withAppRunID(ctx, runID), app: app, install: install, manifest: manifest, run: run, long: long, roomLoop: roomLoop}
	call := appWorkerCall{
		InstallID: install.ID, Tenancy: run.Tenancy, Wasm: wasm, Function: run.Function, Input: run.Input,
		Timeout: timeout, MemoryPages: pages, Resident: resident, CompiledIn: appCompiledCodeIn(app.DataDir(), install.ID, install.PackageHash),
		Ready: func() error { return appStillRuns(app, install.ID, run.Tenancy) },
	}
	// An endpoint's answer is a whole response, such as a vault's sync.
	if run.Trigger == "endpoint" {
		call.MaxOutput = appEndpointAnswerMaxBytes
	}
	var output []byte
	var runErr error
	switch {
	case len(wasm) > appWorkerModuleMaxBytes:
		runErr = errAppWorkerModuleTooLarge
	case long != nil:
		call.Timeout, call.Long = appLongRunLifetime, true
		output, runErr = runAppLongWorker(ctx, call, host.answerBy)
		if long.turnedOff.Load() {
			runErr = errAppTurnedOff
		}
	default:
		output, runErr = appWorkers.call(ctx, call, host.answerBy)
	}
	host.closeSockets()
	status, message := "ok", ""
	if runErr != nil {
		status, message = "failed", appRunFailure(runErr)
		if errors.Is(runErr, errAppWorkerHalted) {
			status = "halted"
		} else if errors.Is(runErr, errAppTurnedOff) {
			status, message = appTurnedOff, ""
		}
		if len(message) > 2000 {
			message = message[:2000]
		}
	}
	outcome := dbx.Params{
		"status": status, "error": message, "logs": host.logs.String(), "log_cut": host.logs.cut, "host_calls": host.calls,
		"duration_ms": time.Since(started).Milliseconds(), "finished": time.Now().UnixMilli(),
		"effects": host.effects.encoded(), "writes": host.effects.writes,
	}
	if keepsOutput && runErr == nil {
		outcome["undo_output"] = appRunUndoOutput(output)
	}
	noteAppOutcome(app, appOutcomeOfRun, runID, outcome)
	return output, runID, runErr
}

// insertAppRun begins a run's record. A run that undoes another takes it in
// the same write, or is refused and never runs.
func insertAppRun(app core.App, run appRun, runID string, record dbx.Params) error {
	if run.Undoes == "" {
		_, err := app.DB().Insert(appRunsTable, record).Execute()
		return err
	}
	return app.RunInTransaction(func(tx core.App) error {
		if _, err := tx.DB().Insert(appRunsTable, record).Execute(); err != nil {
			return err
		}
		return claimAppRunUndo(tx, run.Undoes, runID)
	})
}
