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
	Profile string `json:"profile"`
	// Address is where a phone's window last knew that server at, "" at its
	// profile's: the address it was added at, which the server may have left
	// since (asks). A desktop's profile here is where it is reached already.
	Address    string   `json:"address,omitempty"`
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
	// Wait is how long the server may hold an ask with nothing to say, a
	// desktop's: with no notices and the count it has (Unread).
	Wait   time.Duration `json:"-"`
	Unread int           `json:"-"`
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
	// Held says the server holds such an ask (Wait); an earlier one answers at once.
	Held bool `json:"held"`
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
	if _, err := profileOrigin(watch.Profile); err != nil || token == "" || len(watch.Workspaces) == 0 && !watch.Services {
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
		// Asked in parts, none is held: what changed may be in another's.
		if watch.Wait > 0 && len(watch.Workspaces) <= noticeWorkspacesPerAsk {
			query.Set("wait", strconv.Itoa(int(watch.Wait.Seconds())))
			if watch.Through > 0 {
				query.Set("unread", strconv.Itoa(watch.Unread))
			}
		}
		part := phoneNotices{}
		if err := askNotices(ctx, &watch, token, "/api/leafen/v1/account/desktop-notices?"+query.Encode(), &part); err != nil {
			return phoneNotices{}, err
		}
		answer.Notices = append(answer.Notices, part.Notices...)
		answer.UnreadCount += part.UnreadCount
		answer.Held = part.Held
		if start == 0 || part.Through < answer.Through {
			answer.Through = part.Through
		}
	}
	sort.SliceStable(answer.Notices, func(i, j int) bool { return answer.Notices[i].OccurredAt < answer.Notices[j].OccurredAt })
	for index := range answer.Notices {
		notice := &answer.Notices[index]
		notice.Link = "leafen://open?url=" + url.QueryEscape(watch.origin()+notice.URL)
	}
	return answer, nil
}

func askNotices(ctx context.Context, watch *noticeWatch, token, path string, into *phoneNotices) error {
	response, err := watch.asks(ctx, http.MethodGet, path, token, nil)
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

// serverAnswersWithin is the longest a server is given to answer.
const serverAnswersWithin = 20 * time.Second

// askServer sends the request to the server, over a connection showing the
// identity remembered there when there is one. One with a sign-in goes to that
// address alone: sent on to another it would go without the sign-in, what it
// carries with it, to whoever is there (sentOnTo). Nor does it go to another
// server that is at the address for now (server_here.go).
func askServer(profile, identity string, request *http.Request) (*http.Response, error) {
	return askServerWithin(profile, identity, request, serverAnswersWithin)
}

// askServerWithin is askServer for an answer the server may hold.
func askServerWithin(profile, identity string, request *http.Request, within time.Duration) (*http.Response, error) {
	return askItsServer(request, func(request *http.Request) (*http.Response, error) {
		return askWhoever(profile, identity, request, within)
	})
}

// askWhoever sends the request to whichever server answers at the address.
func askWhoever(profile, identity string, request *http.Request, within time.Duration) (*http.Response, error) {
	if identity == "" {
		client := &http.Client{Timeout: within}
		if request.Header.Get("Authorization") != "" {
			client.CheckRedirect = func(next *http.Request, _ []*http.Request) error {
				if next.URL.Scheme != request.URL.Scheme || next.URL.Host != request.URL.Host {
					return http.ErrUseLastResponse
				}
				return nil
			}
		}
		return client.Do(request)
	}
	return askVouched(profile, identity, request, within)
}

// askVouched sends the request over a connection whose certificate the
// remembered identity signed.
func askVouched(profile, identity string, request *http.Request, within time.Duration) (*http.Response, error) {
	conn, reader, shown, err := vouchedConnection(profile, true)
	if err != nil {
		return nil, err
	}
	if shown != identity {
		conn.Close()
		return nil, errNoticeIdentity
	}
	_ = conn.SetDeadline(time.Now().Add(within))
	// The connection is this ask's alone, and goes with it.
	context.AfterFunc(request.Context(), func() { conn.Close() })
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
