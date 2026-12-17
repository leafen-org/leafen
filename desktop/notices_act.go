package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// A phone's notification has buttons as the inbox's line has: 읽음으로
// 표시 and 보관 on every one, and 답글 on a comment's, whose words go into
// the discussion it is about. Each acts on the server the notification came
// from, as the account that received it — the caller gives that account's
// own token, never whichever sign-in the app keeps for the server by the
// time a button is pressed — over a connection showing the identity
// remembered there as fetchNotices' does.
//
// A reply's words are the person's: they go whole — the server's own limit
// is the only one, and it refuses with its reason — and a press that doesn't
// go says why (noticeNotSent…), its notification showing again with the
// words in it to send again. What a press asks has the same request ID each
// time it is made with the same words (noticeRequestID), so a press made
// again after its answer was lost is the one request, which the server
// answers with what it did the first time: a reply goes once.

const (
	noticeActionRead    = "read"
	noticeActionArchive = "archive"
	noticeActionReply   = "reply"
)

// Why a press didn't go, for its notification to say in the phone's words.
const (
	// The server wasn't reached, or no answer came back in time.
	noticeNotSentUnreachable = "unreachable"
	// The server no longer takes the sign-in the app keeps for it.
	noticeNotSentSignedOut = "signed-out"
	// The person may no longer do it there.
	noticeNotSentForbidden = "forbidden"
	// The server is too busy for it now and says to ask again.
	noticeNotSentBusy = "busy"
	// The server refused it for another reason.
	noticeNotSentRefused = "refused"
)

var errNoticeAction = errors.New("the notification can't do that")

// noticeButtonWait is how long a button waits for its server's answer. The
// phone gives the app only a short while for a notification's button —
// Android stops an app still at it after about ten seconds, the press with
// it — so an answer not back by then counts as none (noticeNotSentUnreachable)
// and the notification says so in time.
const noticeButtonWait = 8 * time.Second

// noticeRefusal is a press the server answered without doing it: why, as
// the noticeNotSent… names it, and the server's own answer.
type noticeRefusal struct {
	why    string
	answer string
}

func (refusal *noticeRefusal) Error() string { return refusal.why + ": " + refusal.answer }

// noticeNotSentWhy is why a press didn't go, as the notification says it;
// "" when it did.
func noticeNotSentWhy(err error) string {
	var refusal *noticeRefusal
	switch {
	case err == nil:
		return ""
	case errors.As(err, &refusal):
		return refusal.why
	case errors.Is(err, errNoticeAction):
		return noticeNotSentRefused
	default:
		// No answer: not reached, the connection lost, the wait over, or
		// another server at the address than the one remembered there.
		return noticeNotSentUnreachable
	}
}

// actOnNotice does one of a notification's buttons on its server.
func actOnNotice(ctx context.Context, watch noticeWatch, token string, notice phoneNotice, action, text string) error {
	profile, err := profileOrigin(watch.Profile)
	if err != nil || token == "" || notice.ID == "" || strings.HasPrefix(notice.ID, "more-") {
		return errNoticeAction
	}
	var path string
	var body any
	switch action {
	case noticeActionRead, noticeActionArchive:
		if notice.WorkspaceID == "" {
			return errNoticeAction
		}
		path = "/api/leafen/v1/workspaces/" + url.PathEscape(notice.WorkspaceID) + "/notifications/" + action
		input := map[string]any{"requestId": noticeRequestID("request", notice.ID, action), "notificationIds": []string{notice.ID}}
		if action == noticeActionRead {
			input["mode"] = "selected"
		}
		body = input
	case noticeActionReply:
		text = strings.TrimSpace(text)
		if notice.Reply == nil || notice.Reply.ParentID == "" || !strings.HasPrefix(notice.Reply.Path, "/api/leafen/v1/") || text == "" {
			return errNoticeAction
		}
		path = notice.Reply.Path
		body = map[string]any{"id": noticeRequestID("comment", notice.ID, text), "requestId": noticeRequestID("request", notice.ID, action, text),
			"parentId": notice.Reply.ParentID, "body": map[string]any{"rich": []map[string]string{{"text": text}}}}
	default:
		return errNoticeAction
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, profile+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := askServer(profile, watch.Identity, request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 200 && response.StatusCode <= 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<16))
		return nil
	}
	answer := struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}{}
	_ = json.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&answer)
	// The reply's ID is made from the notice and its words: a comment the
	// server already has under it is this reply, sent before.
	if action == noticeActionReply && response.StatusCode == http.StatusConflict && answer.Error.Code == "LEAFEN_COMMENT_ID_CONFLICT" {
		return nil
	}
	return &noticeRefusal{why: noticeAnswerWhy(response.StatusCode, answer.Error.Code), answer: response.Status + " " + answer.Error.Code}
}

// noticeAnswerWhy is why a server's answer that isn't a success didn't do a
// press: code is the server's own error code, "" when the answer came from
// something in front of it.
func noticeAnswerWhy(status int, code string) string {
	switch {
	case code == "" && (status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout):
		return noticeNotSentUnreachable
	case status == http.StatusUnauthorized:
		return noticeNotSentSignedOut
	case status == http.StatusForbidden && code == "LEAFEN_PERMISSION_DENIED":
		return noticeNotSentForbidden
	case status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable:
		return noticeNotSentBusy
	default:
		return noticeNotSentRefused
	}
}

// noticeRequestID is an ID made from what a press asks — the same parts,
// the same ID.
func noticeRequestID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}
