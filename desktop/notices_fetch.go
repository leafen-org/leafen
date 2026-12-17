package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"
)

// The apps ask the server what came since they last asked, show each as a
// notification and set the unread count. A desktop's menu bar asks every
// server it keeps a sign-in for while the app runs (notices_watch_desktop.go),
// for the pages' notices and every other service's in one list, each opening
// its place.
// A phone's official app gets push through Leafen's push relay too; beside
// it, while open, it has its window keep the count, and when the system
// wakes it for a background refresh asks the server its window last watched
// — all it gets from a server whose administrator turned push to the phone
// apps off: the window hands over what it watched, the sign-in comes from
// the app's own secret storage. A server whose identity the window remembers (a Tailscale
// address) must show that identity on the connection the sign-in goes over.

// noticeWatch is what the window last watched on a phone.
type noticeWatch struct {
	Profile    string   `json:"profile"`
	Workspaces []string `json:"workspaces"`
	Through    int64    `json:"through"`
	// The server identity the window remembers there, "" for none.
	Identity string `json:"identity,omitempty"`
	// A desktop's mark for this computer on that server, so its browsers
	// leave what the menu bar shows to it (notices_computer_desktop.go); a
	// phone's has none.
	Computer string `json:"-"`
	// Services asks for the other services' notices too — the messenger's,
	// the drive's, installed apps' — in the first ask, with no workspace if
	// there are none: a desktop's, where the server gives them; a phone's
	// app of each service gets its own by push.
	Services bool `json:"-"`
}

type phoneNotice struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	URL        string `json:"url"`
	OccurredAt int64  `json:"occurredAt"`
	// The leafen: link a tap opens: the page on that server.
	Link string `json:"link"`
	// The workspace it is in, the page it is about and, for a comment's,
	// where a reply goes: what the notification's buttons act by
	// (notices_act.go).
	WorkspaceID string       `json:"workspaceId,omitempty"`
	Place       string       `json:"place,omitempty"`
	Reply       *noticeReply `json:"reply,omitempty"`
}

// noticeReply is where a reply written on a comment's notification goes.
type noticeReply struct {
	Path     string `json:"path"`
	ParentID string `json:"parentId"`
}

type phoneNotices struct {
	Notices     []phoneNotice `json:"notices"`
	UnreadCount int           `json:"unreadCount"`
	Through     int64         `json:"through"`
}

// noticeWorkspacesPerAsk is how many workspaces the server takes an ask.
const noticeWorkspacesPerAsk = 64

var errNoticeIdentity = errors.New("the server didn't show the identity the app remembers")

// errSignedOut is a server's answer that the sign-in asked with is over: it
// expired, was signed out on another device or ended from the sessions list,
// or its account was closed. A phone's background refresh ends what the app
// holds for that sign-in by it, as the window does once it hears the same
// answer (web/src/lib/signedOutResponse.ts).
var errSignedOut = errors.New("the server no longer takes the login")

// signedOutCodes are the codes of a 401 that says the sign-in is over, the
// ones a window takes so: a 401 without one — a proxy's in front of the
// server, say — says nothing of the sign-in.
var signedOutCodes = map[string]bool{"LEAFEN_UNAUTHORIZED": true, "LEAFEN_AUTH_SESSION_INVALID": true}

// fetchNotices asks the watched server for what came after the watch, oldest
// first, with the unread count and where to ask after next; errSignedOut when
// the server no longer takes the sign-in.
func fetchNotices(ctx context.Context, watch noticeWatch, token string) (phoneNotices, error) {
	profile, err := profileOrigin(watch.Profile)
	if err != nil || token == "" || len(watch.Workspaces) == 0 && !watch.Services {
		return phoneNotices{}, errors.New("nothing to ask")
	}
	answer := phoneNotices{Notices: []phoneNotice{}}
	for start := 0; start == 0 || start < len(watch.Workspaces); start += noticeWorkspacesPerAsk {
		query := url.Values{"workspaceId": watch.Workspaces[start:min(start+noticeWorkspacesPerAsk, len(watch.Workspaces))]}
		if start == 0 && watch.Services {
			query.Set("services", "1")
		}
		if watch.Through > 0 {
			query.Set("after", strconv.FormatInt(watch.Through, 10))
		}
		if watch.Computer != "" {
			query.Set("computer", watch.Computer)
		}
		part := phoneNotices{}
		if err := askNotices(ctx, profile, watch.Identity, token, "/api/leafen/v1/account/desktop-notices?"+query.Encode(), &part); err != nil {
			return phoneNotices{}, err
		}
		answer.Notices = append(answer.Notices, part.Notices...)
		answer.UnreadCount += part.UnreadCount
		if start == 0 || part.Through < answer.Through {
			answer.Through = part.Through
		}
	}
	sort.SliceStable(answer.Notices, func(i, j int) bool { return answer.Notices[i].OccurredAt < answer.Notices[j].OccurredAt })
	for index := range answer.Notices {
		notice := &answer.Notices[index]
		notice.Link = "leafen://open?url=" + url.QueryEscape(profile+notice.URL)
	}
	return answer, nil
}

func askNotices(ctx context.Context, profile, identity, token, path string, into *phoneNotices) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, profile+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := askServer(profile, identity, request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized && signedOutAnswer(response.Body) {
		return errSignedOut
	}
	if response.StatusCode != http.StatusOK {
		return errors.New("the server answered " + response.Status)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(into)
}

// signedOutAnswer says whether a 401's body ({"error": {"code": …}}) names
// one of signedOutCodes.
func signedOutAnswer(body io.Reader) bool {
	refusal := struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}{}
	return json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&refusal) == nil && signedOutCodes[refusal.Error.Code]
}

// askServer sends the request to the server, over a connection showing the
// identity remembered there when there is one.
func askServer(profile, identity string, request *http.Request) (*http.Response, error) {
	if identity == "" {
		return (&http.Client{Timeout: 20 * time.Second}).Do(request)
	}
	return askVouched(profile, identity, request)
}

// askVouched sends the request over a connection whose certificate the
// remembered identity signed.
func askVouched(profile, identity string, request *http.Request) (*http.Response, error) {
	conn, reader, shown, err := vouchedConnection(profile, true)
	if err != nil {
		return nil, err
	}
	if shown != identity {
		conn.Close()
		return nil, errNoticeIdentity
	}
	request.Close = true
	if err := request.Write(conn); err != nil {
		conn.Close()
		return nil, err
	}
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		conn.Close()
		return nil, err
	}
	response.Body = closingBody{response.Body, conn}
	return response, nil
}

// closingBody closes the connection with the body.
type closingBody struct {
	io.ReadCloser
	conn io.Closer
}

func (body closingBody) Close() error {
	err := body.ReadCloser.Close()
	body.conn.Close()
	return err
}
