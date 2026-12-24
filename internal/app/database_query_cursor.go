package app

import (
	"bytes"
	"compress/flate"
	"container/list"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"strconv"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A query's pages are read one after another, and the database may change
// between two of them. A page goes on after the place its cursor keeps: the
// sort key its last row had, not where that row stands now, as a row given a
// later value meanwhile took the pages with it, and every row it passed was
// left out with nothing said. So a row nothing was done to comes once,
// whatever was done to the others; one whose own value moved it may come
// again or not at all, as it moved back or on.
//
// That holds while the order itself stands. A cursor names it: the query's
// sorts, filters and search as its view had them, and the options' order they
// sort by (databaseQueryTerms), and the natural order under them
// (databaseNaturalOrder.name). A view's order its rows were placed in anew
// since is read as it was (databaseNaturalOrdersKept). Anything else that
// changed refuses the cursor, and the refusal says to read the query from its
// beginning (databaseQueryCursorRefused).

type databaseQueryCursorState struct {
	Version     int    `json:"v"`
	Kind        string `json:"kind"`
	JobID       string `json:"jobId"`
	PrincipalID string `json:"principalId"`
	PageID      string `json:"pageId"`
	QueryHash   string `json:"queryHash"`
	Phase       string `json:"phase"`
	Progress    int    `json:"progress"`
	Terms       string `json:"terms,omitempty"`
	Options     []int  `json:"options,omitempty"`
	Order       string `json:"order,omitempty"`
	// SortKey is the last row's place: its sort key, packed
	// (packDatabaseQuerySortKey), or, of a page answered in the natural
	// order, what databaseNaturalOrderPlace keeps of it. KeyMark stands for a
	// sort key too long to carry (databaseQueryKeyMark).
	SortKey string `json:"sortKey,omitempty"`
	KeyMark string `json:"keyMark,omitempty"`
	RowID   string `json:"rowId,omitempty"`
	// From is the phase of the page before, in a cursor of the job that goes
	// on after it, until its results are read.
	From string `json:"from,omitempty"`
}

func encodeDatabaseQueryCursor(cursor databaseQueryCursorState) (string, error) {
	encoded, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	value := base64.RawURLEncoding.EncodeToString(encoded)
	if len(value) > maxDatabaseQueryCursorBytes {
		return "", errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	return value, nil
}

func decodeDatabaseQueryCursor(raw string) (databaseQueryCursorState, error) {
	cursor := databaseQueryCursorState{}
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxDatabaseQueryCursorBytes {
		return cursor, errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || json.Unmarshal(decoded, &cursor) != nil || cursor.Version != 1 ||
		cursor.Kind != "databaseQuery" || cursor.PrincipalID == "" || cursor.PageID == "" || cursor.QueryHash == "" ||
		cursor.Progress < 0 {
		return databaseQueryCursorState{}, errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	// A cursor of a query answered directly or evaluated whole names no job
	// and names its page's last row (database_query_direct.go).
	if (cursor.JobID == "") != cursor.jobless() || (cursor.jobless() && cursor.RowID == "") ||
		(!cursor.jobless() && cursor.Phase != "build" && cursor.Phase != "result") {
		return databaseQueryCursorState{}, errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	return cursor, nil
}

// jobless reports the cursor of a page answered without a job.
func (cursor databaseQueryCursorState) jobless() bool {
	return cursor.Phase == databaseQueryDirectPhase || cursor.Phase == databaseQueryEvaluatedPhase
}

// databaseQueryPageCursor is the cursor of a page answered without a job,
// its last row's place left to add.
func databaseQueryPageCursor(
	scope databaseQueryScope, job storedDatabaseQueryJob, context databaseQueryContext, plan databaseQueryPlan,
	phase string, progress int,
) databaseQueryCursorState {
	terms, options := databaseQueryTerms(plan, context, nil)
	return databaseQueryCursorState{
		Version: 1, Kind: "databaseQuery", PrincipalID: job.PrincipalID, PageID: job.PageID,
		QueryHash: scope.queryHash, Phase: phase, Progress: progress,
		Terms: terms, Options: options, Order: keepDatabaseNaturalOrder(context.NaturalOrder),
	}
}

// goingOn is the context a query goes on in after the page the cursor names,
// which was answered without a job: its rows in the natural order that page
// was given in. Refused when what the query goes by isn't what it was.
func (cursor databaseQueryCursorState) goingOn(
	context databaseQueryContext, plan databaseQueryPlan,
) (databaseQueryContext, error) {
	if !cursor.jobless() {
		return context, nil
	}
	order, kept := context.NaturalOrder.given(cursor.Order)
	terms, _ := databaseQueryTerms(plan, context, cursor.Options)
	if !kept || cursor.Terms != terms {
		return context, errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	context.NaturalOrder = order
	return context, nil
}

// databaseQueryJobCursor is the cursor a query's job begins with: its
// results go on after the place the page before kept, answered without a
// job. They are in the view's order as it is now, so a query begun in
// another is refused.
func databaseQueryJobCursor(
	app core.App, job storedDatabaseQueryJob, given databaseQueryCursorState, input databaseQueryRequest, contexts *databaseQueryContextMemo,
) (databaseQueryCursorState, error) {
	cursor := databaseQueryCursorState{
		Version: 1, Kind: "databaseQuery", JobID: job.ID,
		PrincipalID: job.PrincipalID, PageID: job.PageID, QueryHash: job.QueryHash,
		Phase: "build", Progress: job.Scanned,
	}
	if !given.jobless() {
		return cursor, nil
	}
	context, err := contexts.load(app, job)
	if err != nil {
		return cursor, err
	}
	plan, err := compileDatabaseQueryPlan(databaseQueryJobPlanInput(job, input), context)
	if err != nil {
		return cursor, err
	}
	if _, err := given.goingOn(context, plan); err != nil || given.Order != context.NaturalOrder.name() {
		return cursor, errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	cursor.From, cursor.Order, cursor.RowID = given.Phase, given.Order, given.RowID
	cursor.SortKey, cursor.KeyMark = given.SortKey, given.KeyMark
	return cursor, nil
}

// inResults is the job's cursor after a row of its results, which stay as
// they are: the row says where.
func (cursor databaseQueryCursorState) inResults(rowID string) databaseQueryCursorState {
	cursor.Phase, cursor.RowID = "result", rowID
	cursor.From, cursor.Order, cursor.SortKey, cursor.KeyMark = "", "", "", ""
	return cursor
}

// resultsAfter is the sort key a job's results go on after, empty for a
// cursor whose row says where.
func (cursor databaseQueryCursorState) resultsAfter() (string, error) {
	if cursor.From != databaseQueryDirectPhase {
		return unpackDatabaseQuerySortKey(cursor.SortKey)
	}
	place, ok := databaseNaturalOrderPlaceKept(cursor)
	if !ok {
		return "", errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	return place.sortKey(), nil
}

const (
	// databaseQueryCursorSortKeyBytes is the longest packed sort key a cursor
	// carries, some two hundred characters of text; past it the cursor
	// carries its mark (databaseQueryKeyMark), and goes on after its row while
	// the row still has that key.
	databaseQueryCursorSortKeyBytes = 1024
	// databaseQuerySortKeyBytes is the longest sort key packed or unpacked.
	databaseQuerySortKeyBytes = 1 << 20
)

// packDatabaseQuerySortKey is a sort key as a cursor carries it. A key
// writes each byte it sorts by in seventeen characters, most of them zeros:
// ten letters took more than a cursor has room for.
func packDatabaseQuerySortKey(sortKey string) (string, bool) {
	if len(sortKey) > databaseQuerySortKeyBytes {
		return "", false
	}
	var packed bytes.Buffer
	writer, err := flate.NewWriter(&packed, flate.BestCompression)
	if err != nil {
		return "", false
	}
	_, written := writer.Write([]byte(sortKey))
	if closed := writer.Close(); written != nil || closed != nil {
		return "", false
	}
	text := base64.RawURLEncoding.EncodeToString(packed.Bytes())
	return text, len(text) <= databaseQueryCursorSortKeyBytes
}

func unpackDatabaseQuerySortKey(text string) (string, error) {
	if text == "" {
		return "", nil
	}
	packed, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return "", errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	sortKey, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(packed)), databaseQuerySortKeyBytes+1))
	if err != nil || len(sortKey) > databaseQuerySortKeyBytes {
		return "", errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	return string(sortKey), nil
}

// databaseQueryTerms marks what a query's pages go by besides its rows'
// values: its sorts, filters and search, its view's own among them, and the
// order of the options its sorts place rows by. With it comes how many
// options each such sort had: a cursor's are read again as many (had), as an
// option added since comes after them and moves no row.
func databaseQueryTerms(plan databaseQueryPlan, context databaseQueryContext, had []int) (string, []int) {
	sorted, counts := make([][]string, 0, len(plan.Sorts)), []int{}
	for _, sort := range plan.Sorts {
		property := context.PropertiesByID[sort.PropertyID]
		by := []string{sort.PropertyID, sort.Direction, property.Type}
		switch property.Type {
		case graphValueTypeSelect, graphValueTypeStatus, graphValueTypeMultiSelect:
			options := databaseQueryParsedPropertyConfig(property).Options
			if at := len(counts); at < len(had) && had[at] >= 0 && had[at] < len(options) {
				options = options[:had[at]]
			}
			for _, option := range options {
				by = append(by, option.ID)
			}
			counts = append(counts, len(options))
		}
		sorted = append(sorted, by)
	}
	encoded, _ := json.Marshal(struct {
		Sorts  [][]string
		Filter *databaseQueryFilterGroup
		Search string
	}{sorted, plan.FilterGroup, plan.Search})
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:16]), counts
}

// databaseQueryKeyHash stands for a sort key: a row with the same hash has
// the same key. A cursor carries it as its mark.
func databaseQueryKeyHash(sortKey string) uint64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(sortKey))
	return hash.Sum64()
}

func databaseQueryKeyMark(hash uint64) string { return strconv.FormatUint(hash, 16) }

// databaseNaturalOrderPositionName is what a cursor calls the order by the
// rows' positions, whose mode is empty.
const databaseNaturalOrderPositionName = "position"

// name is what a cursor calls the order: its mode, and for a view's placed
// rows the order they are in.
func (order databaseNaturalOrder) name() string {
	switch order.Mode {
	case databaseNaturalOrderPosition:
		return databaseNaturalOrderPositionName
	case databaseNaturalOrderPlaced:
		hash := sha256.New()
		for _, id := range order.Order {
			fmt.Fprintf(hash, "%s\x00", id)
		}
		return databaseNaturalOrderPlaced + ":" + hex.EncodeToString(hash.Sum(nil)[:16])
	}
	return order.Mode
}

// given is the order a page's cursor calls name: this one, one every
// database has, or a view's from before its rows were placed anew.
func (order databaseNaturalOrder) given(name string) (databaseNaturalOrder, bool) {
	switch name {
	case order.name():
		return order, true
	case databaseNaturalOrderNewest:
		return databaseNaturalOrder{Mode: databaseNaturalOrderNewest}, true
	case databaseNaturalOrderPositionName:
		return databaseNaturalOrder{}, true
	}
	databaseNaturalOrdersKept.Lock()
	defer databaseNaturalOrdersKept.Unlock()
	element, ok := databaseNaturalOrdersKept.entries[name]
	if !ok {
		return databaseNaturalOrder{}, false
	}
	databaseNaturalOrdersKept.order.MoveToFront(element)
	return databaseNaturalOrderOf(element.Value.(keptDatabaseNaturalOrder).ids), true
}

// databaseNaturalOrdersBytes is how much the orders kept for queries being
// read take together, one a quarter at most: past it the one read least
// lately goes, and a query going on in it is refused if its view's order has
// changed.
const databaseNaturalOrdersBytes = 32 << 20

type keptDatabaseNaturalOrder struct {
	name  string
	ids   []string
	bytes int
}

// databaseNaturalOrdersKept are the orders views placed their rows in that
// queries' cursors name, the one read last first.
var databaseNaturalOrdersKept = struct {
	sync.Mutex
	entries map[string]*list.Element
	order   *list.List
	bytes   int
}{entries: map[string]*list.Element{}, order: list.New()}

// keepDatabaseNaturalOrder keeps a view's placed rows' order for the pages
// after, and names the order.
func keepDatabaseNaturalOrder(order databaseNaturalOrder) string {
	name := order.name()
	if order.Mode != databaseNaturalOrderPlaced {
		return name
	}
	kept := keptDatabaseNaturalOrder{name: name, ids: order.Order}
	for _, id := range kept.ids {
		kept.bytes += len(id) + 16
	}
	databaseNaturalOrdersKept.Lock()
	defer databaseNaturalOrdersKept.Unlock()
	if element, ok := databaseNaturalOrdersKept.entries[name]; ok {
		databaseNaturalOrdersKept.order.MoveToFront(element)
		return name
	}
	if kept.bytes > databaseNaturalOrdersBytes/4 {
		return name
	}
	databaseNaturalOrdersKept.entries[name] = databaseNaturalOrdersKept.order.PushFront(kept)
	databaseNaturalOrdersKept.bytes += kept.bytes
	for databaseNaturalOrdersKept.bytes > databaseNaturalOrdersBytes {
		oldest := databaseNaturalOrdersKept.order.Back()
		gone := databaseNaturalOrdersKept.order.Remove(oldest).(keptDatabaseNaturalOrder)
		delete(databaseNaturalOrdersKept.entries, gone.name)
		databaseNaturalOrdersKept.bytes -= gone.bytes
	}
	return name
}
