// Package slackline talks to Slack as an app of a workspace's own: its Web
// API with the app's bot token, and what happens there over a connection the
// app opens (Socket Mode), so nothing of Slack's needs to reach this server.
package slackline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/netproxy"
)

// Slack is its Web API's address.
const Slack = "https://slack.com/api/"

// Client calls one workspace's Web API as its app.
type Client struct {
	// Base is the API's address, Slack's own but in a test.
	Base  string
	Token string
	HTTP  *http.Client
	// Lost, where there is one, is told of each connection of Listen's that
	// couldn't be made, or broke off.
	Lost func(error)
}

// New is a client for an app's token.
func New(token string) *Client {
	return &Client{Base: Slack, Token: token, HTTP: &http.Client{Transport: &http.Transport{Proxy: netproxy.ForRequest, MaxIdleConnsPerHost: 4, IdleConnTimeout: time.Minute, ForceAttemptHTTP2: true}}}
}

// Refusal is an error Slack's API answers.
type Refusal struct{ Method, Code string }

func (err *Refusal) Error() string { return "slack: " + err.Method + ": " + err.Code }

// Refused says whether an error is one of Slack's refusals by a code.
func Refused(err error, codes ...string) bool {
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		return false
	}
	for _, code := range codes {
		if refusal.Code == code {
			return true
		}
	}
	return len(codes) == 0
}

// mostAnswer is the most an answer may carry.
const mostAnswer = 32 << 20

// Call calls a method, waiting as long as Slack asks when it is called too
// often.
func (client *Client) Call(ctx context.Context, method string, args map[string]any, answer any) error {
	form := url.Values{}
	for name, value := range args {
		switch value := value.(type) {
		case nil:
		case string:
			form.Set(name, value)
		case bool:
			form.Set(name, strconv.FormatBool(value))
		case int:
			form.Set(name, strconv.Itoa(value))
		default:
			encoded, err := json.Marshal(value)
			if err != nil {
				return err
			}
			form.Set(name, string(encoded))
		}
	}
	for tries := 0; ; tries++ {
		code, header, body, err := client.ask(ctx, method, form.Encode())
		if err != nil {
			return err
		}
		if code == http.StatusTooManyRequests && tries < 5 {
			wait, _ := strconv.Atoi(header.Get("Retry-After"))
			if err := sleep(ctx, time.Duration(min(max(wait, 1), 120))*time.Second); err != nil {
				return err
			}
			continue
		}
		if code != http.StatusOK {
			return fmt.Errorf("slack: %s: HTTP %d", method, code)
		}
		said := struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}{}
		if err := json.Unmarshal(body, &said); err != nil {
			return fmt.Errorf("slack: %s: %w", method, err)
		}
		if !said.OK {
			return &Refusal{Method: method, Code: said.Error}
		}
		if answer == nil {
			return nil
		}
		return json.Unmarshal(body, answer)
	}
}

// callWait is how long one call may take.
const callWait = 30 * time.Second

func (client *Client) ask(ctx context.Context, method, form string) (int, http.Header, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, callWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.Base+method, strings.NewReader(form))
	if err != nil {
		return 0, nil, nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Authorization", "Bearer "+client.Token)
	response, err := client.HTTP.Do(request)
	if err != nil {
		return 0, nil, nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, mostAnswer))
	return response.StatusCode, response.Header, body, err
}

func sleep(ctx context.Context, wait time.Duration) error {
	select {
	case <-time.After(wait):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Download reads a file of Slack's with the app's token; its bytes are read
// by into before the connection closes.
func (client *Client) Download(ctx context.Context, address string, into func(io.Reader) error) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+client.Token)
	response, err := client.HTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	// Slack answers a token it won't take with its sign-in page.
	if response.StatusCode != http.StatusOK || strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") && !strings.HasSuffix(address, ".html") {
		return fmt.Errorf("slack: a file: HTTP %d", response.StatusCode)
	}
	return into(response.Body)
}

// Upload puts a file's bytes at an address the API gave for them.
func (client *Client) Upload(ctx context.Context, address string, body io.Reader, size int64) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, body)
	if err != nil {
		return err
	}
	request.ContentLength = size
	request.Header.Set("Content-Type", "application/octet-stream")
	response, err := client.HTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("slack: an upload: HTTP %d", response.StatusCode)
	}
	return nil
}

// Listen hears what happens over Socket Mode until ctx ends, opening the
// connection again as it closes. up is told as each connection stands, so
// what was missed meanwhile can be read; hear is told each event in turn.
// It ends by itself only when Slack refuses the app's token.
func Listen(ctx context.Context, app *Client, up func(), hear func(event json.RawMessage)) error {
	wait := time.Second
	for {
		stood := time.Now()
		err := listen(ctx, app, up, hear)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if Refused(err, "invalid_auth", "not_authed", "account_inactive", "token_revoked", "not_allowed_token_type", "missing_scope") {
			return err
		}
		if err != nil && app.Lost != nil {
			app.Lost(err)
		}
		if time.Since(stood) > time.Minute {
			wait = time.Second
		}
		if err := sleep(ctx, wait); err != nil {
			return err
		}
		wait = min(2*wait, time.Minute)
	}
}

func listen(ctx context.Context, app *Client, up func(), hear func(json.RawMessage)) error {
	opened := struct {
		URL string `json:"url"`
	}{}
	if err := app.Call(ctx, "apps.connections.open", nil, &opened); err != nil {
		return err
	}
	dialer := websocket.Dialer{Proxy: netproxy.ForRequest, HandshakeTimeout: 20 * time.Second}
	line, _, err := dialer.DialContext(ctx, opened.URL, nil)
	if err != nil {
		return err
	}
	defer line.Close()
	stop := context.AfterFunc(ctx, func() { _ = line.Close() })
	defer stop()
	// Slack pings often; a line quiet for this long is dead.
	const quiet = 90 * time.Second
	line.SetPingHandler(func(said string) error {
		_ = line.SetReadDeadline(time.Now().Add(quiet))
		return line.WriteControl(websocket.PongMessage, []byte(said), time.Now().Add(10*time.Second))
	})
	for {
		_ = line.SetReadDeadline(time.Now().Add(quiet))
		_, raw, err := line.ReadMessage()
		if err != nil {
			return err
		}
		told := struct {
			Type     string `json:"type"`
			Envelope string `json:"envelope_id"`
			Payload  struct {
				Event json.RawMessage `json:"event"`
			} `json:"payload"`
		}{}
		if json.Unmarshal(raw, &told) != nil {
			continue
		}
		switch told.Type {
		case "hello":
			up()
		case "disconnect":
			return nil
		}
		if told.Envelope != "" {
			if err := line.WriteJSON(map[string]string{"envelope_id": told.Envelope}); err != nil {
				return err
			}
		}
		if told.Type == "events_api" && len(told.Payload.Event) > 0 {
			hear(told.Payload.Event)
		}
	}
}
