//go:build wasip1

package main

import (
	"encoding/base64"
	"strconv"
)

// What is outside the server, as host.go has the rest of the SDK: calls by the
// relay, and sockets.

//go:wasmimport extism:host/user leafen_relay
func leafenRelay(offset uint64) uint64

//go:wasmimport extism:host/user leafen_addresses
func leafenAddresses(offset uint64) uint64

//go:wasmimport extism:host/user leafen_hook
func leafenHook(offset uint64) uint64

//go:wasmimport extism:host/user leafen_socket_open
func leafenSocketOpen(offset uint64) uint64

//go:wasmimport extism:host/user leafen_socket_write
func leafenSocketWrite(offset uint64) uint64

//go:wasmimport extism:host/user leafen_socket_read
func leafenSocketRead(offset uint64) uint64

//go:wasmimport extism:host/user leafen_socket_close
func leafenSocketClose(offset uint64) uint64

// relayed is what an outside address answered through Leafen.
type relayed struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	BodyBase64 bool              `json:"bodyBase64"`
	// URL is the address that answered: the one asked, or the last the call was
	// redirected to. A secret stays with the host it was meant for, so an answer
	// of 401 at another host is asked for there again, by an entry of its own.
	// An older Leafen gives none.
	URL string `json:"url"`
	// TookMS is how long the call took, its redirects with it, in milliseconds,
	// and CertificateUntil when the certificate of the address that answered
	// runs out ("2027-03-01T09:00:00Z"), "" for one of http. A Leafen before
	// 1.0.0 gives neither.
	TookMS           int64  `json:"tookMs"`
	CertificateUntil string `json:"certificateUntil"`
	// Secure is false for an answer read of the web by http, or redirected by
	// it ("webHttp": true): it could be seen or changed on its way. Nil for any other.
	Secure *bool `json:"secure"`
	// Port is what a look at a port alone answers (relayAsk.Port): "open",
	// "refused" or "timeout".
	Port string `json:"port"`
}

// relay calls an outside address under one the manifest lists in
// network.relay, through Leafen. A header may name {{secret:NAME}}, a secret
// the entry carries, which Leafen fills and masks where it comes back.
func relay(method, address string, headers map[string]string, body string) (relayed, error) {
	answer := relayed{}
	err := ask(leafenRelay, map[string]any{"method": method, "url": address, "headers": headers, "body": body}, &answer)
	return answer, err
}

// relayAsk is one of several calls relayAll makes at once: as relay's, with
// Method "GET" where none is given. With "minLeafen": "1.0.0",
// TimeoutSeconds, 1 to 30, gives a call up sooner than after the 30 seconds it
// may take, and Stays answers a redirect as it is — its status, and where it
// leads in the header "location" — rather than what is there.
type relayAsk struct {
	Method         string
	URL            string
	Headers        map[string]string
	Body           string
	TimeoutSeconds int
	Stays          bool
	// Port only looks whether an address of a list takes connections
	// (listedAt), and sends nothing: no Method, Headers or Body goes with it.
	Port bool
	// People are those whose email addresses Leafen writes into Body, by their
	// IDs, where it has emailOf(id): the app never sees them. The address is one
	// of network.emails, the run is for a person, and one of them that person
	// doesn't find here has nothing sent (not_found). A redirect isn't followed.
	// With "minLeafen": "1.0.2".
	People []string
}

// emailOf stands in a call's Body for the email address of someone in its
// People, which Leafen writes there as the call leaves:
//
//	relayOne(relayAsk{Method: "POST", URL: events, Headers: headers, People: []string{id},
//		Body: `{"attendees": [{"email": "` + emailOf(id) + `"}]}`})
func emailOf(id string) string { return "{{person:" + id + ".email}}" }

// asked is a call as Leafen takes it, naming what is new in 1.0.0 only where
// it is used: an older Leafen takes no field it doesn't know.
func (call relayAsk) asked() map[string]any {
	if call.Method == "" {
		call.Method = "GET"
	}
	asked := map[string]any{"method": call.Method, "url": call.URL, "headers": call.Headers, "body": call.Body}
	if call.Port {
		asked = map[string]any{"url": call.URL, "port": true}
	}
	if call.TimeoutSeconds != 0 {
		asked["timeoutSeconds"] = call.TimeoutSeconds
	}
	if call.Stays {
		asked["redirects"] = false
	}
	if len(call.People) > 0 {
		asked["people"] = call.People
	}
	return asked
}

// listed is an address in a list the server's administrator keeps for the app
// (settings, type "addresses"): its number, which stays its own, what the
// administrator calls it, where it is, and what the app may do there ("read",
// "send", "port").
type listed struct {
	Number  int      `json:"number"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Allow   []string `json:"allow"`
}

// listedIn are the addresses of a list, by its key in the manifest. Needs
// "minLeafen": "1.0.0".
func listedIn(list string) ([]listed, error) {
	answer := struct {
		Addresses []listed `json:"addresses"`
	}{}
	err := ask(leafenAddresses, map[string]any{"setting": list}, &answer)
	return answer.Addresses, err
}

// listedAt is where a call goes to reach an address of a list, by its number:
// relay("GET", listedAt("targets", 3)+"/status", nil, ""). An app reaches one
// by its number alone, whatever address it reads there.
func listedAt(list string, number int) string {
	return "{{setting:" + list + "#" + strconv.Itoa(number) + "}}"
}

// hooked is what a webhook answered: its status alone, and for how long it asks to be left alone.
type hooked struct {
	Status            int `json:"status"`
	RetryAfterSeconds int `json:"retryAfterSeconds"`
}

// sendHook sends message, as JSON, to a webhook a person gave the app
// (network.hooks), by the id its screen heard (askHook): in the form the other
// service takes, {"text": "…"} for many chats. A webhook that is gone is refused
// with the reason gone, for someone to add again, and one to be left alone for now
// with too_many and when to try next.
func sendHook(id string, message any) (hooked, error) {
	answer := hooked{}
	err := ask(leafenHook, map[string]any{"hook": id, "json": message}, &answer)
	return answer, err
}

// relayOne is relay with all a relayAsk holds.
func relayOne(call relayAsk) (relayed, error) {
	answer := relayed{}
	err := ask(leafenRelay, call.asked(), &answer)
	return answer, err
}

// relayAll calls up to 20 addresses side by side. Each has its answer or its
// own refusal in its place: one that is refused or fails keeps none of the
// others back. In an app whose manifest says "web", they may be any public
// https address, to read (GET and HEAD, with no body).
//
//	answers, refusals, err := relayAll(relayAsk{URL: feed}, relayAsk{URL: other})
func relayAll(asks ...relayAsk) ([]relayed, []*hostRefusal, error) {
	calls := []map[string]any{}
	for _, call := range asks {
		calls = append(calls, call.asked())
	}
	came := struct {
		All []struct {
			relayed
			Error      string `json:"error"`
			Reason     string `json:"reason"`
			RetryAfter int    `json:"retryAfter"`
			Cause      string `json:"cause"`
		} `json:"all"`
	}{}
	if err := ask(leafenRelay, map[string]any{"all": calls}, &came); err != nil {
		return nil, nil, err
	}
	answers, refusals := make([]relayed, len(came.All)), make([]*hostRefusal, len(came.All))
	for index, each := range came.All {
		answers[index] = each.relayed
		if each.Error != "" {
			refusals[index] = &hostRefusal{Message: each.Error, Reason: each.Reason, RetryAfter: each.RetryAfter, Statement: -1, Cause: each.Cause, URL: each.URL}
		}
	}
	return answers, refusals, nil
}

// relayToFile keeps what an address answers as a file of the app's, in a
// folder of its place ("" for its top), up to 50 MB: it never passes through
// the worker. Only an answer that went well (2xx) is kept; any other comes back
// as relay's, with no file. The run may last a minute for it.
func relayToFile(call relayAsk, name, in string) (relayed, driveFile, error) {
	to := map[string]any{"name": name}
	if in != "" {
		to["parents"] = []string{in}
	}
	return relayCarrying(call, map[string]any{"saveTo": to})
}

// relayFile sends one of the app's files as a call's body, up to 50 MB.
func relayFile(call relayAsk, id string) (relayed, error) {
	answer, _, err := relayCarrying(call, map[string]any{"bodyFile": id})
	return answer, err
}

func relayCarrying(call relayAsk, carried map[string]any) (relayed, driveFile, error) {
	asked := call.asked()
	for name, value := range carried {
		asked[name] = value
	}
	answer := struct {
		relayed
		File struct {
			ID   string `json:"file"`
			Name string `json:"name"`
			Type string `json:"type"`
			Size int64  `json:"size"`
		} `json:"file"`
	}{}
	err := ask(leafenRelay, asked, &answer)
	kept := driveFile{ID: answer.File.ID, Name: answer.File.Name, Type: answer.File.Type, Size: strconv.FormatInt(answer.File.Size, 10)}
	return answer.relayed, kept, err
}

// socketLogin opens a mail server's socket that Leafen has logged in: the
// manifest's entry says how (login: "imap" or "smtp"), and credential names
// the account, one of the entry's. What the server says after the login is
// the first there is to read; the password is never the app's. A refusal's
// Reason is "login_refused" where the server turned the account away, and
// "not_set" where no one has given it yet.
func socketLogin(host string, port int, tls bool, credential string) (int, error) {
	socket, _, err := socketLoginAs(host, port, tls, credential)
	return socket, err
}

// socketLoginAs is socketLogin that also says whom Leafen logged in as, for a
// mail's MAIL FROM: the user of an account of the app's own (owner "app"), ""
// for a person's, or where the manifest marks the user secret.
func socketLoginAs(host string, port int, tls bool, credential string) (socket int, user string, err error) {
	answer := struct {
		Socket int    `json:"socket"`
		User   string `json:"user"`
	}{}
	err = ask(leafenSocketOpen, map[string]any{"host": host, "port": port, "tls": tls, "login": credential}, &answer)
	return answer.Socket, answer.User, err
}

// socketOpen opens a TCP or TLS address the manifest lists in
// network.sockets, through Leafen; host may be {{setting:KEY}}, the address
// the administrator sets.
func socketOpen(host string, port int, tls bool) (int, error) {
	answer := struct {
		Socket int `json:"socket"`
	}{}
	err := ask(leafenSocketOpen, map[string]any{"host": host, "port": port, "tls": tls}, &answer)
	return answer.Socket, err
}

// socketWrite sends bytes; {{credential:KEY.FIELD}} in them is the person's
// credential, which Leafen fills where the socket's entry names it.
func socketWrite(socket int, data []byte) error {
	return ask(leafenSocketWrite, map[string]any{"socket": socket, "data": base64.StdEncoding.EncodeToString(data)}, &struct{}{})
}

// socketRead waits up to waitMs for at most max bytes; closed says the
// other end closed it. A secret Leafen filled comes back as asterisks.
func socketRead(socket, max, waitMs int) ([]byte, bool, error) {
	answer := struct {
		Data   string `json:"data"`
		Closed bool   `json:"closed"`
	}{}
	if err := ask(leafenSocketRead, map[string]any{"socket": socket, "max": max, "waitMs": waitMs}, &answer); err != nil {
		return nil, false, err
	}
	data, err := base64.StdEncoding.DecodeString(answer.Data)
	return data, answer.Closed, err
}

// socketClose closes a socket; a run's sockets close when it ends anyway.
func socketClose(socket int) error {
	return ask(leafenSocketClose, map[string]any{"socket": socket}, &struct{}{})
}
