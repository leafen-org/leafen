package messenger

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What an app's activity says of what its functions asked of its
// datastores, as Slack's apps.activities.list: each request done
// (datastore_request_result) — of a step's code, by the step's token, in the
// step's run — its kind, its datastore, and what it was of: the item's key,
// the keys, or the query. A request refused, or one by a person's or the
// CLI's token, says nothing.

// datastoreSays answers a datastore's method and, where it was done, says
// so in the app's activity: its request, as the line names it — get and del
// of one key or many.
func (w *web) datastoreSays(request string, many bool, run func(context.Context, *slackapi.Call) (slackapi.Result, error)) func(context.Context,
	*slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		answer, err := run(ctx, call)
		if err == nil {
			w.datastoreSaid(ctx, call, request, many)
		}
		return answer, err
	}
}

// datastoreSaid keeps a line of a request a step's code made of its app's
// datastore.
func (w *web) datastoreSaid(ctx context.Context, call *slackapi.Call, request string, many bool) {
	me, err := appMe(call)
	if err != nil || me.function == "" {
		return
	}
	at, err := w.datastoreOf(ctx, call)
	if err != nil {
		return
	}
	doing, err := me.data.FunctionRunByID(ctx, me.function)
	if err != nil || doing.App != at.app {
		return
	}
	table, details := datastoreID(at.app, at.name), ""
	switch {
	case request == "batch-put":
		details = me.workspace.ID + "_" + at.app + "_" + table
	case request == "query" || request == "count":
		details = datastoreQueried(call, request == "query")
	case many:
		keys, _ := itemKeys(call, "ids")
		details = "ids: " + strings.Join(keys, ",")
	case request == "put" || request == "update":
		item := map[string]any{}
		_, _ = structured(call, "item", &item)
		id, _ := key(item[at.table.PrimaryKey])
		details = "id: " + id
	default:
		details = "id: " + arg(call, "id")
	}
	line := store.StepLine{Kind: "datastore_request_result", Level: "info", Trace: "Tr" + doing.Run, Component: table, At: w.now().UnixMicro(),
		Payload: map[string]any{"details": details, "request_type": request, "datastore_name": at.name}}
	_ = me.data.Write(context.WithoutCancel(ctx), func(writer *store.Writer) error { return writer.AddAppStepLine(at.app, line) })
}

// datastoreID is the number a datastore of an app is known by in its activity:
// fourteen digits, the same for as long as it is there.
func datastoreID(app, name string) string {
	sum := sha256.Sum256([]byte(app + "\x00" + name))
	return strconv.FormatUint(binary.BigEndian.Uint64(sum[:8])%90_000_000_000_000+10_000_000_000_000, 10)
}

// datastoreQueried is a query as its line says it, in one order: its
// expression, the names and values it uses, and, of a query, how many it reads
// and from where.
func datastoreQueried(call *slackapi.Call, query bool) string {
	names, values := map[string]any{}, map[string]any{}
	_, _ = structured(call, "expression_attributes", &names)
	_, _ = structured(call, "expression_values", &values)
	type part struct {
		name  string
		value any
	}
	parts := []part{{"expression", arg(call, "expression")}, {"expression_attributes", names}, {"expression_values", values}}
	if query {
		most := 100
		if given, err := strconv.Atoi(arg(call, "limit")); err == nil && given > 0 {
			most = given
		}
		parts = append(parts, part{"limit", most}, part{"cursor", arg(call, "cursor")})
	}
	var said bytes.Buffer
	encoder := json.NewEncoder(&said)
	encoder.SetEscapeHTML(false)
	said.WriteByte('{')
	for at, one := range parts {
		if at > 0 {
			said.WriteByte(',')
		}
		for half, value := range []any{one.name, one.value} {
			_ = encoder.Encode(value)
			// The encoder ends each value with a new line.
			said.Truncate(said.Len() - 1)
			if half == 0 {
				said.WriteByte(':')
			}
		}
	}
	said.WriteByte('}')
	return said.String()
}
