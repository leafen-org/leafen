package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a request to Notion failed, and what the person and an agent are told
// of it: Notion refusing the token, Notion asking to wait (its request limit,
// 429, or Notion overloaded for a moment, 529 — notionProviderAsksToWait),
// no way through to Notion at all (this server off the internet, a
// name that doesn't resolve, a refused connection), Notion answering with
// a failure or not in time, or Notion having blocked the connection's API
// access (notionProviderBlocked). Only the third is the internet's
// (2026-11-13: a scope read Notion kept asking to wait said to check that the
// server reaches the internet).
type notionProviderFailure int

const (
	notionProviderAnswerFailed notionProviderFailure = iota
	notionProviderTokenRefused
	notionProviderAskedToWait
	notionProviderOutOfReach
	notionProviderAccessBlocked
)

// notionProviderFailureOf tells how err failed. askedToWait is whether
// Notion asked the connection to wait while the request went on: a read
// that waits that out (the import scope) and runs out of time then failed
// because of the wait, not because Notion was slow.
func notionProviderFailureOf(err error, askedToWait bool) notionProviderFailure {
	if notionProviderTokenRejected(err) {
		return notionProviderTokenRefused
	}
	if notionProviderBlocked(err) {
		return notionProviderAccessBlocked
	}
	var limited *notionProviderRateLimitError
	var status *notionProviderStatusError
	if errors.As(err, &limited) || (errors.As(err, &status) && notionProviderAsksToWait(status.status)) {
		return notionProviderAskedToWait
	}
	var timedOut *notionProviderTimeoutError
	if askedToWait && (errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timedOut)) {
		return notionProviderAskedToWait
	}
	if notionProviderOutOfReachError(err) {
		return notionProviderOutOfReach
	}
	return notionProviderAnswerFailed
}

// notionProviderOverloaded is the status of Notion overloaded for a moment
// (service_overload); net/http has no name for it.
const notionProviderOverloaded = 529

// notionProviderAsksToWait is a status by which Notion asks the connection to
// wait and ask again after Retry-After: its request limit (429) and its being
// overloaded for a moment (529), both asked again the same way, so a large
// migration goes on after the wait instead of failing after its own three
// short ones.
func notionProviderAsksToWait(status int) bool {
	return status == http.StatusTooManyRequests || status == notionProviderOverloaded
}

// notionProviderAskedToWaitUntil is when an answer by which Notion asks the
// connection to wait lets it ask again: its Retry-After in whole seconds, or
// the same wait its body repeats in additional_data.retry_after (a string of
// whole seconds) when the header is missing or can't be read. A 429 that
// says the connection's API access is blocked asks for no wait, whatever it
// carries: waiting doesn't lift it (notionProviderAnswerBlocked).
func notionProviderAskedToWaitUntil(now time.Time, status int, header http.Header, body []byte) (time.Time, bool) {
	if !notionProviderAsksToWait(status) || notionProviderAnswerBlocked(status, body) {
		return time.Time{}, false
	}
	if retryAt, ok := notionProviderRetryAt(now, header.Get("Retry-After")); ok {
		return retryAt, true
	}
	retryAfter := notionProviderAnswerDataOf(body).RetryAfter
	if len(retryAfter) == 0 {
		return time.Time{}, false
	}
	wait := string(retryAfter)
	var text string
	if json.Unmarshal(retryAfter, &text) == nil {
		wait = text
	}
	return notionProviderRetryAt(now, wait)
}

// notionProviderAnswerData is what the body of a Notion answer that failed
// adds in its additional_data: the wait it asks for, and for a 429 which of
// Notion's limits the request met.
type notionProviderAnswerData struct {
	RetryAfter      json.RawMessage `json:"retry_after"`
	RateLimitReason string          `json:"rate_limit_reason"`
}

func notionProviderAnswerDataOf(body []byte) notionProviderAnswerData {
	var answer struct {
		AdditionalData notionProviderAnswerData `json:"additional_data"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return notionProviderAnswerData{}
	}
	return answer.AdditionalData
}

// notionProviderBlockedReason is the rate_limit_reason of a 429 by which
// Notion says it has blocked the connection's API access.
const notionProviderBlockedReason = "public_api_request_blocked"

// notionProviderAnswerBlocked reports an answer by which Notion says it has
// blocked the connection's API access: a 429 like its request limit, but one
// that asking again, after any wait, doesn't lift — only Notion's support
// does. Read as a wait, a Notion move asked again without end and told the
// person only to wait a while.
func notionProviderAnswerBlocked(status int, body []byte) bool {
	return status == http.StatusTooManyRequests && notionProviderAnswerDataOf(body).RateLimitReason == notionProviderBlockedReason
}

// notionProviderAnswerMissing reports the answer by which Notion says a page,
// database or block isn't there for this connection: a 404 whose code is
// object_not_found, for one the connection isn't on as for one that is no
// more. Its message names the one or the other loosely, so what was asked for
// says what it is.
func notionProviderAnswerMissing(status int, body []byte) bool {
	if status != http.StatusNotFound {
		return false
	}
	answer := struct {
		Code string `json:"code"`
	}{}
	return json.Unmarshal(body, &answer) == nil && answer.Code == "object_not_found"
}

// notionProviderMissing reports a request Notion answered so.
func notionProviderMissing(err error) bool {
	var status *notionProviderStatusError
	return errors.As(err, &status) && status.missing
}

// notionProviderBlocked reports a request that failed because Notion has
// blocked the connection's API access (notionProviderAnswerBlocked).
func notionProviderBlocked(err error) bool {
	var status *notionProviderStatusError
	return errors.As(err, &status) && status.blocked
}

// notionProviderFailureCode is the code a Notion read that failed for good is
// kept under: the token refused, the connection's API access blocked, or
// Notion failing.
func notionProviderFailureCode(err error) string {
	switch notionProviderFailureOf(err, false) {
	case notionProviderTokenRefused:
		return errorCodeNotionImportTokenRejected
	case notionProviderAccessBlocked:
		return errorCodeNotionImportProviderBlocked
	}
	return errorCodeNotionImportProviderFailed
}

func notionProviderRetryAt(now time.Time, raw string) (time.Time, bool) {
	seconds, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	maximumSeconds := int64((time.Duration(1<<63 - 1)) / time.Second)
	if err != nil || seconds < 0 || seconds > maximumSeconds {
		return time.Time{}, false
	}
	return now.Add(time.Duration(seconds) * time.Second), true
}

// notionProviderOutOfReachError is a request that found no way through to
// Notion: its name didn't resolve, no connection could be made, or the
// connection wasn't Notion's (a certificate that isn't).
func notionProviderOutOfReachError(err error) bool {
	var name *net.DNSError
	var operation *net.OpError
	var certificate *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	return errors.As(err, &name) || (errors.As(err, &operation) && operation.Op == "dial") ||
		errors.As(err, &certificate) || errors.As(err, &authority) || errors.As(err, &hostname)
}

// askedToWaitSince is whether Notion asked the connection to wait (a 429 or
// a 529 with its wait) at or after since, or still held it then from an ask
// before: a read begun within such a wait waited for it, and one that ran out
// of time meanwhile said Notion didn't answer (notion_import_wait.go).
func (owner *notionProviderAdmissionOwner) askedToWaitSince(connectionID string, since time.Time) bool {
	if owner == nil {
		return false
	}
	owner.mu.Lock()
	lane := owner.lanes[connectionID]
	owner.mu.Unlock()
	if lane == nil {
		return false
	}
	lane.mu.Lock()
	defer lane.mu.Unlock()
	return (!lane.limitedAt.IsZero() && !lane.limitedAt.Before(since)) || lane.retryAfter.After(since)
}

// notionImportSavedTokenRejected is what a request through a saved
// connection says when Notion refuses its token.
const notionImportSavedTokenRejected = "Notion no longer accepts this connection's token."

// notionProviderAPIError answers a Notion request that failed as
// notionProviderFailureOf tells it: a token Notion refuses, with what to say
// (2026-10-25: a made-up token read only as "Notion 연결을 저장하지
// 못했습니다"), Notion asking to wait, Notion out of reach, Notion having
// blocked the connection's API access, or Notion failing to answer — each its
// own code, so the window says which. How long Notion asks to wait goes in
// Retry-After, which the window says in its own words, and in the message.
func notionProviderAPIError(event *core.RequestEvent, err error, rejected string, askedToWait bool) error {
	switch notionProviderFailureOf(err, askedToWait) {
	case notionProviderTokenRefused:
		return apiError(event, http.StatusUnprocessableEntity, errorCodeNotionImportTokenRejected, rejected)
	case notionProviderAskedToWait:
		message := "Notion asked to wait: too many requests for now."
		if wait, named := notionProviderWaitLeft(err); named {
			event.Response.Header().Set("Retry-After", strconv.Itoa(requestWindowRetryAfter(wait)))
			message += " Try again in " + notionProviderWaitSaid(wait) + "."
		}
		return apiError(event, http.StatusBadGateway, errorCodeNotionImportProviderLimited, message)
	case notionProviderOutOfReach:
		return apiError(event, http.StatusBadGateway, errorCodeNotionImportProviderUnreachable, "Couldn't reach Notion.")
	case notionProviderAccessBlocked:
		return apiError(event, http.StatusBadGateway, errorCodeNotionImportProviderBlocked,
			"Notion has blocked this connection's API access; trying again won't lift it. Contact Notion support.")
	}
	return apiError(event, http.StatusBadGateway, errorCodeNotionImportProviderFailed, "Notion didn't answer the request.")
}

// notionProviderFailureReason says to an agent, for the person, why a
// request to Notion failed and what to do, as the window says it.
func notionProviderFailureReason(err error, askedToWait bool) string {
	switch notionProviderFailureOf(err, askedToWait) {
	case notionProviderTokenRefused:
		return notionImportFailureReason(errorCodeNotionImportTokenRejected, "")
	case notionProviderAskedToWait:
		again := "a minute"
		if wait, named := notionProviderWaitLeft(err); named {
			again = notionProviderWaitSaid(wait)
		}
		return "Notion asked Leafen to wait (too many requests for now); try again in " + again
	case notionProviderOutOfReach:
		return "Leafen couldn't reach Notion: check that the Leafen server reaches the internet, then try again"
	case notionProviderAccessBlocked:
		return notionImportFailureReason(errorCodeNotionImportProviderBlocked, "")
	}
	return "Notion didn't answer the request; try again in a moment"
}

// notionProviderNamedWait is a request that ended with Notion asking to wait
// and saying how long: one no one waits for, or whose caller's time the wait
// goes past (waitsOut).
func notionProviderNamedWait(err error) bool {
	var limited *notionProviderRateLimitError
	return errors.As(err, &limited)
}

// notionProviderWaitLeft is how long such a wait has left, and whether err
// is one.
func notionProviderWaitLeft(err error) (time.Duration, bool) {
	var limited *notionProviderRateLimitError
	if !errors.As(err, &limited) {
		return 0, false
	}
	return time.Until(limited.retryAt), true
}

// notionProviderWaitSaid is a wait as an answer says it after "in": the
// seconds of a short one, which an agent waits out itself, else its minutes or
// hours, never fewer than are left.
func notionProviderWaitSaid(wait time.Duration) string {
	count, unit, about := requestWindowRetryAfter(wait), "second", ""
	if count > 90 {
		count, unit, about = (count+59)/60, "minute", "about "
	}
	if unit == "minute" && count > 90 {
		count, unit = (count+59)/60, "hour"
	}
	if count != 1 {
		unit += "s"
	}
	return about + strconv.Itoa(count) + " " + unit
}

// notionProviderTimeoutError is a request to Notion that ran past its own
// time while its caller was still waiting: Notion slow for a moment, which
// may pass (2026-11-05: one answer over 30 seconds ended a run of a real
// workspace at its first attempt, the client's timeout read as the caller's).
type notionProviderTimeoutError struct{ err error }

func (e *notionProviderTimeoutError) Error() string { return e.err.Error() }
func (e *notionProviderTimeoutError) Unwrap() error { return e.err }

// notionProviderTimedOut marks a request's own timeout; the caller's
// context ending stays as it is.
func notionProviderTimedOut(ctx context.Context, err error) error {
	if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		return &notionProviderTimeoutError{err: err}
	}
	return err
}

// notionProviderConnectionFailure reports a request to Notion that failed
// for the connection as a whole rather than for the one thing it asked for:
// Notion refusing the token, asking to wait, having blocked the connection's
// API access, out of reach, or failing or slow to answer. What Notion won't
// give of that one thing — gone, not shared or not readable
// (notionProviderRefused) — is the thing's own, as an answer without it
// and a file's own download are. Reading a file's new link passes such a
// failure on as it is (notionFileRefreshFailure): a run waits out Notion's
// wait without spending an attempt, or ends on the refusal it is, and
// copying a file again says which rather than that the file isn't valid.
func notionProviderConnectionFailure(err error) bool {
	var file *notionFileFetchFailure
	if err == nil || errors.As(err, &file) || notionProviderRefused(err) {
		return false
	}
	return notionProviderTokenRejected(err) || notionProviderBlocked(err) || notionProviderMayPass(err)
}

// notionProviderMayPass reports a failure that may pass on its own: Notion
// asking to wait, busy, slow or down for a moment (409, 429, 5xx, a request
// past its own time), or the answer lost on the way. Notion refusing the
// request or the token, Notion having blocked the connection's API access (a
// 429 that says so), and the caller's own time running out, are not.
func notionProviderMayPass(err error) bool {
	var timedOut *notionProviderTimeoutError
	if errors.As(err, &timedOut) {
		return true
	}
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	// A file Notion keeps that didn't come this time is tried again with the
	// rest, as Notion not answering is (2026-11-06: one file's download
	// failing under load ended a whole real migration as "Leafen stopped").
	var file *notionFileFetchFailure
	if errors.As(err, &file) {
		return file.kind == "transient"
	}
	var limited *notionProviderRateLimitError
	var status *notionProviderStatusError
	switch {
	case errors.As(err, &limited):
		return true
	case errors.As(err, &status):
		return !status.blocked && (status.status == http.StatusConflict || status.status == http.StatusTooManyRequests || status.status >= 500)
	}
	var transport *url.Error
	var network net.Error
	return errors.As(err, &transport) || errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF)
}
