//go:build wasip1

package main

import (
	"encoding/binary"
	"encoding/json"
	"strconv"
)

// Part of Leafen's app platform SDK (Apache-2.0, sdk/platform/LICENSE in
// Leafen's source): `leafen app init` writes this file and the host_*.go beside
// it into a new app's worker/, and the app keeps its copies, in one package with
// its own code. So a name these files gain has a word before it that says whose
// it is — sqlBatch, hostRefusal —: an app that takes newer copies may have a
// batch of its own. They go together: take all five, or none.
//
// How a worker reaches the platform (internal/platform): the Extism calling
// convention by hand, so it needs no other module, and the host functions —
// here what a run is told and answers, the app's own data and the server's
// services as its person; in host_net.go what is outside, in host_rooms.go
// rooms, passes and links, in host_mail.go the people it tells, what it does
// later and the databases it hears of, and in host_drive.go its files and code
// others wrote.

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

//go:wasmimport extism:host/user leafen_kv
func leafenKV(offset uint64) uint64

//go:wasmimport extism:host/user leafen_wait
func leafenWait(offset uint64) uint64

//go:wasmimport extism:host/user leafen_body_read
func leafenBodyRead(offset uint64) uint64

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
	// "job", "hook", "event", "endpoint", "caller", "room", "longRunning" or
	// "sharing": someone shares by a link, or brings in, what is set up in the app.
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
	// it ("upgraded", never as an app is first installed, "person_left",
	// "restored"), and the milliseconds left.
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
	// LongRun is how the action the manifest keeps running (longRunning) stands,
	// in the app's other runs: "running", "waiting" for its turn while other apps
	// have every place, or "resting" until it begins again by itself.
	LongRun string `json:"longRun"`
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
	// for: its rule's key, the organization, what changed, and when. For a
	// database the app follows for the run's person (followDatabase) it is
	// DataSource, whose rows changed, and no Organization or Change.
	Event *struct {
		Rule         string          `json:"rule"`
		Organization string          `json:"organization"`
		Change       json.RawMessage `json:"change"`
		At           string          `json:"at"`
		DataSource   string          `json:"dataSourceId"`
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
// one list of names — "not_here", "not_declared", "not_approved", "asks_again",
// "not_set", "guests", "changes_something", "request", "size", "busy", "too_many",
// "disk_low", "gone", "certificate" —, and with "too_many" in how many seconds to ask again.
// "asks_again" is a run of a person who is to let the app again first, as it could
// send further than they were told: there is nothing to try again until they do.
// A call outside (relay and those beside it) that came to nothing says in Cause
// what stood in its way, from Leafen 1.0.0 on — "dns", "refused", "timeout",
// "tls", "reset", "http", "port", "redirects", or "" where that isn't known —,
// and in URL the last address it was at or was sent to. From Leafen 1.0.2 on it
// says of a way out that is closed who closed it, so your app can say whom to
// ask: with "not_approved", "outside_closed" (every app's ways out of this
// server), "part_closed" (this part of your app) or "data_rules" (an
// organization's rules keep what this very call takes along); with "not_set",
// "mail_off" (the server sends no mail).
type hostRefusal struct {
	Message    string
	Reason     string
	Statement  int
	RetryAfter int
	Cause      string
	URL        string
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
	data, err := answerOf(host, request)
	if err == nil {
		err = refusalIn(data)
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, answer)
}

func answerOf(host func(uint64) uint64, request any) ([]byte, error) {
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	question := store(payload)
	answered := host(question)
	data := load(answered)
	hostFree(answered)
	hostFree(question)
	return data, nil
}

// refusalIn is the *hostRefusal an answer is, nil for any other.
func refusalIn(data []byte) error {
	refused := struct {
		Error      string `json:"error"`
		Reason     string `json:"reason"`
		Statement  *int   `json:"statement"`
		RetryAfter int    `json:"retryAfter"`
		Cause      string `json:"cause"`
		URL        string `json:"url"`
	}{}
	if json.Unmarshal(data, &refused) == nil && refused.Error != "" {
		no := &hostRefusal{Message: refused.Error, Reason: refused.Reason, Statement: -1, RetryAfter: refused.RetryAfter, Cause: refused.Cause, URL: refused.URL}
		if refused.Statement != nil {
			no.Statement = *refused.Statement
		}
		return no
	}
	return nil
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

// The app's own files (the manifest's files): a place of the app's in the
// drive, which people see under the drive's app files. The drive's API works
// there as anywhere, by leafen_call with "as": "app": with no parents a file
// goes to the place's top, and addParents alone moves one. These five are what
// most apps need of it. What no one was given only the app sees, and who
// manages it.

// What follows is there from Leafen 1.0.0 on: name that in the manifest's
// minLeafen where the worker calls any of it.
