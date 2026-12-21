package messenger

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// Running what an app deployed to run on the server (function_runtime
// "slack"): each function a file of its bundle, run once for each event, in
// an instance of its own, by the runner Slack's own would be
// (serverrun/slack.js). A step of a workflow has its function run in place
// of an app being told of it, and what someone does with what the function
// drew has its handler run in place of an app being asked; what the code
// asks of the messenger goes through the one way out it is given
// (hosted_fetch.go), and what it writes on its console is kept in the app's
// activity.

//go:embed serverrun/slack.js
var slackRunner []byte

const (
	// functionLimit is how long a function may run for a step, as Slack's
	// deployed functions, and pressLimit for what a person did, as long as
	// Slack waits for an interactivity handler.
	functionLimit = 60 * time.Second
	pressLimit    = 10 * time.Second
	// runnerModule and functionModule are what the two modules are named,
	// the first importing the second.
	runnerModule, functionModule = "slack.js", "function.js"
)

// errNotDeployed is an app whose functions run on the server that has no
// code here: none was deployed, or the server runs no app's code.
var errNotDeployed = errors.New("the app's functions aren't deployed to this server")

// hostedFile is the file of a bundle a function is, as the Slack CLI bundles it.
func hostedFile(callback string) string { return "functions/" + callback + ".js" }

// hostedRun runs one of an app's functions for an event (body, as an app is
// sent it), within limit; trace names the run its console is kept by.
func (w *web) hostedRun(ctx context.Context, one heardBy, callback string, body json.RawMessage, token string, limit time.Duration, trace string) (json.RawMessage, error) {
	runner, data := w.service.hostingRunner(), w.service.Data()
	if runner == nil || data == nil {
		return nil, errNotDeployed
	}
	if _, err := data.HostedDeployOf(ctx, one.app.ID); errors.Is(err, store.ErrNotFound) {
		return nil, errNotDeployed
	} else if err != nil {
		return nil, err
	}
	kept, err := data.HostedVariables(ctx, one.app.ID)
	if err != nil {
		return nil, err
	}
	variables := map[string]string{}
	for name, secret := range kept {
		if variables[name], err = data.Unseal(secret); err != nil {
			return nil, err
		}
	}
	if token == "" {
		// What has no step's token is given one of the app's bot for this run alone.
		made, err := w.runToken(ctx, data, one, limit)
		if err != nil {
			return nil, err
		}
		defer w.endRunToken(data, made)
		token = made
	}
	input, err := json.Marshal(map[string]any{"body": body, "context": map[string]any{"bot_access_token": token, "team_id": cmpOr(one.workspace.ID, one.installation.Workspace, one.installation.Org), "variables": variables}})
	if err != nil {
		return nil, err
	}
	console := &hostedConsole{}
	app, file := one.app.ID, hostedFile(callback)
	output, err := runner.Run(ctx, HostedJob{
		Modules: []HostedModule{
			{Name: runnerModule, Code: func() ([]byte, error) { return slackRunner, nil }},
			{Name: functionModule, Code: func() ([]byte, error) { return data.HostedFile(ctx, app, file) }},
		},
		Entry: runnerModule, Input: input, Owner: app, Limit: limit, Fetch: w.hostedFetch(one), Log: console.line,
	})
	var failed HostedFailed
	if errors.As(err, &failed) {
		// An error thrown and caught by none is written where the code's own lines are, as Deno writes it.
		console.line("error", strings.TrimSpace("Uncaught "+failed.Message+"\n"+failed.Stack))
	} else if err != nil {
		console.line("error", hostedWhy(err, limit))
	}
	// Each run says what it wrote, nothing included, as Slack's.
	said := store.AppOutput{Trace: trace, Component: functionID(app, callback), Log: console.text(), At: w.now().UnixMicro()}
	_ = data.Write(context.WithoutCancel(ctx), func(writer *store.Writer) error { return writer.AddAppOutput(app, said) })
	return output, err
}

// hostedWhy is why a run failed, as the app's activity says it.
func hostedWhy(err error, limit time.Duration) string {
	var failed HostedFailed
	switch {
	case errors.As(err, &failed):
		return failed.Message
	case errors.Is(err, ErrHostedTimedOut):
		return fmt.Sprintf("The function ran past its %d seconds.", int(limit/time.Second))
	case errors.Is(err, ErrHostedBusy):
		return "The server was running as much of its apps' code as it can at once."
	case errors.Is(err, errNotDeployed):
		return "The app's functions aren't deployed to this server."
	case errors.Is(err, context.Canceled):
		return "The server stopped while the function ran."
	}
	return "The function couldn't be run (" + err.Error() + ")."
}

// hostedConsole is what a run wrote on its console, a line at a time; the
// engine bounds how much.
type hostedConsole struct{ lines []string }

func (console *hostedConsole) line(_, text string) { console.lines = append(console.lines, text) }

func (console *hostedConsole) text() string { return strings.Join(console.lines, "\n") }

// runToken makes a token of an app's bot for one run alone, past which it
// ends.
func (w *web) runToken(ctx context.Context, data *store.Store, one heardBy, limit time.Duration) (string, error) {
	token := newSecret("xoxb-", 32)
	return token, data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddToken(token, store.Token{Kind: "bot", App: one.app.ID, Installation: one.installation.ID, User: one.installation.BotUser, Scopes: one.installation.BotScopes,
			Expires: w.now().Add(limit + time.Minute).Unix()}, w.now())
	})
}

func (w *web) endRunToken(data *store.Store, token string) {
	_ = data.Write(context.Background(), func(writer *store.Writer) error {
		_, err := writer.RevokeToken(token, w.now())
		return err
	})
}

// runHostedStep runs the function a step of a workflow asks of an app, beside
// the run: the function completes the step itself (functions.completeSuccess),
// or says it will later; one that fails, or ends without, fails it with why.
func (w *web) runHostedStep(one heardBy, doing store.FunctionRun, event realtime.Event, token string) {
	data := w.service.Data()
	if data == nil {
		return
	}
	ctx := w.loops.ctx()
	guard.Go("hosted function", func() {
		defer func() {
			_ = data.Write(context.Background(), func(writer *store.Writer) error { return writer.HostedRan(doing.ID) })
		}()
		body, err := one.payload(event, newSecret("Ev", 6), one.bot.ID, true, w.now(), w.origin())
		if err == nil {
			_, err = w.hostedRun(ctx, one, doing.Callback, body, token, functionLimit, "Tr"+doing.Run)
		}
		if err != nil {
			why := hostedWhy(err, functionLimit)
			_ = w.workflows.appDone(context.WithoutCancel(ctx), caller{data: data, itself: true}, doing, func(*runState) error { return &appFailed{why: why} })
		}
	})
}

// endHostedLeft fails the steps whose code was running as the server last
// stopped: it may have done part of what it does, so it isn't run again.
func (w *web) endHostedLeft() {
	data := w.service.Data()
	if data == nil {
		return
	}
	ctx := w.loops.ctx()
	left, err := data.HostedLeftRunning(ctx)
	if err != nil {
		return
	}
	for _, id := range left {
		if doing, err := data.FunctionRunByID(ctx, id); err == nil && doing.EndedAt == 0 {
			_ = w.workflows.appDone(ctx, caller{data: data, itself: true}, doing, func(*runState) error {
				return &appFailed{why: "The server stopped while the function ran; it isn't run again."}
			})
		}
		_ = data.Write(ctx, func(writer *store.Writer) error { return writer.HostedRan(id) })
	}
}

// hostedInteract has the function a press is of answer it, in place of an
// app asked at its address.
func (w *web) hostedInteract(ctx context.Context, one heardBy, payload map[string]any, whole any) (json.RawMessage, error) {
	callback, step := "", ""
	if function, ok := payload["function_data"].(map[string]any); ok {
		if named, ok := function["function"].(map[string]any); ok {
			callback, _ = named["callback_id"].(string)
		}
		step, _ = function["execution_id"].(string)
	}
	if callback == "" {
		// Only what a function drew has a handler to answer it.
		return nil, appRefusal(errNotAnswer)
	}
	body, err := json.Marshal(whole)
	if err != nil {
		return nil, err
	}
	token, _ := payload["bot_access_token"].(string)
	// What it writes is said of the run of the step it drew, as Slack's.
	trace := newSecret("Tr", 8)
	if data := w.service.Data(); data != nil && step != "" {
		if doing, err := data.FunctionRunByID(ctx, step); err == nil {
			trace = "Tr" + doing.Run
		}
	}
	answer, err := w.hostedRun(ctx, one, callback, body, token, pressLimit, trace)
	if err != nil {
		return nil, appRefusal(errNotAnswer)
	}
	return answer, nil
}
