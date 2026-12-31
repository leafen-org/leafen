package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// An app's worker calls the server's services through the host function
// leafen_call, as the person who ran the action and as the app: the server
// makes the request under what that person let the app do (uses.go), by the
// rules an agent of theirs meets (account.Apps). Every call is kept in the
// platform's record of calls.

// maxCallBody bounds what a worker's leafen_call sends; what it is answered
// is bounded by the server, which says so (account.Apps.Call).
const maxCallBody = 1 << 20

// callRequest is what a worker sends leafen_call: a request to one of the
// server's services, by its path on the server (/drive/v3/…, /api/leafen/v1/…),
// and what it sends — JSON in body, words in text or bytes in blob.
type callRequest struct {
	// As "app" asks as the app's own account in its place in Organization
	// (tables.go); with Person, as the run's person there, their own tables too.
	// With a path of the drive's it asks for the app's own files (app_files.go).
	As           string            `json:"as"`
	Organization string            `json:"organization"`
	Person       bool              `json:"person"`
	Method       string            `json:"method"`
	Path         string            `json:"path"`
	Header       map[string]string `json:"header"`
	Body         json.RawMessage   `json:"body"`
	Text         string            `json:"text"`
	Blob         []byte            `json:"blob"`
}

// content is what the request sends and the type it goes as unless the
// worker names one; "body": null sends none.
func (asked callRequest) content() ([]byte, string) {
	switch {
	case len(asked.Blob) > 0:
		return asked.Blob, "application/octet-stream"
	case asked.Text != "":
		return []byte(asked.Text), "text/plain; charset=utf-8"
	case len(asked.Body) > 0 && string(asked.Body) != "null":
		return asked.Body, "application/json"
	}
	return nil, ""
}

// header is one of the request's headers, whatever case it is written in.
func (asked callRequest) header(name string) string {
	for given, value := range asked.Header {
		if strings.EqualFold(given, name) {
			return value
		}
	}
	return ""
}

// calledAsks answers what needs its person's yes in a run another app called:
// no one is asked in the middle of another app's work.
var calledAsks = refusedCall(http.StatusForbidden, "asks_person", "This needs the person's yes, which an action another app called doesn't ask for: they do it in this app.")

// callReplyHeaders are the headers of an answer a worker is told.
var callReplyHeaders = []string{"Content-Range", "Etag", "Location", "Range", "Retry-After"}

// leftOutHeader names what the pages wrote another way than an app asked.
const leftOutHeader = "Leafen-Left-Out"

// callReply is an answer as a worker reads it: JSON in body, words in text,
// anything else in blob, its bytes in base64 as leafen_sql gives them.
func callReply(came account.AppAnswer) ([]byte, error) {
	reply := map[string]any{"status": came.Status, "contentType": came.Header.Get("Content-Type")}
	header := map[string]string{}
	for _, name := range callReplyHeaders {
		if value := came.Header.Get(name); value != "" {
			header[strings.ToLower(name)] = value
		}
	}
	if len(header) > 0 {
		reply["header"] = header
	}
	// What of its change went in another way, as it may not have it read outside (internal/app/app_pictures_outside.go).
	if said, err := strconv.Unquote(came.Header.Get(leftOutHeader)); err == nil && json.Valid([]byte(said)) {
		reply["leftOut"] = json.RawMessage(said)
	}
	switch {
	case len(came.Body) == 0:
	case json.Valid(came.Body):
		reply["body"] = json.RawMessage(came.Body)
	case utf8.Valid(came.Body):
		reply["text"] = string(came.Body)
	default:
		reply["blob"] = came.Body
	}
	return json.Marshal(reply)
}

// refusedCall is a refusal of the platform's as a call's answer: the app
// tells what happened by the status, whoever refused.
func refusedCall(status int, code, message string) account.AppAnswer {
	body, _ := json.Marshal(map[string]any{"ok": false, "error": code, "message": message})
	return account.AppAnswer{Status: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: body}
}

// callWithin makes an app's call and waits for its answer while ctx lasts;
// the request ends with ctx too, and a service that goes on all the same
// goes on without the app. Each call is recorded, one whose answer never
// came with no status: it may have done something.
func (service *Service) callWithin(ctx context.Context, made account.AppCall) (account.AppAnswer, error) {
	type answered struct {
		answer account.AppAnswer
		err    error
	}
	came := make(chan answered, 1)
	go func() {
		each := answered{}
		// What the service does wrong ends its own answer, never the server.
		defer func() {
			if recovered := recover(); recovered != nil {
				each = answered{err: fmt.Errorf("the service stopped on a defect, logged as %s", logPanic("an app's call to a service", recovered))}
			}
			service.record(context.WithoutCancel(ctx), made.App, made.Person, made.Method, made.Target, each.answer.Status)
			service.counted(context.WithoutCancel(ctx), made.App.ID, each.answer.Status)
			came <- each
		}()
		each.answer, each.err = service.checks.Apps.Call(ctx, made)
		switch {
		case errors.Is(each.err, account.ErrAppNotAllowed):
			each = answered{answer: refusedCall(http.StatusForbidden, "not_allowed", "The person hasn't let this app use this service.")}
		case errors.Is(each.err, account.ErrAppNoWay):
			each = answered{answer: refusedCall(http.StatusForbidden, "person_held", "No app may act as this person now.")}
		case errors.Is(each.err, account.ErrAppNoService):
			each = answered{answer: refusedCall(http.StatusNotFound, "no_service", "No service that takes apps' requests answers this path.")}
		}
	}()
	select {
	case each := <-came:
		return each.answer, each.err
	case <-ctx.Done():
		return account.AppAnswer{}, saysNo(reasonFailed, "the service hadn't answered by then")
	}
}

// caller is the host function leafen_call for one run of an installed app's
// worker, which goes by the name given (by), made for the request a person ran
// the action with (none for a schedule's run). A request its person is asked about first waits for them
// (asks.go): the worker is told so with status 202 and the name it waits by —
// but in a run another app called, which asks no one. A path of another app's
// runs one of its actions (app_calls.go).
func (service *Service) caller(run performance, by account.App, person account.Identity, reads bool) appengine.HostFunc {
	app, made, asks := run.app, run.made, run.asks
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := callRequest{}
		address := (*url.URL)(nil)
		err := json.Unmarshal(payload, &asked)
		if err == nil {
			address, err = url.ParseRequestURI(asked.Path)
		}
		if err != nil || address.Host != "" || !account.PlainPath(address) {
			return nil, saysNo(reasonRequest, `leafen_call takes {"method": "GET", "path": "/service/…", "header": {…}, "body": …}, its path with no "//", "." or ".."`)
		}
		body, contentType := asked.content()
		if len(body) > maxCallBody {
			return nil, saysNo(reasonSize, "the body is larger than %d KB", maxCallBody>>10)
		}
		method := strings.ToUpper(asked.Method)
		if method == "" {
			method = http.MethodGet
		}
		if err := run.sealedCall(asked, method, address.Path); err != nil {
			return nil, err
		}
		if strings.HasPrefix(address.Path, Prefix) && asked.As == "" && !asked.Person {
			came := service.callAction(ctx, run, method, address.Path, asked.header("Idempotency-Key"), body)
			service.recordAction(context.WithoutCancel(ctx), run, person, method, address.Path, came.Status)
			return callReply(came)
		}
		header := http.Header{}
		for name, value := range asked.Header {
			header.Set(name, value)
		}
		if contentType != "" && header.Get("Content-Type") == "" {
			header.Set("Content-Type", contentType)
		}
		if asked.As == "app" && asksDrive(address.Path) {
			return service.callDrive(ctx, run, person, reads, asked, method, address, header, body)
		}
		if service.checks.Apps.Call == nil {
			return nil, saysNo(reasonNotHere, "this server calls no service for apps")
		}
		call := account.AppCall{App: by, Person: person, For: made, Method: method, Target: asked.Path, Header: header, Body: body}
		if run.heldAsGuests() {
			return callReply(refusedCall(http.StatusForbidden, reasonGuests, "What someone with no account sets going reaches none of the server's services."))
		}
		if asked.As == "app" {
			if reads && method != http.MethodGet && method != http.MethodHead {
				return nil, saysNo(reasonChanges, "the manifest says this action only reads (reads): as the app it only reads too")
			}
			request := account.AppRequest{Method: method, Target: asked.Path, Header: header, Body: body}
			if asked.Person {
				if person.UserID == "" || strings.HasPrefix(person.UserID, "guest:") {
					return nil, saysNo(reasonRequest, `leafen_call "person": true asks as the run's person, and this run is for no one with an account`)
				}
				request.Person = person.UserID
			}
			came, err := service.callAsApp(ctx, app, person, made, asked.Organization, request)
			if err != nil {
				return nil, err
			}
			if came.Asks != nil && request.Person != "" {
				if run.called != nil {
					return callReply(calledAsks)
				}
				return service.waitFor(ctx, call, asked.Organization, *came.Asks, asks)
			}
			return callReply(came)
		} else if asked.As != "" {
			return nil, saysNo(reasonRequest, `leafen_call "as" is "app", or left out for the person`)
		} else if asked.Person {
			return nil, saysNo(reasonRequest, `leafen_call "person": true goes with "as": "app" and its organization`)
		}
		came, err := service.callWithin(ctx, call)
		if err != nil {
			return nil, err
		}
		if shut := service.shutAt(app, address.Path, came, reads || person.Grade == account.GradeRead); shut != nil {
			return callReply(*shut)
		}
		if came.Asks != nil {
			if run.called != nil {
				return callReply(calledAsks)
			}
			return service.waitFor(ctx, call, "", *came.Asks, asks)
		}
		return callReply(came)
	}
}

// waitFor holds a request its person is asked about first — in the
// organization's place of the app's as them, where one is named — and
// tells the worker it waits, or why it doesn't.
func (service *Service) waitFor(ctx context.Context, call account.AppCall, organization string, question account.AppQuestion,
	asks *asksOfRun) ([]byte, error) {
	waiting, refused, err := service.hold(ctx, call, organization, question)
	if err != nil {
		return nil, err
	}
	if refused != nil {
		return callReply(*refused)
	}
	asks.add(waiting)
	return json.Marshal(map[string]any{"status": http.StatusAccepted, "waiting": waiting.ID})
}

// shutAt is a service's refusal as what it is where the administrator keeps
// from the app what it asked: not_approved, which nobody's letting it changes,
// in place of the person not having let it (not_allowed) or of a key that only
// reads. nil where the refusal is another's.
func (service *Service) shutAt(app *installed, path string, came account.AppAnswer, reads bool) *account.AppAnswer {
	if came.Status != http.StatusForbidden || service.checks.Apps.ServiceAt == nil {
		return nil
	}
	part := "uses." + service.checks.Apps.ServiceAt(path)
	shut := app.keptShut(part)
	if shut == nil && !reads && scopeRefused(came.Body) {
		shut = app.keptShut(part + "." + string(account.AppChanges))
	}
	if shut == nil {
		return nil
	}
	said := refusedCall(http.StatusForbidden, reasonNotApproved, shut.Error())
	return &said
}

// scopeRefused says an answer refuses a change for the key it came by only reading.
func scopeRefused(body []byte) bool {
	said := struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}{}
	return json.Unmarshal(body, &said) == nil && said.Error.Code == "LEAFEN_USER_KEY_SCOPE"
}
