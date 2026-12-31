package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
)

// Another server may come to answer at a server's address for a while — a new
// install started at the port, an empty volume mounted by mistake — and it
// takes no sign-in of the one before it. Its refusal says nothing of the
// sign-in, so to what the app asks on its own it is as if nothing answered: the
// sign-in stays, and goes nowhere till its own server answers there again,
// asked without it first. The windows judge the same
// (shared-web/src/serverHere.ts), by the mark each server puts on its answers
// and in the sign-ins it gives (internal/app/server_mark.go).

// errAnotherServer is what an ask with a sign-in comes to where another server
// than the one that gave it is at the address.
var errAnotherServer = errors.New("another server answers at the address")

const (
	serverMarkHeader = "X-Leafen-Server"
	serverHealthPath = "/api/leafen/v1/health"
)

// anothersPlaces are the addresses another server was last found at.
var anothersPlaces = struct {
	sync.Mutex
	at map[string]bool
}{at: map[string]bool{}}

func anothersPlace(origin string) bool {
	anothersPlaces.Lock()
	defer anothersPlaces.Unlock()
	return anothersPlaces.at[origin]
}

func noteServerAt(origin string, another bool) {
	anothersPlaces.Lock()
	defer anothersPlaces.Unlock()
	if another {
		anothersPlaces.at[origin] = true
	} else {
		delete(anothersPlaces.at, origin)
	}
}

// askItsServer sends a request by send, one with a sign-in to that sign-in's
// own server alone, and gives that server's answer alone.
func askItsServer(request *http.Request, send func(*http.Request) (*http.Response, error)) (*http.Response, error) {
	own := tokenServer(strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer "))
	if own == "" {
		return send(request)
	}
	origin, err := profileOrigin(request.URL.Scheme + "://" + request.URL.Host)
	if err != nil {
		return send(request)
	}
	if anothersPlace(origin) {
		here, answers := serverThere(request, origin, send)
		if !answers || here != "" && here != own {
			return nil, errAnotherServer
		}
		noteServerAt(origin, false)
	}
	response, err := send(request)
	if err != nil {
		return nil, err
	}
	// One the server at the address sent on to another address is judged where it is read (sentOnTo).
	if sentOnTo(response, origin) != "" {
		return response, nil
	}
	here := response.Header.Get(serverMarkHeader)
	if here == "" && response.StatusCode == http.StatusUnauthorized {
		// Its name left out on the way: asked, as the answer would end the sign-in.
		here, _ = serverThere(request, origin, send)
	}
	if here == "" || here == own {
		return response, nil
	}
	_ = response.Body.Close()
	noteServerAt(origin, true)
	return nil, errAnotherServer
}

// serverThere is the mark of the server that answers at the address a request
// goes to, asked with no sign-in, "" for one that names none; answers says
// whether a Leafen answers there at all.
func serverThere(asked *http.Request, origin string, send func(*http.Request) (*http.Response, error)) (mark string, answers bool) {
	request, err := http.NewRequestWithContext(asked.Context(), http.MethodGet, origin+serverHealthPath, nil)
	if err != nil {
		return "", false
	}
	response, err := send(request)
	if err != nil {
		return "", false
	}
	defer response.Body.Close()
	said := struct {
		Server    string `json:"server"`
		DataEpoch string `json:"dataEpoch"`
	}{}
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&said) != nil || said.DataEpoch == "" {
		return "", false
	}
	return said.Server, true
}

// tokenServer is the mark of the server that gave a sign-in's token, "" for
// one from before marks.
func tokenServer(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	claims, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	said := struct {
		Server string `json:"server"`
	}{}
	if json.Unmarshal(claims, &said) != nil {
		return ""
	}
	return said.Server
}
