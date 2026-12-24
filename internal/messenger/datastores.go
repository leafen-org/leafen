package messenger

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A server-run app's datastores, as the Web API's apps.datastore.* keep them:
// the tables its manifest names (datastores), each item an object of the
// table's attributes under its primary key. Its bot's token calls them
// (datastore:read, datastore:write); a person's token of it, or a configuration
// token of someone who looks after it, names the app (app_id). An app whose
// functions run on its own computer keeps none here: app_not_hosted.

const (
	// mostItemBytes is the most an item is, as DynamoDB's.
	mostItemBytes = 400 << 10
	// mostBulk is the most items a bulk call names.
	mostBulk = 25
	// mostPage is the most items a page of a query reads, 100 unless asked,
	// and pageBytesRead how much of them: one page is never more than about
	// that, whatever its items hold.
	mostPage      = 1000
	pageBytesRead = 1 << 20
)

func (w *web) registerDatastores(api *slackapi.API) {
	// Each says what a step's code asked in its app's activity (datastore_activity.go).
	api.Handle(appsDatastorePutMethod, changing(w.datastoreSays("put", false, w.datastorePut(false))))
	api.Handle(appsDatastoreUpdateMethod, changing(w.datastoreSays("update", false, w.datastorePut(true))))
	api.Handle(appsDatastoreBulkPutMethod, changing(w.datastoreSays("batch-put", true, w.datastoreBulkPut)))
	api.Handle(appsDatastoreGetMethod, reading(w.datastoreSays("get", false, w.datastoreGet)))
	api.Handle(appsDatastoreBulkGetMethod, reading(w.datastoreSays("get", true, w.datastoreBulkGet)))
	api.Handle(appsDatastoreDeleteMethod, changing(w.datastoreSays("del", false, w.datastoreDelete)))
	api.Handle(appsDatastoreBulkDeleteMethod, changing(w.datastoreSays("del", true, w.datastoreBulkDelete)))
	api.Handle(appsDatastoreQueryMethod, reading(w.datastoreSays("query", false, w.datastoreQuery(false))))
	api.Handle(appsDatastoreCountMethod, reading(w.datastoreSays("count", false, w.datastoreQuery(true))))
}

// datastoreAt is the datastore a call names, of the app it is for.
type datastoreAt struct {
	me    caller
	app   string
	name  string
	table appdoc.Datastore
}

// datastoreError is Slack's datastore_error, with what went wrong.
func datastoreError(code, message, pointer string) error {
	return &slackapi.Error{Code: "datastore_error", Errors: []map[string]any{{"code": code, "message": message, "pointer": pointer}}}
}

func (w *web) datastoreOf(ctx context.Context, call *slackapi.Call) (datastoreAt, error) {
	at := datastoreAt{name: arg(call, "datastore")}
	var manifest appdoc.Manifest
	switch {
	case call.Token != nil && call.Token.Config:
		me, app, read, err := w.app(ctx, call)
		if err != nil {
			return at, err
		}
		at.me, at.app, manifest = me, app.ID, read
	default:
		me, err := appMe(call)
		if err != nil {
			return at, err
		}
		// A person's token names its app.
		if id := arg(call, "app_id"); me.bot == "" && id != me.app || id != "" && id != me.app {
			return at, slackapi.Refuse("invalid_app_id")
		}
		app, err := me.data.AppByID(ctx, me.app)
		if err != nil {
			return at, found(err, "invalid_app_id")
		}
		if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
			return at, err
		}
		at.me, at.app = me, app.ID
	}
	if !manifest.Hosted() {
		return at, slackapi.Refuse("app_not_hosted")
	}
	table, ok := manifest.Datastores[at.name]
	if !ok {
		return at, datastoreError("datastore_config_not_found", "The datastore configuration could not be found", "/datastores")
	}
	at.table = table
	return at, nil
}

// key is an item's primary key as it is kept.
func key(value any) (string, bool) {
	switch one := value.(type) {
	case string:
		return one, one != ""
	case float64:
		return strconv.FormatFloat(one, 'f', -1, 64), true
	}
	return "", false
}

// alive says whether an item hasn't run out (time_to_live_attribute).
func (at datastoreAt) alive(item map[string]any, now time.Time) bool {
	if at.table.TTL == "" {
		return true
	}
	when, ok := numeric(item[at.table.TTL])
	return !ok || when > float64(now.Unix())
}

// checked is an item as it may be kept, and its key; a refusal for one that
// isn't.
func (at datastoreAt) checked(item map[string]any) (string, string, error) {
	id, ok := key(item[at.table.PrimaryKey])
	if !ok {
		return "", "", datastoreError("primary_key_missing", "The item has no "+at.table.PrimaryKey, "/item/"+at.table.PrimaryKey)
	}
	for name := range item {
		if _, known := at.table.Attributes[name]; !known {
			return "", "", datastoreError("invalid_attribute", "The datastore has no attribute "+name, "/item/"+name)
		}
	}
	kept, err := json.Marshal(item)
	if err != nil {
		return "", "", err
	}
	if len(kept) > mostItemBytes {
		return "", "", datastoreError("item_too_large", "The item is larger than 400 KB", "/item")
	}
	return id, string(kept), nil
}

func (w *web) datastorePut(update bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		at, err := w.datastoreOf(ctx, call)
		if err != nil {
			return nil, err
		}
		item := map[string]any{}
		if given, err := structured(call, "item", &item); err != nil || !given {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		now := w.now()
		err = at.me.data.Write(ctx, func(writer *store.Writer) error {
			if update {
				// What the item had stays, what is given changes.
				if id, ok := key(item[at.table.PrimaryKey]); ok {
					if was, err := writer.DatastoreItemOf(at.app, at.name, id); err == nil {
						before := map[string]any{}
						if json.Unmarshal([]byte(was.Item), &before) == nil && at.alive(before, now) {
							for name, value := range item {
								before[name] = value
							}
							item = before
						}
					} else if err != store.ErrNotFound {
						return err
					}
				}
			}
			return at.keep(writer, []map[string]any{item}, now)
		})
		if err != nil {
			return nil, err
		}
		return slackapi.Answer(datastoreItemAnswer{Datastore: at.name, Item: item}), nil
	}
}

// keep writes items, the datastore named as the manifest says it now.
func (at datastoreAt) keep(writer *store.Writer, items []map[string]any, now time.Time) error {
	attributes, err := json.Marshal(at.table.Attributes)
	if err != nil {
		return err
	}
	if err := writer.NameDatastore(at.app, at.name, at.table.PrimaryKey, string(attributes)); err != nil {
		return err
	}
	for _, item := range items {
		id, kept, err := at.checked(item)
		if err != nil {
			return err
		}
		if err := writer.PutDatastoreItem(at.app, at.name, store.DatastoreItem{ID: id, Item: kept}, now); err != nil {
			return err
		}
	}
	return nil
}

func (w *web) datastoreBulkPut(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	at, err := w.datastoreOf(ctx, call)
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	if given, err := structured(call, "items", &items); err != nil || !given || len(items) == 0 || len(items) > mostBulk {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// Each item is kept or not by itself: those that can't be are answered.
	failed := []map[string]any{}
	err = at.me.data.Write(ctx, func(writer *store.Writer) error {
		for _, item := range items {
			if _, _, err := at.checked(item); err != nil {
				failed = append(failed, item)
				continue
			}
			if err := at.keep(writer, []map[string]any{item}, w.now()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	answer := slackapi.Answer(datastoreBulkPutAnswer{Datastore: at.name, FailedItems: failed})
	if len(failed) > 0 {
		return answer, slackapi.Refuse("partial_failure")
	}
	return answer, nil
}

// itemKeys are the keys a call names: a list, or words parted by commas.
func itemKeys(call *slackapi.Call, name string) ([]string, error) {
	given := []any{}
	if ok, err := structured(call, name, &given); err != nil || !ok {
		words, err := names(call, name)
		return words, err
	}
	list := []string{}
	for _, one := range given {
		if id, ok := key(one); ok {
			list = append(list, id)
		}
	}
	return list, nil
}

// read is the items of keys that are there and haven't run out, by key.
func (at datastoreAt) read(ctx context.Context, keys []string, now time.Time) (map[string]map[string]any, error) {
	kept, err := at.me.data.DatastoreItems(ctx, at.app, at.name, keys)
	if err != nil {
		return nil, err
	}
	items := map[string]map[string]any{}
	for id, one := range kept {
		item := map[string]any{}
		if json.Unmarshal([]byte(one.Item), &item) == nil && at.alive(item, now) {
			items[id] = item
		}
	}
	return items, nil
}

func (w *web) datastoreGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	at, err := w.datastoreOf(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "id")
	items, err := at.read(ctx, []string{id}, w.now())
	if err != nil {
		return nil, err
	}
	// One that isn't there is an empty item, as the Web API answers it.
	item, ok := items[id]
	if !ok {
		return slackapi.Answer(datastoreItemAnswer{Item: map[string]any{}}), nil
	}
	return slackapi.Answer(datastoreItemAnswer{Datastore: at.name, Item: item}), nil
}

func (w *web) datastoreBulkGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	at, err := w.datastoreOf(ctx, call)
	if err != nil {
		return nil, err
	}
	keys, err := itemKeys(call, "ids")
	if err != nil || len(keys) == 0 || len(keys) > mostBulk {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	found, err := at.read(ctx, keys, w.now())
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, id := range keys {
		if item, ok := found[id]; ok {
			items = append(items, item)
		}
	}
	return slackapi.Answer(datastoreBulkGetAnswer{Datastore: at.name, Items: items, FailedItems: []map[string]any{}}), nil
}

func (w *web) datastoreDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	at, err := w.datastoreOf(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "id")
	if err := at.me.data.Write(ctx, func(writer *store.Writer) error {
		_, err := writer.DeleteDatastoreItems(at.app, at.name, []string{id})
		return err
	}); err != nil {
		return nil, err
	}
	return slackapi.Answer(datastoreNamed{Datastore: at.name}), nil
}

func (w *web) datastoreBulkDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	at, err := w.datastoreOf(ctx, call)
	if err != nil {
		return nil, err
	}
	keys, err := itemKeys(call, "ids")
	if err != nil || len(keys) == 0 || len(keys) > mostBulk {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if err := at.me.data.Write(ctx, func(writer *store.Writer) error {
		_, err := writer.DeleteDatastoreItems(at.app, at.name, keys)
		return err
	}); err != nil {
		return nil, err
	}
	// The keys that failed to go: none, a key not there being gone already.
	return slackapi.Answer(datastoreBulkDeleteAnswer{Datastore: at.name, IDs: []string{}}), nil
}

// datastoreQuery reads a page of items and keeps those its filter keeps; count
// reads every page and says how many.
func (w *web) datastoreQuery(count bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		at, err := w.datastoreOf(ctx, call)
		if err != nil {
			return nil, err
		}
		names, values := map[string]any{}, map[string]any{}
		if _, err := structured(call, "expression_attributes", &names); err != nil {
			return nil, err
		}
		if _, err := structured(call, "expression_values", &values); err != nil {
			return nil, err
		}
		keeps, err := parseFilter(arg(call, "expression"), names, values)
		if err != nil {
			return nil, datastoreError("invalid_expression", err.Error(), "/expression")
		}
		most := 100
		if given, err := strconv.Atoi(arg(call, "limit")); err == nil && given > 0 {
			most = min(given, mostPage)
		}
		after := ""
		if cursor := arg(call, "cursor"); cursor != "" && !count {
			raw, err := base64.RawURLEncoding.DecodeString(cursor)
			if err != nil {
				return nil, slackapi.Refuse("invalid_cursor")
			}
			after = string(raw)
		}
		// Nothing to look at in the items: how many there are is all.
		if count && strings.TrimSpace(arg(call, "expression")) == "" && at.table.TTL == "" {
			total, err := at.me.data.DatastoreSize(ctx, at.app, at.name)
			if err != nil {
				return nil, err
			}
			return slackapi.Answer(datastoreCountAnswer{Datastore: at.name, Count: total}), nil
		}
		now, items, total := w.now(), []map[string]any{}, 0
		for {
			page, more, err := at.me.data.DatastorePage(ctx, at.app, at.name, after, most, pageBytesRead)
			if err != nil {
				return nil, err
			}
			for _, one := range page {
				item := map[string]any{}
				if json.Unmarshal([]byte(one.Item), &item) != nil || !at.alive(item, now) || !keeps(item) {
					continue
				}
				total++
				if !count {
					items = append(items, item)
				}
			}
			if len(page) > 0 {
				after = page[len(page)-1].ID
			}
			if !more {
				after = ""
			}
			if !count || after == "" {
				break
			}
		}
		if count {
			return slackapi.Answer(datastoreCountAnswer{Datastore: at.name, Count: total}), nil
		}
		next := ""
		if after != "" {
			next = base64.RawURLEncoding.EncodeToString([]byte(after))
		}
		return slackapi.Answer(datastoreQueryAnswer{Datastore: at.name, Items: items, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
	}
}
