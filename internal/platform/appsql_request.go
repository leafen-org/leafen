package platform

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	sqlitelib "modernc.org/sqlite/lib"
)

// What a worker sends leafen_sql, and what it is answered: one statement, or
// a batch of them that is kept whole or not at all. A batch's statements are
// counted from 0, where one takes the number of a row another put in and
// where a failure says which one it was.

// maxBatch bounds a batch's statements. Its time and what it reads are one
// call's, however many there are (statementLimit, answerRoom).
const maxBatch = 1000

// sqlStatement is a statement as a worker sends it: its text and values,
// whether it reads rows (query) or changes them (exec), and how many rows an
// exec must change, or everything it was sent with is undone.
type sqlStatement struct {
	Kind          string            `json:"kind"`
	SQL           string            `json:"sql"`
	Args          []json.RawMessage `json:"args"`
	ExpectChanges *int64            `json:"expectChanges"`
	// Later is what a statement of kind "later" sets to be done, kept or
	// undone with the batch it is in (later.go).
	Later *laterAsked `json:"later"`
}

// appStatement is a statement ready to run.
type appStatement struct {
	text    string
	args    []any
	changes bool
	expects *int64
	// asked is what it sets to be done later as the worker sent it, and later
	// that as the app's file keeps it (later_asks.go), in place of all above.
	asked *laterAsked
	later *laterAsk
	// pointed says a later statement of the batch takes the number of the row this one puts in.
	pointed bool
}

// rowOf is a value a batch's statement takes from an earlier one, named by
// its number: the row that one put in.
type rowOf int

// sqlFailure is why nothing a leafen_sql call did was kept, as its worker is
// told: a sentence for whoever writes the app, and beside it, for the app to
// go by, the reason's name, the batch's statement that failed (none where no
// one statement did, as a rule the whole is held to at its end) and how many
// rows it changed where that was the reason.
type sqlFailure struct {
	Message   string `json:"error"`
	Reason    string `json:"reason"`
	Statement *int   `json:"statement,omitempty"`
	Changes   *int64 `json:"changes,omitempty"`
}

func (failure *sqlFailure) Error() string { return failure.Message }

// The reasons a leafen_sql call fails for.
const (
	failedRequest    = "request"    // not run: it isn't as leafen_sql takes it
	failedSQL        = "sql"        // the statement is wrong, or not allowed
	failedUnique     = "unique"     // what must be unique is there already
	failedConstraint = "constraint" // another rule of the tables' refused it
	failedChanges    = "changes"    // it changed other than expectChanges
	failedNoNewRow   = "no_new_row" // a later statement takes its new row's number, and it put none in
	failedTime       = "time"       // it ran past statementLimit, or its run ended first (ended)
	failedSize       = "size"       // it read more than an answer holds
	failedBusy       = "busy"       // its turn at the app's data didn't come
)

func failure(reason, format string, values ...any) *sqlFailure {
	return &sqlFailure{Message: fmt.Sprintf(format, values...), Reason: reason}
}

// asFailure is what failed as a worker is told it: with the reason of the
// failure it holds, the whole of its words.
func asFailure(err error) *sqlFailure {
	told := sqlFailure{Reason: failedSQL}
	if held := (*sqlFailure)(nil); errors.As(err, &held) {
		told = *held
	}
	told.Message = err.Error()
	return &told
}

// of is a failure told as that of one of a batch's statements, by its number.
func (failure *sqlFailure) of(statement int) *sqlFailure {
	failure.Statement = &statement
	return failure
}

// constraintReason is the reason's name for SQLite's code of what failed.
func constraintReason(code int32) string {
	switch {
	case code == sqlitelib.SQLITE_CONSTRAINT_UNIQUE, code == sqlitelib.SQLITE_CONSTRAINT_PRIMARYKEY, code == sqlitelib.SQLITE_CONSTRAINT_ROWID:
		return failedUnique
	case code&0xff == sqlitelib.SQLITE_CONSTRAINT:
		return failedConstraint
	}
	return failedSQL
}

// readSQL reads what a worker sent leafen_sql, everything that can be told
// wrong before any of it runs.
func readSQL(payload []byte) (statements []appStatement, batch bool, err error) {
	request := sqlStatement{}
	err = json.Unmarshal(payload, &request)
	if err == nil && request.Kind == "batch" {
		statements, err = readBatch(payload)
		return statements, true, err
	}
	if err != nil || strings.TrimSpace(request.SQL) == "" {
		return nil, false, failure(failedRequest, `leafen_sql takes {"sql": "…", "args": […], "kind": "query" or "exec"}, or {"kind": "batch", "statements": […]}`)
	}
	if request.Kind == "" {
		request.Kind = "query"
	}
	statement, err := request.read()
	if err != nil {
		return nil, false, err
	}
	for place, value := range statement.args {
		if _, points := value.(rowOf); points {
			return nil, false, failure(failedRequest, "args[%d] points at another statement, and only a batch has any", place)
		}
	}
	return []appStatement{statement}, false, nil
}

// readBatch reads a batch. What it doesn't know is refused rather than left
// out: a misspelled expectChanges would otherwise hold it to nothing.
func readBatch(payload []byte) ([]appStatement, error) {
	batch := struct {
		Kind       string         `json:"kind"`
		Statements []sqlStatement `json:"statements"`
	}{}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&batch); err != nil {
		return nil, failure(failedRequest, `a batch is {"kind": "batch", "statements": [{"kind": "exec" or "query", "sql": "…", "args": […], "expectChanges": n}, …]}: %s`, err)
	}
	if count := len(batch.Statements); count == 0 || count > maxBatch {
		return nil, failure(failedRequest, "a batch takes 1 to %d statements, and %d came", maxBatch, count)
	}
	statements := make([]appStatement, len(batch.Statements))
	for index, sent := range batch.Statements {
		statement, err := sent.read()
		if err != nil {
			return nil, asFailure(err).of(index)
		}
		for place, value := range statement.args {
			earlier, points := value.(rowOf)
			switch {
			case !points:
			case int(earlier) >= index:
				return nil, failure(failedRequest, "args[%d] points at statement %d: only a statement before this one, counted from 0, has a new row's number to take", place, earlier).of(index)
			case statements[earlier].asked != nil:
				return nil, failure(failedRequest, "args[%d] points at statement %d, which puts in no row of the app's", place, earlier).of(index)
			case !statements[earlier].changes:
				return nil, failure(failedRequest, "args[%d] points at statement %d, a query: only an exec's new row can be pointed at", place, earlier).of(index)
			default:
				statements[earlier].pointed = true
			}
		}
		statements[index] = statement
	}
	return statements, nil
}

// read reads one statement as it was sent.
func (sent sqlStatement) read() (appStatement, error) {
	if sent.Kind == "later" {
		if sent.Later == nil || sent.SQL != "" || len(sent.Args) > 0 || sent.ExpectChanges != nil {
			return appStatement{}, failure(failedRequest, `what is to be done later is {"kind": "later", "later": {"action", "id", "at", "input", "person"}}`)
		}
		return appStatement{asked: sent.Later}, nil
	}
	if sent.Kind != "query" && sent.Kind != "exec" {
		return appStatement{}, failure(failedRequest, `kind must be "query" or "exec"`)
	}
	if strings.TrimSpace(sent.SQL) == "" {
		return appStatement{}, failure(failedRequest, "there is no statement")
	}
	statement := appStatement{text: sent.SQL, args: make([]any, len(sent.Args)), changes: sent.Kind == "exec", expects: sent.ExpectChanges}
	if statement.expects != nil && !statement.changes {
		return appStatement{}, failure(failedRequest, "expectChanges goes with an exec: a query's changes aren't counted")
	}
	for place, raw := range sent.Args {
		value, err := argument(raw)
		if err != nil {
			return appStatement{}, failure(failedRequest, "args[%d] %s", place, err)
		}
		statement.args[place] = value
	}
	return statement, nil
}

// argument reads one of a statement's values.
func argument(raw json.RawMessage) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil && !errors.Is(err, io.EOF) {
		return nil, errors.New("doesn't read")
	}
	switch typed := value.(type) {
	case nil, string:
		return typed, nil
	case bool:
		if typed {
			return int64(1), nil
		}
		return int64(0), nil
	case json.Number:
		if !strings.ContainsAny(typed.String(), ".eE") {
			whole, err := strconv.ParseInt(typed.String(), 10, 64)
			if err != nil {
				return nil, errors.New("is past the 64 bits SQLite keeps an integer in: send it as a string")
			}
			return whole, nil
		}
		real, err := strconv.ParseFloat(typed.String(), 64)
		if err != nil || math.IsInf(real, 0) {
			return nil, errors.New("is past what a real holds")
		}
		return real, nil
	case map[string]any:
		if text, ok := typed["blob"].(string); ok && len(typed) == 1 {
			content, err := base64.StdEncoding.DecodeString(text)
			if err != nil {
				return nil, errors.New(`is a blob whose base64 doesn't read`)
			}
			return content, nil
		}
		if number, ok := typed["lastInsertId"].(json.Number); ok && len(typed) == 1 {
			statement, err := strconv.ParseUint(number.String(), 10, 31)
			if err != nil {
				return nil, errors.New(`must point at a statement by its number, counted from 0: {"lastInsertId": 0}`)
			}
			return rowOf(statement), nil
		}
	}
	return nil, errors.New(`must be a string, a number, true, false, null, {"blob": "<base64>"} or, in a batch, {"lastInsertId": <statement>}`)
}
