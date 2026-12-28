package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/signinreturn"
)

// A login under way (oauth.go): the registration it goes by, the road its
// answer comes by, and what is kept of it until then.
//
// A registration an app carries is one for every server, so it can name no
// server's address: its service sends people back to their own computer alone
// (RFC 8252 7.3), and the answer goes one of three roads —
//
//   - the Leafen app on that computer takes it and gives it to the window the
//     login was begun in (roadApp);
//   - the server takes it at its own address, where that computer is the
//     server's own and the browser has it open there (roadHere, as a login by
//     the administrator's registration);
//   - nothing takes it, and its person gives the window the address their
//     browser stopped at (roadPaste).
//
// By the first and the last the window itself brings the answer to the server
// (oauth_answer.go), with what it alone was given as it began: a login is
// answered from the window it was begun in, by who began it, and no other
// address, page or person has a place to put an answer.

const (
	roadHere  = ""
	roadApp   = "app"
	roadPaste = "paste"
)

// startAsked is what the page says as it begins a login: the tab it opened for
// it, and whether the Leafen app it is in takes the answer.
type startAsked struct {
	Tab string `json:"tab"`
	App bool   `json:"app"`
	// Paste has a login the server could take the answer of go by the address
	// its person gives, where the other way didn't come to an end.
	Paste bool `json:"paste"`
	// InApp says the page is in the Leafen app, which opens a login in the
	// browser of the computer or the phone and stays where it is.
	InApp bool `json:"inApp"`
}

// loginBegun is a login as it begins.
type loginBegun struct {
	app      *installed
	provider outbound.Provider
	client   outbound.Client
	userID   string
	road     string
	// redirect is where the service sends people back, "" until the Leafen app
	// says where it listens; from is the server's address it was begun at, for
	// one that comes back by another name of the computer.
	redirect, from string
	// ticket is what the window that began it holds, and begin what the Leafen
	// app opens it by: neither is kept but as its hash.
	ticket, begin string
	inApp         bool
}

// registration is the one a login goes by now: the administrator's, or else
// the one the app carries.
func (service *Service) registration(ctx context.Context, app *installed, provider outbound.Provider) (outbound.Client, error) {
	secrets, err := service.secretValues(ctx, app.manifest.ID)
	if err != nil {
		return outbound.Client{}, err
	}
	idName, _ := outbound.ClientNames(provider.Key)
	if id := secrets[idName]; id != "" {
		return outbound.Client{ID: id, TokenURL: provider.TokenURL}, nil
	}
	if provider.Client != nil {
		return provider.CarriedClient(), nil
	}
	return outbound.Client{}, errOAuthNotReady
}

// carriedLogin is a login of an app's that goes by the registration it carries
// now, and the host its person logs in at.
type carriedLogin struct {
	Key     string `json:"key"`
	Service string `json:"service"`
}

// carriedLogins are those of an app, as its page is told them before one is
// pressed for: a browser lets a page open a tab only as it is.
func (service *Service) carriedLogins(ctx context.Context, app *installed) []carriedLogin {
	logins := []carriedLogin{}
	for _, provider := range partOf(app.manifest.Network).OAuth {
		client, err := service.registration(ctx, app, provider)
		if at, wrong := url.Parse(provider.AuthorizeURL); err == nil && wrong == nil && client.Carried {
			logins = append(logins, carriedLogin{Key: provider.Key, Service: at.Hostname()})
		}
	}
	return logins
}

// loginsKept are the logins of an app's Leafen alone asks (outbound.Logins).
func (manifest Manifest) loginsKept() *outbound.Logins {
	kept := &outbound.Logins{}
	for _, provider := range partOf(manifest.Network).OAuth {
		if provider.Client != nil {
			kept.TokenURLs = append(kept.TokenURLs, provider.TokenURL)
		}
	}
	return kept
}

// carriedPath is where a login by a carried registration comes back, on
// whichever port: one path for each service, so its registration names it
// once, and one service's answer never passes for another's (RFC 8252 8.10).
func carriedPath(provider outbound.Provider) string {
	login, err := url.Parse(provider.AuthorizeURL)
	if err != nil {
		return oauthCallbackPath
	}
	return signinreturn.AppLoginPath(login.Hostname())
}

// carriedRoad gives a login by a carried registration the road its answer
// comes by, as the page and the address it is open at allow.
func (service *Service) carriedRoad(request *http.Request, begun *loginBegun, asked startAsked) {
	host, path := begun.provider.Client.LoopbackHost(), carriedPath(begun.provider)
	begun.provider, begun.redirect = begun.provider.Asking(), ""
	here, port := service.ownComputer(request)
	switch {
	case asked.App:
		begun.road, begun.begin = roadApp, randomToken()
	case here != "" && !asked.Paste:
		begun.redirect, begun.from = "http://"+net.JoinHostPort(host, port)+path, here
		return
	default:
		begun.road, begun.redirect = roadPaste, "http://"+net.JoinHostPort(host, unusedPort())+path
	}
	begun.ticket = randomToken()
}

// ownComputer is the server's address and port as a page open on the server's
// own computer has them, "" for one elsewhere: the browser itself says where
// its page is, at one of the server's own addresses.
func (service *Service) ownComputer(request *http.Request) (origin, port string) {
	if service.checks.FrameOrigins == nil {
		return "", ""
	}
	said, err := url.Parse(request.Header.Get("Origin"))
	if err != nil || said.Scheme != "http" || said.Port() == "" || said.Hostname() != outbound.LoopbackIP && said.Hostname() != outbound.LoopbackName {
		return "", ""
	}
	// dropped read: an address that can't be read is taken for one elsewhere, whose answer is given by hand
	own, _ := service.checks.FrameOrigins(request)
	for _, each := range own {
		if strings.EqualFold(each, said.Scheme+"://"+said.Host) {
			return each, said.Port()
		}
	}
	return "", ""
}

// unusedPort is a port nothing is thought to answer at: the browser stops
// there, with the answer in its address.
func unusedPort() string {
	const first, last = 49152, 65535
	at, err := rand.Int(rand.Reader, big.NewInt(last-first+1))
	if err != nil {
		return strconv.Itoa(first)
	}
	return strconv.FormatInt(first+at.Int64(), 10)
}

func randomToken() string {
	data := make([]byte, 32)
	_, _ = rand.Read(data) // It never fails: the program ends where it would.
	return base64.RawURLEncoding.EncodeToString(data)
}

// tokenHash is how what a window or the Leafen app holds is kept, "" for none.
func tokenHash(token string) string {
	if token == "" {
		return ""
	}
	digest := sha256.Sum256([]byte("leafen-app-login\x00" + token))
	return hex.EncodeToString(digest[:])
}

// keepBegun keeps a login under way and answers its state and verifier,
// letting go of those over. Its state is kept but as its hash, except where
// its address is still to be made.
func (service *Service) keepBegun(ctx context.Context, begun *loginBegun) (loginSecret, error) {
	made := loginSecret{From: begun.from, InApp: begun.inApp}
	made.State, made.Verifier = outbound.NewState()
	kept := made
	if begun.road != roadApp {
		kept.State = ""
	}
	plain, err := json.Marshal(kept)
	if err != nil {
		return made, err
	}
	sealed, err := service.checks.Seal(string(plain))
	if err != nil {
		return made, err
	}
	client, err := json.Marshal(begun.client)
	if err != nil {
		return made, err
	}
	now := time.Now()
	if _, err := service.db.ExecContext(ctx, `DELETE FROM oauth_states WHERE expires_at < ?`, now.UTC().Format(time.RFC3339)); err != nil {
		return made, err
	}
	_, err = service.db.ExecContext(ctx, `INSERT INTO oauth_states (state_hash, app_id, provider, user_id, verifier, redirect, expires_at, road, ticket, begin, client)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, outbound.StateHash(made.State), begun.app.manifest.ID, begun.provider.Named(), begun.userID, sealed, begun.redirect,
		loginLife(now), begun.road, tokenHash(begun.ticket), tokenHash(begun.begin), string(client))
	return made, err
}

// loginTold is a login begun, as the window it was begun in is told it where
// that window brings its answer: by what it is answered (Login), and where its
// person logs in (AuthorizeURL), or what the Leafen app opens and waits for.
type loginTold struct {
	Road  string `json:"road"`
	Login string `json:"login"`
	// AuthorizeURL is the service's page, and Stops where the browser stops after.
	AuthorizeURL string `json:"authorizeUrl,omitempty"`
	Stops        string `json:"stops,omitempty"`
	// Start is the address at this server the Leafen app opens, Path and Host
	// where it is to listen, and Expects the hash of the state that comes back.
	Start   string `json:"start,omitempty"`
	Path    string `json:"path,omitempty"`
	Host    string `json:"host,omitempty"`
	Expects string `json:"expects,omitempty"`
}

func (begun *loginBegun) told(made loginSecret, address string) loginTold {
	told := loginTold{Road: begun.road, Login: begun.ticket}
	if begun.road == roadPaste {
		told.AuthorizeURL, told.Stops = address, begun.redirect
		return told
	}
	told.Start, told.Path, told.Host = signinreturn.AppLoginStart(begun.begin), carriedPath(begun.provider), begun.provider.Client.LoopbackHost()
	told.Expects = signinreturn.AppLoginExpects(made.State)
	return told
}

// waitingLogin is a login under way as it is kept.
type waitingLogin struct {
	stateHash, appID, key, userID, sealed, redirect, road string
	client                                                outbound.Client
	// app, from and inApp are known once it is connected: the last two as loginSecret has them.
	app   *installed
	from  string
	inApp bool
}

const waitingColumns = `state_hash, app_id, provider, user_id, verifier, redirect, road, client`

func scanWaiting(row *sql.Row) (waitingLogin, error) {
	one, client := waitingLogin{}, ""
	if err := row.Scan(&one.stateHash, &one.appID, &one.key, &one.userID, &one.sealed, &one.redirect, &one.road, &client); err != nil {
		return one, err
	}
	if client != "" {
		return one, json.Unmarshal([]byte(client), &one.client)
	}
	return one, nil
}
