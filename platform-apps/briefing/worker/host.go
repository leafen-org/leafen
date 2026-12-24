//go:build wasip1

package main

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strconv"
)

// Part of Leafen's app platform SDK (Apache-2.0, sdk/platform/LICENSE in
// Leafen's source): `leafen app init` writes this file into a new app's
// worker/, and the app keeps its copy, in one package with its own code. So a
// name this file gains has a word before it that says whose it is — sqlBatch,
// hostRefusal —: an app that takes a newer copy may have a batch of its own.
//
// How a worker reaches the platform (internal/platform): the Extism calling
// convention by hand, so it needs no other module, and the host functions —
// the app's own data, the server's services as its person, and notices.

//go:wasmimport extism:host/env input_length
func inputLength() uint64

//go:wasmimport extism:host/env input_load_u8
func inputLoadU8(offset uint64) uint32

//go:wasmimport extism:host/env alloc
func alloc(length uint64) uint64

// Not named free: an app whose main.go imports it by that name builds on.
//
//go:wasmimport extism:host/env free
func hostFree(offset uint64)

//go:wasmimport extism:host/env store_u8
func storeU8(offset uint64, value uint32)

//go:wasmimport extism:host/env load_u8
func loadU8(offset uint64) uint32

//go:wasmimport extism:host/env store_u64
func storeU64(offset uint64, value uint64)

//go:wasmimport extism:host/env load_u64
func loadU64(offset uint64) uint64

//go:wasmimport extism:host/env length
func length(offset uint64) uint64

//go:wasmimport extism:host/env output_set
func outputSet(offset, length uint64)

//go:wasmimport extism:host/env error_set
func errorSet(offset uint64)

//go:wasmimport extism:host/user leafen_sql
func leafenSQL(offset uint64) uint64

//go:wasmimport extism:host/user leafen_call
func leafenCall(offset uint64) uint64

//go:wasmimport extism:host/user leafen_notify
func leafenNotify(offset uint64) uint64

//go:wasmimport extism:host/user leafen_people
func leafenPeople(offset uint64) uint64

//go:wasmimport extism:host/user leafen_relay
func leafenRelay(offset uint64) uint64

//go:wasmimport extism:host/user leafen_kv
func leafenKV(offset uint64) uint64

//go:wasmimport extism:host/user leafen_wait
func leafenWait(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_next
func leafenRoomNext(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_send
func leafenRoomSend(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_listing
func leafenRoomListing(offset uint64) uint64

//go:wasmimport extism:host/user leafen_body_read
func leafenBodyRead(offset uint64) uint64

//go:wasmimport extism:host/user leafen_socket_open
func leafenSocketOpen(offset uint64) uint64

//go:wasmimport extism:host/user leafen_socket_write
func leafenSocketWrite(offset uint64) uint64

//go:wasmimport extism:host/user leafen_socket_read
func leafenSocketRead(offset uint64) uint64

//go:wasmimport extism:host/user leafen_socket_close
func leafenSocketClose(offset uint64) uint64

//go:wasmimport extism:host/user leafen_pass
func leafenPass(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_tell
func leafenRoomTell(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_remove
func leafenRoomRemove(offset uint64) uint64

//go:wasmimport extism:host/user leafen_room_doc
func leafenRoomDoc(offset uint64) uint64

//go:wasmimport extism:host/user leafen_link
func leafenLink(offset uint64) uint64

//go:wasmimport extism:host/user leafen_guest_link
func leafenGuestLink(offset uint64) uint64

//go:wasmimport extism:host/user leafen_units
func leafenUnits(offset uint64) uint64

//go:wasmimport extism:host/user leafen_later
func leafenLater(offset uint64) uint64

//go:wasmimport extism:host/user leafen_mail
func leafenMail(offset uint64) uint64

//go:wasmimport extism:host/user leafen_run
func leafenRun(offset uint64) uint64

func store(data []byte) uint64 {
	// Eight bytes a call, then what is left: each call crosses to the host.
	offset, index := alloc(uint64(len(data))), 0
	for ; index+8 <= len(data); index += 8 {
		storeU64(offset+uint64(index), binary.LittleEndian.Uint64(data[index:]))
	}
	for ; index < len(data); index++ {
		storeU8(offset+uint64(index), uint32(data[index]))
	}
	return offset
}

func load(offset uint64) []byte {
	data, index := make([]byte, length(offset)), 0
	for ; index+8 <= len(data); index += 8 {
		binary.LittleEndian.PutUint64(data[index:], loadU64(offset+uint64(index)))
	}
	for ; index < len(data); index++ {
		data[index] = byte(loadU8(offset + uint64(index)))
	}
	return data
}

// told is what the platform tells an action besides its input.
type told struct {
	Input json.RawMessage `json:"input"`
	Now   string          `json:"now"`
	// By is what set the run going: "person", "agent", "guest", "schedule",
	// "job", "hook", "event", "endpoint", "caller", "room" or "longRunning".
	// It says who started it, never who wrote what it reads.
	By string `json:"by"`
	// Guest is who did where someone with no account set it going, with the
	// app's link they came by, nil where they came another way.
	Guest *struct {
		ID   string `json:"id"`
		Link *struct {
			ID   string `json:"id"`
			Open string `json:"open"`
		} `json:"link"`
	} `json:"guest"`
	// Job is what this run was set to do later (jobLater): which, which try
	// from 1, when it was due, the moment that ran it where no run asked for
	// it ("upgraded", "person_left", "restored"), and the milliseconds left.
	Job *struct {
		ID     string `json:"id"`
		Try    int    `json:"try"`
		Due    string `json:"due"`
		On     string `json:"on"`
		LeftMS int64  `json:"leftMs"`
	} `json:"job"`
	// Restored is what came back from a backup, for a job run on "restored":
	// "app", "drive" or "server", and the moment the backup is of.
	Restored *struct {
		What string `json:"what"`
		From string `json:"from"`
	} `json:"restored"`
	// Can says what the app may do here now, by the manifest's names
	// ("network.mail", "files" …): go on without what isn't true.
	Can map[string]bool `json:"can"`
	// Language is the person's language in Leafen ("en", "ko" …), for the
	// words a run for them writes them, its questions included.
	Language string `json:"language"`
	Person   *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		// Manages says they manage the app, in a run of their own screen's.
		Manages bool `json:"manages"`
	} `json:"person"`
	// Allowed is what the person lets the app do as them, by service.
	Allowed map[string]string `json:"allowed"`
	// Workspaces are those the app reaches as the person; Member says they
	// are one of its own people there — an owner, or a member kept to none of
	// its pages — and is nil from a server older than it.
	Workspaces []workspace `json:"workspaces"`
	// Organizations are where the app has a place for the person, for
	// callAsApp: an app that declares tables or events is told them.
	Organizations []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"organizations"`
	// Caller is the other app that ran this action, by its id and name, and
	// the name it gave its request; nil where a screen, an agent or the
	// platform did (the manifest's forApps).
	Caller *struct {
		App     string `json:"app"`
		Name    string `json:"name"`
		Request string `json:"request"`
	} `json:"caller"`
	// Event is the change of the app's places an event's action was run
	// for: its rule's key, the organization, what changed, and when.
	Event *struct {
		Rule         string          `json:"rule"`
		Organization string          `json:"organization"`
		Change       json.RawMessage `json:"change"`
		At           string          `json:"at"`
	} `json:"event"`
	// From is where in a page the action was run from, what there is of it
	// — or, for the action a room's messages run (the manifest's realtime),
	// who sent the message: a person by their ID, or a guest. Name is a
	// person's, "" where the app isn't told it: one that strangers can come to
	// (guests.byAddress, guests.actions) never is.
	From struct {
		Page   string `json:"page"`
		Block  string `json:"block"`
		Row    string `json:"row"`
		Person string `json:"person"`
		Guest  string `json:"guest"`
		Name   string `json:"name"`
	} `json:"from"`
	// Room and Message are the room and the text a screen sent it, for the
	// action a room's messages run, and Opener who opened the room; empty for
	// any other run.
	Room     string     `json:"room"`
	Message  string     `json:"message"`
	Opener   roomOpener `json:"opener"`
	Schedule *struct {
		Key string `json:"key"`
		Due string `json:"due"`
	} `json:"schedule"`
}

// workspace is one of the person's workspaces the app reaches.
type workspace struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Member *bool  `json:"member"`
}

func readTold() told {
	data := make([]byte, inputLength())
	for index := range data {
		data[index] = byte(inputLoadU8(uint64(index)))
	}
	read := told{}
	_ = json.Unmarshal(data, &read)
	return read
}

// output answers the action, and fail refuses it with a sentence its person reads.
func output(value any) int32 {
	data, err := json.Marshal(value)
	if err != nil {
		return fail("The app's answer couldn't be written.")
	}
	outputSet(store(data), uint64(len(data)))
	return 0
}

func fail(message string) int32 {
	errorSet(store([]byte(message)))
	return 1
}

// hostRefusal is the platform's no to a host call: Message says why. One of
// leafen_sql's names the reason too ("unique", "changes" … the guide's list),
// as one of another app's does (callApp), and of a batch the statement that failed, counted from 0; Statement is -1
// where no one statement did. The functions from Leafen 0.10.3 on say why by
// one list of names — "not_here", "not_declared", "not_approved", "not_set",
// "guests", "changes_something", "request", "size", "busy", "too_many",
// "disk_low", "gone" —, and with "too_many" in how many seconds to ask again.
type hostRefusal struct {
	Message    string
	Reason     string
	Statement  int
	RetryAfter int
}

func (no *hostRefusal) Error() string {
	if no.Statement < 0 {
		return no.Message
	}
	return "statement " + strconv.Itoa(no.Statement) + ": " + no.Message
}

// ask sends a host function a request and reads its answer; its refusal is a
// *hostRefusal. Once read, the memory of both is given back: kept, a run of
// thousands of calls — a room's loop — would slow with each and run out. store
// and load give nothing back, so an app that calls them frees what is its own.
func ask(host func(uint64) uint64, request, answer any) error {
	payload, err := json.Marshal(request)
	if err != nil {
		return err
	}
	question := store(payload)
	answered := host(question)
	data := load(answered)
	hostFree(answered)
	hostFree(question)
	refused := struct {
		Error      string `json:"error"`
		Reason     string `json:"reason"`
		Statement  *int   `json:"statement"`
		RetryAfter int    `json:"retryAfter"`
	}{}
	if json.Unmarshal(data, &refused) == nil && refused.Error != "" {
		no := &hostRefusal{Message: refused.Error, Reason: refused.Reason, Statement: -1, RetryAfter: refused.RetryAfter}
		if refused.Statement != nil {
			no.Statement = *refused.Statement
		}
		return no
	}
	return json.Unmarshal(data, answer)
}

// rows runs a query on the app's own data.
func rows(sql string, args ...any) ([][]json.RawMessage, error) {
	answer := struct {
		Rows [][]json.RawMessage `json:"rows"`
	}{}
	err := ask(leafenSQL, map[string]any{"sql": sql, "args": append([]any{}, args...), "kind": "query"}, &answer)
	return answer.Rows, err
}

// exec changes the app's own data, and change says how many rows it changed.
func exec(sql string, args ...any) error {
	_, err := change(sql, args...)
	return err
}

func change(sql string, args ...any) (int, error) {
	answer := struct {
		Changes int `json:"changes"`
	}{}
	err := ask(leafenSQL, map[string]any{"sql": sql, "args": append([]any{}, args...), "kind": "exec"}, &answer)
	return answer.Changes, err
}

// sqlStep is one statement of a batch: sqlExec's changes the app's data, and
// sqlQuery's reads it.
type sqlStep struct {
	Kind          string `json:"kind"`
	SQL           string `json:"sql"`
	Args          []any  `json:"args"`
	ExpectChanges *int   `json:"expectChanges,omitempty"`
	// Job is what a statement of sqlLater sets.
	Job *laterJob `json:"later,omitempty"`
}

func sqlExec(sql string, args ...any) sqlStep {
	return sqlStep{Kind: "exec", SQL: sql, Args: append([]any{}, args...)}
}

func sqlQuery(sql string, args ...any) sqlStep {
	return sqlStep{Kind: "query", SQL: sql, Args: append([]any{}, args...)}
}

// changing holds a statement to how many rows it changes: at any other
// number the whole batch is undone.
func (step sqlStep) changing(rows int) sqlStep {
	step.ExpectChanges = &rows
	return step
}

// sqlNewRow is a value for a later statement of the batch: the number of the
// row that the statement at this place, counted from 0, put in.
func sqlNewRow(statement int) any { return map[string]int{"lastInsertId": statement} }

// sqlResult is what a batch's statement answered: an exec's rows changed and
// its new row's number (0 for none), or a query's rows.
type sqlResult struct {
	Changes      int                 `json:"changes"`
	LastInsertID int64               `json:"lastInsertId"`
	Rows         [][]json.RawMessage `json:"rows"`
}

// sqlBatch runs statements in their order as one change of the app's own data:
// all of them stay, or where one fails none does.
//
//	saved, err := sqlBatch(
//		sqlExec("INSERT INTO orders (customer) VALUES (?)", customer),
//		sqlExec("INSERT INTO lines (order_id, item) VALUES (?, ?)", sqlNewRow(0), item),
//		sqlExec("UPDATE stock SET count = count - 1 WHERE item = ? AND count > 0", item).changing(1),
//	)
func sqlBatch(steps ...sqlStep) ([]sqlResult, error) {
	answer := struct {
		Results []sqlResult `json:"results"`
	}{}
	err := ask(leafenSQL, map[string]any{"kind": "batch", "statements": steps}, &answer)
	return answer.Results, err
}

// reply is what a service answered.
type reply struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

// get reads from a service as the person.
func get(path string) (reply, error) {
	answer := reply{}
	err := ask(leafenCall, map[string]string{"method": "GET", "path": path}, &answer)
	return answer, err
}

// callAsApp asks the pages' API as the app's own account in its place in an
// organization — its tables there, which GET /api/leafen/v1/app-data maps,
// and nothing of anyone else's. A run for a person makes the place in one of
// their organizations first; one for no one reaches a place made already.
func callAsApp(organization, method, path string, body any) (reply, error) {
	answer := reply{}
	request := map[string]any{"as": "app", "organization": organization, "method": method, "path": path}
	if body != nil {
		request["body"] = body
	}
	err := ask(leafenCall, request, &answer)
	return answer, err
}

// callAsPerson asks the pages' API in the app's place in an organization as
// the run's person: its tables as they may use them and their own
// (perPerson), which GET /api/leafen/v1/app-data maps too. What asks them
// first answers status 202 and waits for their yes.
func callAsPerson(organization, method, path string, body any) (reply, error) {
	answer := reply{}
	request := map[string]any{"as": "app", "person": true, "organization": organization, "method": method, "path": path}
	if body != nil {
		request["body"] = body
	}
	err := ask(leafenCall, request, &answer)
	return answer, err
}

// callApp runs another app's action, one the manifest's uses.apps names, by
// that app's address, and reads its output into answer. request names a
// change, so that the same one sent again is done once; "" for an action that
// only reads. Its refusal is a *hostRefusal whose Reason is the guide's code
// ("not_approved", "app_refused", "request_unknown" …).
//
//	taken := struct{ Left int `json:"left"` }{}
//	err := callApp("stock", "take", "quote-"+quote, map[string]any{"item": item, "count": 3}, &taken)
func callApp(app, action, request string, input, answer any) error {
	came := struct {
		Status int `json:"status"`
		Body   struct {
			Output  json.RawMessage `json:"output"`
			Error   string          `json:"error"`
			Message string          `json:"message"`
		} `json:"body"`
	}{}
	asked := map[string]any{"method": "POST", "path": "/a/" + app + "/_/actions/" + action, "body": input}
	if request != "" {
		asked["header"] = map[string]string{"Idempotency-Key": request}
	}
	if err := ask(leafenCall, asked, &came); err != nil {
		return err
	}
	if came.Status != 200 {
		return &hostRefusal{Message: came.Body.Message, Reason: came.Body.Error, Statement: -1}
	}
	return json.Unmarshal(came.Body.Output, answer)
}

// notify tells the person the run is for, and tell someone else; pressing it
// opens the app's page at open.
func notify(title, text string) error { return tell("", title, text, "") }

func tell(person, title, text, open string) error {
	request := map[string]any{"title": title, "text": text, "open": open}
	if person != "" {
		request["people"] = []string{person}
	}
	return ask(leafenNotify, request, &struct{}{})
}

// notifySay tells some people the app's own words by their name in ui/locales
// ("requests.new" has a "title" and a "text"), each in the language they read,
// with values filling their {{places}}: a number named count chooses the
// plural. An empty list tells no one.
func notifySay(people []string, say string, values map[string]any, open string) error {
	if people == nil {
		people = []string{}
	}
	return ask(leafenNotify, map[string]any{"people": people, "say": say, "values": values, "open": open}, &struct{}{})
}

// mayUse says which of some people may use the app now.
func mayUse(people ...string) (map[string]bool, error) {
	answer := struct {
		May map[string]bool `json:"may"`
	}{}
	err := ask(leafenPeople, map[string]any{"people": people}, &answer)
	return answer.May, err
}

// peopleNames are the names of people the app knows by their IDs, of those
// whom the run finds in Leafen: one who left, or whom it doesn't find, has none.
// They are for the people who use the app, never for a guest.
func peopleNames(people ...string) (map[string]string, error) {
	answer := struct {
		Names map[string]string `json:"names"`
	}{}
	err := ask(leafenPeople, map[string]any{"people": people, "names": true}, &answer)
	return answer.Names, err
}

// relayed is what an outside address answered through Leafen.
type relayed struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	BodyBase64 bool              `json:"bodyBase64"`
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
// Method "GET" where none is given.
type relayAsk struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

// relayAll calls up to 20 addresses side by side. Each has its answer or its
// own refusal in its place: one that is refused or fails keeps none of the
// others back. In an app whose manifest says "web", they may be any public
// https address, to read (GET and HEAD, with no body).
//
//	answers, refusals, err := relayAll(relayAsk{URL: feed}, relayAsk{URL: other})
func relayAll(asks ...relayAsk) ([]relayed, []*hostRefusal, error) {
	for index := range asks {
		if asks[index].Method == "" {
			asks[index].Method = "GET"
		}
	}
	came := struct {
		All []struct {
			relayed
			Error      string `json:"error"`
			Reason     string `json:"reason"`
			RetryAfter int    `json:"retryAfter"`
		} `json:"all"`
	}{}
	if err := ask(leafenRelay, map[string]any{"all": append([]relayAsk{}, asks...)}, &came); err != nil {
		return nil, nil, err
	}
	answers, refusals := make([]relayed, len(came.All)), make([]*hostRefusal, len(came.All))
	for index, each := range came.All {
		answers[index] = each.relayed
		if each.Error != "" {
			refusals[index] = &hostRefusal{Message: each.Error, Reason: each.Reason, RetryAfter: each.RetryAfter, Statement: -1}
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

func relayCarrying(call relayAsk, asked map[string]any) (relayed, driveFile, error) {
	asked["method"], asked["url"], asked["headers"], asked["body"] = call.Method, call.URL, call.Headers, call.Body
	if call.Method == "" {
		asked["method"] = "GET"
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

// kv runs one command on the app's in-memory store (the manifest's kv):
// {"command": "SET", "key": "k", "value": "v", "ttl": 60}, "GET", "HSET" ….
func kv(request map[string]any) (json.RawMessage, error) {
	answer := struct {
		Result json.RawMessage `json:"result"`
	}{}
	err := ask(leafenKV, request, &answer)
	return answer.Result, err
}

// rest waits up to ms milliseconds (a minute at most) in an action the
// manifest marks longRunning, and says whether to stop now.
func rest(ms int) bool {
	answer := struct {
		Stop bool `json:"stop"`
	}{}
	if err := ask(leafenWait, map[string]any{"ms": ms}, &answer); err != nil {
		return true
	}
	return answer.Stop
}

// roomHeard is what a room's loop hears (the manifest's realtime.loop): the
// messages its people sent since, with who sent each — a person by their ID,
// a guest by their visit's — whether to stop now, how many are in the room,
// and who opened it.
type roomHeard struct {
	Messages []string     `json:"messages"`
	Senders  []roomSender `json:"senders"`
	Stop     bool         `json:"stop"`
	Peers    int          `json:"peers"`
	Opener   roomOpener   `json:"opener"`
}

// roomOpener is who opened a room — a person or a guest by the ID roomSender
// has —, the same until the room closes, and whether they are there: a moment
// after their connection dropped too, while it comes back. Both are empty from
// a Leafen before 0.10.3.
type roomOpener struct {
	Person string `json:"person"`
	Guest  string `json:"guest"`
	Here   bool   `json:"here"`
}

// roomSender is someone in a room, by their ID. Name is a person's, "" where
// the app isn't told it (told.From): draw a number of your own then, or what
// they wrote to be called.
type roomSender struct {
	Person string `json:"person,omitempty"`
	Guest  string `json:"guest,omitempty"`
	Name   string `json:"name,omitempty"`
}

// roomNext waits up to waitMs milliseconds (30 seconds at most) for what the
// room's people send, in the room's loop alone.
func roomNext(waitMs int) (roomHeard, error) {
	heard := roomHeard{}
	err := ask(leafenRoomNext, map[string]any{"waitMs": waitMs}, &heard)
	return heard, err
}

// roomSend tells everyone in the room, from the room's loop alone.
func roomSend(message string) error {
	return ask(leafenRoomSend, map[string]any{"message": message}, &struct{}{})
}

// roomListing puts the room in the list the app's screens read (listRooms in
// ui/leafen.js), or takes it out, those in it staying; about is what the list
// says of it, up to 200 characters, which strangers read: no one's name. A
// room starts out of the list. It is for the room's loop, or the action its
// messages run, and takes 60 changes a minute. A worker that calls it runs on
// Leafen 0.10.3 or later alone: name that in the manifest's minLeafen.
func roomListing(public bool, about string) error {
	return ask(leafenRoomListing, map[string]any{"public": public, "about": about}, &struct{}{})
}

// bodyRead reads up to length bytes (a megabyte at most) at offset of the
// body an endpoint's run was told as bodyFile, and says whether it ends there.
func bodyRead(offset int64, length int) ([]byte, bool, error) {
	answer := struct {
		Data []byte `json:"data"`
		End  bool   `json:"end"`
	}{}
	err := ask(leafenBodyRead, map[string]any{"offset": offset, "length": length}, &answer)
	return answer.Data, answer.End, err
}

// What follows is there from Leafen 0.10.3 on. An earlier one can't start a
// worker that calls any of it: name that in the manifest's minLeafen. A later
// Leafen's function an app calls is refused as "not_here" instead.

// laterJob is what jobLater sets to be done: the manifest's jobs name Action.
type laterJob struct {
	Action string `json:"action"`
	// ID is the app's own name for it: set again it takes the place of what
	// waits under it.
	ID string `json:"id"`
	// At is when, in RFC 3339 with its zone, up to a year ahead; "" is at once.
	At    string `json:"at,omitempty"`
	Input any    `json:"input,omitempty"`
	// Person runs it as the run's person, by what they let the app do then.
	Person bool `json:"person,omitempty"`
}

// jobLater has one of the app's actions run later, behind what people wait
// for: at least once, and up to five times where it fails, ten seconds each at
// most. It answers when it is due.
func jobLater(job laterJob) (string, error) {
	answer := struct {
		Due string `json:"due"`
	}{}
	err := ask(leafenLater, job, &answer)
	return answer.Due, err
}

// jobDrop takes away what waits under an ID.
func jobDrop(id string) error {
	return ask(leafenLater, map[string]any{"id": id, "drop": true}, &struct{}{})
}

// sqlLater is a statement of a batch (sqlBatch) that sets a job, kept or
// undone with the batch: what is due is there exactly when the data is.
func sqlLater(job laterJob) sqlStep { return sqlStep{Kind: "later", Job: &job} }

// mailLetter is a mail the app sends (the manifest's network.mail): to one of
// its people by their ID, or to an address in the language they read.
type mailLetter struct {
	Person   string
	Email    string
	Language string
	// Say names the mail's words in ui/locales — a table with "subject" and
	// "text" —, filled from Values, in the language of whom it goes to; or
	// Subject and Text are said as they are.
	Say     string
	Values  map[string]any
	Subject string
	Text    string
	// Open has it carry a button that opens the app there; to an address that
	// is a link of their own, which stands Days days.
	Open string
	Days int
	Date *mailDate
	// Files are the app's own files that go with it, by their IDs, 10 MB
	// together, each as it stands now: once this answered, it may be changed or
	// put in the trash.
	Files []string
}

// mailDate is a date for their calendar: ID is the app's own name for it, by
// which a later mail changes or cancels it; Start and End are RFC 3339.
type mailDate struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Place     string `json:"place,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
}

// mailSent is what came of a mail. Link is the ID of the link it made for an
// address, "" for none: guestLinkDrop takes it back. Left says that nothing was
// sent though nothing was wrong with it, so reach them another way: the person
// can't use the app ("not_given"), or no mail of the app's goes to them
// ("no_mail").
type mailSent struct {
	Link string
	Left string
}

// mailSend sends a mail, by the server's own mail settings, behind what people
// wait for: it answers once the mail is kept to be sent. In a run that may
// come again — a webhook's, a job's — the very same mail goes once, so put
// nothing in it that is new each time, such as the time now.
func mailSend(letter mailLetter) (mailSent, error) {
	request := map[string]any{}
	if letter.Person != "" {
		request["to"] = map[string]string{"person": letter.Person}
	} else {
		request["to"] = map[string]string{"email": letter.Email, "language": letter.Language}
	}
	for name, value := range map[string]string{"say": letter.Say, "subject": letter.Subject, "text": letter.Text, "open": letter.Open} {
		if value != "" {
			request[name] = value
		}
	}
	if len(letter.Values) > 0 {
		request["values"] = letter.Values
	}
	if letter.Days != 0 {
		request["days"] = letter.Days
	}
	if letter.Date != nil {
		request["ics"] = letter.Date
	}
	if len(letter.Files) > 0 {
		request["files"] = letter.Files
	}
	answer := struct {
		Link struct {
			ID string `json:"id"`
		} `json:"link"`
		Left string `json:"left"`
	}{}
	err := ask(leafenMail, request, &answer)
	return mailSent{Link: answer.Link.ID, Left: answer.Left}, err
}

// passRoomGiven is a room's pass: put it in the action's answer as it is, and
// the screen gives it to joinRoom.
type passRoomGiven struct {
	Room string `json:"room"`
	Pass string `json:"pass"`
	May  string `json:"may"`
}

// passRoom gives a pass into a room, to "read" or to "write" there. A room
// whose name has a ":" ("board:42") takes no one without one.
func passRoom(room, may string) (passRoomGiven, error) {
	given := passRoomGiven{}
	err := ask(leafenPass, map[string]string{"room": room, "may": may}, &given)
	return given, err
}

// passFile is a file with its pass: put it in the action's answer as it is,
// and the screen gives it to fileURL or save.
type passFile struct {
	File string `json:"file"`
	Pass string `json:"pass"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

// passFiles gives passes to up to 500 of the app's files, to see or, with
// save, to keep too; one that isn't there any more is left out.
func passFiles(save bool, files ...string) ([]passFile, error) {
	answer := struct {
		Files []passFile `json:"files"`
	}{}
	err := ask(leafenPass, map[string]any{"files": files, "save": save}, &answer)
	return answer.Files, err
}

// roomTell says something to those named in a room, and no one else there,
// from any action of the app's; it answers how many connections it went to. To
// none, nil or empty, it goes to no one: roomTellAll is for everyone in the
// room. Of the messages waiting under one key, "" for none, only the last goes.
func roomTell(room, message, key string, to []roomSender) (int, error) {
	named := []map[string]string{}
	for _, each := range to {
		if each.Person != "" {
			named = append(named, map[string]string{"person": each.Person})
		} else {
			named = append(named, map[string]string{"guest": each.Guest})
		}
	}
	return roomSays(room, message, key, named)
}

// roomTellAll says something to everyone in a room.
func roomTellAll(room, message, key string) (int, error) {
	return roomSays(room, message, key, "everyone")
}

func roomSays(room, message, key string, to any) (int, error) {
	request := map[string]any{"room": room, "to": to, "message": message}
	if key != "" {
		request["key"] = key
	}
	answer := struct {
		Reached int `json:"reached"`
	}{}
	err := ask(leafenRoomTell, request, &answer)
	return answer.Reached, err
}

// roomRemove has someone leave a room, their passes not used gone with them;
// roomDrop closes a room and lets go of what is kept of it.
func roomRemove(room string, who roomSender) error {
	left := map[string]string{"person": who.Person}
	if who.Person == "" {
		left = map[string]string{"guest": who.Guest}
	}
	return ask(leafenRoomRemove, map[string]any{"room": room, "who": left}, &struct{}{})
}

func roomDrop(room string) error {
	return ask(leafenRoomRemove, map[string]any{"room": room, "drop": true}, &struct{}{})
}

// roomDocRead reads the document of a room that is kept into answer, by the
// names of its parts and what each is ("map", "array", "text"); roomDocSet
// puts values in its maps, nil taking a key away.
func roomDocRead(room string, parts map[string]string, answer any) error {
	return ask(leafenRoomDoc, map[string]any{"room": room, "read": parts}, answer)
}

type roomDocValue struct {
	In    string `json:"in"`
	Key   string `json:"key"`
	Value any    `json:"value"`
}

func roomDocSet(room string, values ...roomDocValue) error {
	return ask(leafenRoomDoc, map[string]any{"room": room, "set": values}, &struct{}{})
}

// linkOpen is the address that opens the app at a place in it, for its people.
func linkOpen(open string) (string, error) {
	answer := struct {
		URL string `json:"url"`
	}{}
	err := ask(leafenLink, map[string]string{"open": open}, &answer)
	return answer.URL, err
}

// guestLinkGiven is a link that lets in someone with no account, and opens the app at a place.
type guestLinkGiven struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Expires string `json:"expires"`
}

// guestLinkMake makes one that stands so many days, a year at most, and
// guestLinkDrop takes one back. Never put what a guest wrote in open as it is.
func guestLinkMake(open string, days int) (guestLinkGiven, error) {
	given := guestLinkGiven{}
	err := ask(leafenGuestLink, map[string]any{"open": open, "days": days}, &given)
	return given, err
}

func guestLinkDrop(id string) error {
	return ask(leafenGuestLink, map[string]any{"id": id, "drop": true}, &struct{}{})
}

// unitRead is one of the drive's departments; Parent is the one it is in.
type unitRead struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent"`
}

type unitPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// unitsRead reads the drive's departments (the manifest's units), and
// unitPeople who is in one, from after on: next is the after to go on with, ""
// at the end.
func unitsRead() ([]unitRead, error) {
	answer := struct {
		Units []unitRead `json:"units"`
	}{}
	err := ask(leafenUnits, map[string]any{}, &answer)
	return answer.Units, err
}

func unitPeople(unit, after string) (people []unitPerson, next string, err error) {
	answer := struct {
		People []unitPerson `json:"people"`
		Next   string       `json:"next"`
	}{}
	err = ask(leafenUnits, map[string]string{"unit": unit, "after": after}, &answer)
	return answer.People, answer.Next, err
}

// codeRun runs a WebAssembly module others wrote, shut in with nothing but its
// input (the manifest's plugins): one of the package's by its path under
// run/, or one of the app's files by its ID. ms and memoryMB are 0 for 200
// milliseconds and 64 MB.
func codeRun(packaged, file, input string, ms, memoryMB int) (string, error) {
	module := map[string]string{"package": packaged}
	if file != "" {
		module = map[string]string{"file": file}
	}
	answer := struct {
		Output string `json:"output"`
	}{}
	err := ask(leafenRun, map[string]any{"module": module, "input": input, "ms": ms, "memoryMb": memoryMB}, &answer)
	return answer.Output, err
}

// The app's own files (the manifest's files): a place of the app's in the
// drive, which people see under the drive's app files. The drive's API works
// there as anywhere, by leafen_call with "as": "app": with no parents a file
// goes to the place's top, and addParents alone moves one. These five are what
// most apps need of it. What no one was given only the app sees, and who
// manages it.

// driveReply is what the drive answered the app: JSON in Body, a file's bytes
// in Blob.
type driveReply struct {
	Status int               `json:"status"`
	Header map[string]string `json:"header"`
	Body   json.RawMessage   `json:"body"`
	Blob   []byte            `json:"blob"`
}

// callDrive asks the drive for the app itself; the drive's no is a
// *hostRefusal too, its Reason the drive's own ("notFound" …).
func callDrive(request map[string]any) (driveReply, error) {
	request["as"] = "app"
	answer := driveReply{}
	if err := ask(leafenCall, request, &answer); err != nil {
		return answer, err
	}
	if answer.Status >= 400 {
		refused := struct {
			Error struct {
				Message string `json:"message"`
				Errors  []struct {
					Reason string `json:"reason"`
				} `json:"errors"`
			} `json:"error"`
		}{}
		_ = json.Unmarshal(answer.Body, &refused)
		no := &hostRefusal{Message: refused.Error.Message, Statement: -1}
		if len(refused.Error.Errors) > 0 {
			no.Reason = refused.Error.Errors[0].Reason
		}
		if no.Message == "" {
			no.Message = "the drive answered " + strconv.Itoa(answer.Status)
		}
		return answer, no
	}
	return answer, nil
}

// driveFile is one of the app's files or folders.
type driveFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"mimeType"`
	Size string `json:"size"`
}

const (
	driveFiles  = "/drive/v3/files"
	driveFolder = "application/vnd.google-apps.folder"
	// filePart is how much of a file goes in one call, which takes 1 MB at most.
	filePart = 768 << 10
)

// filePlace is the ID of a folder of the app's by its name, in the folder in
// ("" for the place's top), made the first time it is asked for.
func filePlace(name, in string) (string, error) {
	if in == "" {
		in = "root"
	}
	quoted := make([]byte, 0, len(name))
	for index := 0; index < len(name); index++ {
		if name[index] == '\\' || name[index] == '\'' {
			quoted = append(quoted, '\\')
		}
		quoted = append(quoted, name[index])
	}
	found := struct {
		Files []driveFile `json:"files"`
	}{}
	answer, err := callDrive(map[string]any{"path": driveFiles + "?fields=files(id)&q=" + driveEscaped("'"+in+"' in parents and trashed = false and mimeType = '"+driveFolder+"' and name = '"+string(quoted)+"'")})
	if err == nil {
		err = json.Unmarshal(answer.Body, &found)
	}
	if err != nil || len(found.Files) > 0 {
		if err != nil {
			return "", err
		}
		return found.Files[0].ID, nil
	}
	made := driveFile{}
	answer, err = callDrive(map[string]any{"method": "POST", "path": driveFiles + "?fields=id",
		"body": map[string]any{"name": name, "mimeType": driveFolder, "parents": []string{in}}})
	if err == nil {
		err = json.Unmarshal(answer.Body, &made)
	}
	return made.ID, err
}

// filePut keeps a file in a folder of the app's ("" for the place's top), and
// gives its ID. mimeType "" goes by the name.
func filePut(name, mimeType, in string, content []byte) (string, error) {
	about := map[string]any{"name": name}
	if in != "" {
		about["parents"] = []string{in}
	}
	if mimeType != "" {
		about["mimeType"] = mimeType
	}
	header := map[string]string{"X-Upload-Content-Length": strconv.Itoa(len(content))}
	answer, err := callDrive(map[string]any{"method": "POST", "path": "/upload" + driveFiles + "?uploadType=resumable&fields=id", "body": about, "header": header})
	if err != nil {
		return "", err
	}
	session := answer.Header["location"]
	for from := 0; from == 0 || from < len(content); from += filePart {
		part := content[from:min(from+filePart, len(content))]
		sent := map[string]any{"method": "PUT", "path": session, "blob": part}
		if len(content) > 0 {
			sent["header"] = map[string]string{"Content-Range": "bytes " + strconv.Itoa(from) + "-" + strconv.Itoa(from+len(part)-1) + "/" + strconv.Itoa(len(content))}
		}
		if answer, err = callDrive(sent); err != nil {
			return "", err
		}
	}
	made := driveFile{}
	err = json.Unmarshal(answer.Body, &made)
	return made.ID, err
}

// fileKeep puts a file a person sent (upload in the screen module, or an agent's
// "leafen-file") in a folder of the app's ("" for the place's top), under a new
// name where one is given. Until an action of the same person's does it, the
// file waits, there for no one else, and a day later it is gone.
func fileKeep(id, name, in string) error {
	if in == "" {
		in = "root"
	}
	about := map[string]any{}
	if name != "" {
		about["name"] = name
	}
	_, err := callDrive(map[string]any{"method": "PATCH", "path": driveFiles + "/" + id + "?fields=id&addParents=" + in, "body": about})
	return err
}

// fileRead is a file's content.
func fileRead(id string) ([]byte, error) {
	content := []byte{}
	for {
		answer, err := callDrive(map[string]any{"path": driveFiles + "/" + id + "?alt=media",
			"header": map[string]string{"Range": "bytes=" + strconv.Itoa(len(content)) + "-" + strconv.Itoa(len(content)+filePart-1)}})
		if answer.Status == 416 {
			// An empty file has no part to give.
			return content, nil
		}
		if err != nil {
			return nil, err
		}
		content = append(content, answer.Blob...)
		if answer.Status != 206 || len(answer.Blob) < filePart {
			return content, nil
		}
	}
}

// fileViewers says whom a file, or a folder and what is in it, is given to:
// these people, by their IDs, everyone who uses the app, or with neither no
// one. Those a folder above it is given to see it all the same, as do the app
// and who manages it. With someone among them who may not use the app it is
// refused, and whom it is given to stays as it was.
func fileViewers(id string, everyone bool, people ...string) error {
	path := driveFiles + "/" + id + "/permissions"
	given := struct {
		Permissions []struct {
			ID      string `json:"id"`
			Details []struct {
				Inherited bool `json:"inherited"`
			} `json:"permissionDetails"`
		} `json:"permissions"`
	}{}
	answer, err := callDrive(map[string]any{"path": path + "?fields=permissions(id,permissionDetails)"})
	if err == nil {
		err = json.Unmarshal(answer.Body, &given)
	}
	if err != nil {
		return err
	}
	wanted := map[string]map[string]any{}
	for _, person := range people {
		wanted[person] = map[string]any{"type": "user", "role": "reader", "emailAddress": person}
	}
	if everyone {
		wanted["everyone"] = map[string]any{"type": "domain", "role": "reader"}
	}
	ended := []string{}
	for _, one := range given.Permissions {
		if len(one.Details) > 0 && one.Details[0].Inherited {
			continue
		}
		if _, stays := wanted[one.ID]; stays {
			delete(wanted, one.ID)
		} else {
			ended = append(ended, one.ID)
		}
	}
	// Given before any is taken back, so that one refused changes nothing.
	added := []string{}
	for id, permission := range wanted {
		if _, err := callDrive(map[string]any{"method": "POST", "path": path, "body": permission}); err != nil {
			for _, id := range added {
				_, _ = callDrive(map[string]any{"method": "DELETE", "path": path + "/" + id})
			}
			return err
		}
		added = append(added, id)
	}
	for _, id := range ended {
		if _, err := callDrive(map[string]any{"method": "DELETE", "path": path + "/" + id}); err != nil {
			return err
		}
	}
	return nil
}

// fileTrash puts a file, or a folder and what is in it, in the app's trash,
// where it stays 30 days: only the app and who manages it have it there.
func fileTrash(id string) error {
	_, err := callDrive(map[string]any{"method": "PATCH", "path": driveFiles + "/" + id, "body": map[string]bool{"trashed": true}})
	return err
}

// driveEscaped is text as an address's query takes it.
func driveEscaped(text string) string {
	const hex = "0123456789ABCDEF"
	escaped := make([]byte, 0, 3*len(text))
	for index := 0; index < len(text); index++ {
		letter := text[index]
		if letter >= 'a' && letter <= 'z' || letter >= 'A' && letter <= 'Z' || letter >= '0' && letter <= '9' {
			escaped = append(escaped, letter)
			continue
		}
		escaped = append(escaped, '%', hex[letter>>4], hex[letter&15])
	}
	return string(escaped)
}
