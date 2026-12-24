package messenger

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Work Objects, as the Web API has them: an app's unfurl carries an entity of
// its own system (a file, a task, an incident, a content item, a calendar event
// or an item) — its title, fields and actions — and pressed, its details open
// beside the conversation, filled by the app: the screen asks (entities.open,
// the messenger's own), the app hears entity_details_requested and answers
// entity.presentDetails; its comments likewise (entity_comments_requested,
// entity.presentComments), a comment posted, edited or deleted is told the app
// as a view_submission or block_actions and answered with
// entity.acknowledgeCommentAction; its fields edited are a view_submission of
// work-object-edit, and its actions' presses block_actions. The messenger keeps
// none of the app's comments.

var entityTypes = map[string]bool{"slack#/entities/file": true, "slack#/entities/task": true, "slack#/entities/incident": true,
	"slack#/entities/content_item": true, "slack#/entities/calendar_event": true, "slack#/entities/item": true}

// entityAsk is what a trigger the screen made for an entity was for: whose
// screen asked, under which request, and the entity's place.
type entityAsk struct {
	account, request          string
	channel, ts, link, entity string
	expires                   time.Time
}

var entityAsks = struct {
	mu  sync.Mutex
	all map[string]entityAsk
}{all: map[string]entityAsk{}}

func keepEntityAsk(trigger string, ask entityAsk) {
	entityAsks.mu.Lock()
	defer entityAsks.mu.Unlock()
	now := time.Now()
	for key, old := range entityAsks.all {
		if now.After(old.expires) {
			delete(entityAsks.all, key)
		}
	}
	ask.expires = now.Add(triggerLife)
	entityAsks.all[trigger] = ask
}

func entityAskOf(trigger string) (entityAsk, bool) {
	entityAsks.mu.Lock()
	defer entityAsks.mu.Unlock()
	ask, ok := entityAsks.all[trigger]
	return ask, ok
}

func (w *web) registerEntities(api *slackapi.API) {
	api.Handle("entity.presentDetails", changing(w.entityAnswer("entity_details")))
	api.Handle("entity.presentComments", changing(w.entityAnswer("entity_comments")))
	api.Handle("entity.acknowledgeCommentAction", changing(w.entityAnswer("entity_comment_done")))
	api.Handle("entities.open", changing(w.entitiesAsk("entity_details_requested")))
	api.Handle("entities.comments", changing(w.entitiesAsk("entity_comments_requested")))
	api.Handle("entities.comment", changing(w.entitiesComment))
	api.Handle("entities.edit", changing(w.entitiesEdit))
	api.Handle("entities.act", changing(w.entitiesAct))
}

// checkEntity says whether an app's entity is one the Web API takes.
func checkEntity(entity map[string]any) bool {
	kind, _ := entity["entity_type"].(string)
	ref, _ := entity["external_ref"].(map[string]any)
	id, _ := ref["id"].(string)
	payload, _ := entity["entity_payload"].(map[string]any)
	attributes, _ := payload["attributes"].(map[string]any)
	title, _ := attributes["title"].(map[string]any)
	words, _ := title["text"].(string)
	return entityTypes[kind] && id != "" && strings.TrimSpace(words) != "" && entityShaped(entity)
}

// unfurlEntities are the cards chat.unfurl's metadata gives, by the link
// each unfurls.
func unfurlEntities(call *slackapi.Call) (map[string]map[string]any, error) {
	var metadata struct {
		Entities []map[string]any `json:"entities"`
	}
	if given, err := structured(call, "metadata", &metadata); err != nil {
		return nil, slackapi.Refuse("invalid_metadata")
	} else if !given {
		return nil, nil
	}
	cards := map[string]map[string]any{}
	for _, entity := range metadata.Entities {
		link, _ := entity["app_unfurl_url"].(string)
		if link == "" || !checkEntity(entity) {
			return nil, slackapi.Refuse("invalid_metadata")
		}
		cards[link] = map[string]any{"entity": entity}
	}
	return cards, nil
}

// entityCard is an entity on a message the caller reads, by the link it
// unfurls, and the app that put it.
func (w *web) entityCard(ctx context.Context, me caller, call *slackapi.Call) (store.Channel, store.Stored, map[string]any, heardBy, error) {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return channel, store.Stored{}, nil, heardBy{}, err
	}
	if !channel.IsMember && channel.Kind != "public" {
		return channel, store.Stored{}, nil, heardBy{}, slackapi.Refuse("channel_not_found")
	}
	ts, ok := store.ParseTS(arg(call, "ts"))
	if !ok {
		return channel, store.Stored{}, nil, heardBy{}, slackapi.Refuse("invalid_ts")
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil || message.Deleted {
		return channel, message, nil, heardBy{}, slackapi.Refuse("message_not_found")
	}
	card := unfurlsOf(message.Attachments)[arg(call, "url")]
	if card == nil || card["entity"] == nil {
		return channel, message, nil, heardBy{}, slackapi.Refuse("entity_not_found")
	}
	app, _ := card["app_id"].(string)
	one, err := w.used(ctx, me, app)
	return channel, message, card, one, err
}

// entitiesAsk has the app of an entity fill its details or its comments, as
// the screen asks: answered with the entity as it was unfurled, and whether
// the app was asked (its answer comes on the live line, by request).
func (w *web) entitiesAsk(kind string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, err
		}
		channel, message, card, one, err := w.entityCard(ctx, me, call)
		if err != nil {
			return nil, err
		}
		entity, _ := card["entity"].(map[string]any)
		asked := false
		if hears, _ := one.manifest.Hears(kind); hears && one.installation.BotUser != 0 {
			trigger := w.apps.newTrigger(trigger{user: me.user.PK, account: me.account.UserID, installation: one.installation.ID})
			link := arg(call, "url")
			entityURL, _ := entity["url"].(string)
			keepEntityAsk(trigger, entityAsk{account: me.account.UserID, request: arg(call, "request"), channel: channel.ID, ts: store.TS(message.TS), link: link, entity: entityURL})
			now := store.TS(w.now().UnixMicro())
			event := realtime.Event{"type": kind, "user": me.user.ID, "external_ref": entity["external_ref"], "entity_url": entityURL,
				"link": map[string]any{"url": link, "domain": hostOf(link)}, "app_unfurl_url": link, "event_ts": now, "trigger_id": trigger,
				"user_locale": w.callerLocale(ctx, me), "channel": channel.ID, "message_ts": store.TS(message.TS)}
			if message.ThreadTS != 0 {
				event["thread_ts"] = store.TS(message.ThreadTS)
			}
			if kind == "entity_comments_requested" {
				event["cursor"], event["limit"] = arg(call, "cursor"), 100
				if root := arg(call, "thread_root_id"); root != "" {
					event["thread_root_id"] = root
				}
				delete(event, "user_locale")
			}
			w.apps.tell(ctx, one, event, one.bot.ID, true)
			asked = true
		}
		return slackapi.Result{"entity": entity, "app": map[string]any{"id": one.app.ID, "name": one.app.Name}, "asked": asked}, nil
	}
}

func hostOf(link string) string {
	if parsed, err := url.Parse(link); err == nil {
		return parsed.Hostname()
	}
	return ""
}

// callerLocale is the caller's language as an IETF tag, as Slack's
// user_locale says it.
func (w *web) callerLocale(ctx context.Context, me caller) string {
	if w.callerLanguage(ctx, me) == "ko" {
		return "ko-KR"
	}
	return "en-US"
}

// entityAnswer is an app's answer to what a person's screen asked of an
// entity, put on that screen by the request it asked under.
func (w *web) entityAnswer(kind string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := appMe(call)
		if err != nil {
			return nil, err
		}
		one, err := w.used(ctx, me, me.app)
		if err != nil {
			return nil, err
		}
		id := arg(call, "trigger_id")
		if id == "" {
			return nil, slackapi.Refuse("missing_argument")
		}
		ask, known := entityAskOf(id)
		if _, err := w.apps.takeTrigger(id, one.installation.ID); err != nil || !known {
			return nil, slackapi.Refuse("invalid_trigger_id")
		}
		event := realtime.Event{"type": kind, "request": ask.request, "channel": ask.channel, "ts": ask.ts, "url": ask.link}
		switch kind {
		case "entity_details":
			var metadata map[string]any
			if given, err := structured(call, "metadata", &metadata); err != nil {
				return nil, slackapi.Refuse("invalid_metadata")
			} else if given {
				if url, _ := metadata["url"].(string); url != "" && ask.entity != "" && url != ask.entity {
					return nil, slackapi.Refuse("entity_metadata_does_not_match_trigger")
				}
				if !entityShaped(metadata) {
					return nil, slackapi.Refuse("invalid_metadata")
				}
				event["metadata"] = metadata
			}
			var failed map[string]any
			if _, err := structured(call, "error", &failed); err != nil || !shaped(failed, &struct {
				Status  string `json:"status"`
				Title   string `json:"custom_title"`
				Message string `json:"custom_message"`
			}{}) {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			if failed != nil {
				event["error"] = failed
			}
			if flag(call, "user_auth_required") {
				address := arg(call, "user_auth_url")
				if address == "" {
					return nil, slackapi.Refuse("user_auth_url_missing")
				}
				event["user_auth_url"] = address
			}
		case "entity_comments":
			var comments []map[string]any
			if given, err := structured(call, "comments", &comments); err != nil || !given || len(comments) > 100 || !commentsShaped(comments...) {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			deleting := arg(call, "delete_action_id")
			for _, comment := range comments {
				if comment["can_delete"] == true && deleting == "" {
					return nil, slackapi.Refuse("missing_delete_action_id")
				}
			}
			event["comments"], event["cursor"], event["can_post_comment"], event["delete_action_id"] = comments, arg(call, "cursor"), flag(call, "can_post_comment"), deleting
		case "entity_comment_done":
			var comment map[string]any
			if _, err := structured(call, "comment", &comment); err != nil || comment != nil && !commentsShaped(comment) {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			if comment != nil && arg(call, "error") != "" {
				return nil, slackapi.Refuse("invalid_action")
			}
			event["comment"], event["error"] = comment, arg(call, "error")
		}
		w.live.Send([]string{ask.account}, event)
		return slackapi.Result{}, nil
	}
}

// entityInteraction is what an app is told someone did with one of its
// entities, its trigger kept for the answer to come back to their screen.
func (w *web) entityInteraction(ctx context.Context, me caller, call *slackapi.Call, kind string) (map[string]any, heardBy, map[string]any, error) {
	channel, message, card, one, err := w.entityCard(ctx, me, call)
	if err != nil {
		return nil, one, nil, err
	}
	entity, _ := card["entity"].(map[string]any)
	payload := w.interaction(me, one, kind, "", call)
	entityURL, _ := entity["url"].(string)
	keepEntityAsk(payload["trigger_id"].(string), entityAsk{account: me.account.UserID, request: arg(call, "request"), channel: channel.ID,
		ts: store.TS(message.TS), link: arg(call, "url"), entity: entityURL})
	return payload, one, entity, nil
}

// entitiesComment posts, edits or deletes a comment of an entity, as the
// app's comments are: told it, which answers acknowledgeCommentAction.
func (w *web) entitiesComment(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	kind := "view_submission"
	if arg(call, "delete") != "" {
		kind = "block_actions"
	}
	payload, one, entity, err := w.entityInteraction(ctx, me, call, kind)
	if err != nil {
		return nil, err
	}
	place := map[string]any{"entity_url": entity["url"], "external_ref": entity["external_ref"], "app_unfurl_url": arg(call, "url")}
	if kind == "block_actions" {
		payload["container"] = map[string]any{"type": "entity_comment", "entity_url": entity["url"], "external_ref": entity["external_ref"]}
		payload["actions"] = []any{map[string]any{"type": "button", "action_id": arg(call, "delete_action_id"), "value": arg(call, "delete"), "action_ts": store.TS(w.now().UnixMicro())}}
	} else {
		callback := "work-object-post-comment"
		if arg(call, "comment_id") != "" {
			callback = "work-object-edit-comment"
		}
		view := map[string]any{"type": "entity_comment", "callback_id": callback, "external_id": arg(call, "comment_id"),
			"state": map[string]any{"values": map[string]any{"comment": map[string]any{"comment": map[string]any{"type": "rich_text_input", "value": arg(call, "text")}}}}}
		for name, value := range place {
			view[name] = value
		}
		if root := arg(call, "thread_root_id"); root != "" {
			view["thread_root_id"] = root
		}
		payload["view"] = view
	}
	_, err = w.interact(ctx, one, payload, one.manifest.Settings.Interactivity.URL)
	return slackapi.Result{}, err
}

// entitiesEdit tells an app an entity's fields were edited in its details
// (Slack's view_submission of work-object-edit).
func (w *web) entitiesEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	if given, err := structured(call, "values", &values); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	payload, one, entity, err := w.entityInteraction(ctx, me, call, "view_submission")
	if err != nil {
		return nil, err
	}
	payload["view"] = map[string]any{"type": "entity_detail", "callback_id": "work-object-edit", "entity_url": entity["url"], "external_ref": entity["external_ref"],
		"app_unfurl_url": arg(call, "url"), "state": map[string]any{"values": values}}
	answer, err := w.interact(ctx, one, payload, one.manifest.Settings.Interactivity.URL)
	if err != nil {
		return nil, err
	}
	// Errors by field, as Slack's response_action.
	said := map[string]any{}
	if len(answer) > 0 && json.Unmarshal(answer, &said) == nil && said["response_action"] == "errors" {
		return slackapi.Result{"errors": said["errors"]}, nil
	}
	return slackapi.Result{}, nil
}

// entitiesAct tells an app one of an entity's actions was pressed, on its
// unfurl or in its details (Slack's block_actions).
func (w *web) entitiesAct(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	payload, one, entity, err := w.entityInteraction(ctx, me, call, "block_actions")
	if err != nil {
		return nil, err
	}
	actionID := arg(call, "action_id")
	if !entityHasAction(entity["entity_payload"], actionID) {
		return nil, slackapi.Refuse("action_not_found")
	}
	where := "message_attachment"
	if arg(call, "in") == "details" {
		where = "entity_detail"
	}
	payload["container"] = map[string]any{"type": where, "entity_url": entity["url"], "external_ref": entity["external_ref"], "app_unfurl_url": arg(call, "url"),
		"channel_id": arg(call, "channel"), "message_ts": arg(call, "ts")}
	payload["actions"] = []any{map[string]any{"type": "button", "action_id": actionID, "value": arg(call, "value"), "action_ts": store.TS(w.now().UnixMicro())}}
	_, err = w.interact(ctx, one, payload, one.manifest.Settings.Interactivity.URL)
	return slackapi.Result{}, err
}

// entityHasAction says whether an entity offers an action, among its
// primary and overflow actions.
func entityHasAction(payload any, id string) bool {
	body, _ := payload.(map[string]any)
	actions, _ := body["actions"].(map[string]any)
	for _, group := range []string{"primary_actions", "overflow_actions"} {
		list, _ := actions[group].([]any)
		for _, one := range list {
			if action, _ := one.(map[string]any); action["action_id"] == id {
				return true
			}
		}
	}
	return false
}
