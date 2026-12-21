package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Data loss prevention, as Slack's: the administrators' rules look each
// message over as it is written or changed, and what files and canvases say
// (dlp_files.go). What one finds is an alert for them, and, where the rule
// says so, the message is hidden before anyone reads it, until they put it
// back or take it away; or, where it says so, whoever wrote it is warned
// at once. Whoever's message or file is taken away is told, and an alert
// is looked over for 90 days (alertsSince).

func (w *web) registerDLP(api *slackapi.API) {
	api.Handle("admin.dlp.rules.list", reading(w.dlpRules))
	api.Handle("admin.dlp.rules.set", changing(w.dlpRulesSet))
	api.Handle("admin.dlp.rules.remove", changing(w.dlpRulesRemove))
	api.Handle("admin.dlp.alerts.list", reading(w.dlpAlerts))
	api.Handle("admin.dlp.alerts.resolve", changing(w.dlpResolve))
}

// dlpLooking are the rules of each organization, ready to look.
type dlpLooking struct {
	mu     sync.Mutex
	loaded *store.Store
	rules  map[string][]dlpReady
}

type dlpReady struct {
	rule   store.DLPRule
	finder *dlpFinder
}

func (looking *dlpLooking) forget() {
	looking.mu.Lock()
	looking.rules, looking.loaded = nil, nil
	looking.mu.Unlock()
}

func (looking *dlpLooking) of(ctx context.Context, data *store.Store, org string) ([]dlpReady, error) {
	looking.mu.Lock()
	defer looking.mu.Unlock()
	if looking.loaded != data {
		looking.loaded, looking.rules = data, map[string][]dlpReady{}
	}
	if ready, ok := looking.rules[org]; ok {
		return ready, nil
	}
	rules, err := data.DLPRules(ctx, org, 0)
	if err != nil {
		return nil, err
	}
	ready := []dlpReady{}
	for _, rule := range rules {
		if finder, ok := newDLPFinder(rule.Conditions); ok && rule.Enabled {
			ready = append(ready, dlpReady{rule, finder})
		}
	}
	looking.rules[org] = ready
	return ready, nil
}

// caught is what the rules found in a message.
type caught struct {
	alerts []store.DLPAlert
	hidden bool
}

// keeping has the alerts that hide a message keep what it had beside its
// words, to give it back whole.
func (found caught) keeping(attachments, metadata string) {
	for at := range found.alerts {
		if found.alerts[at].Action == "tombstone" {
			found.alerts[at].Attachments, found.alerts[at].Metadata = attachments, metadata
		}
	}
}

// looked looks over what is said before it is kept, or as it stands with
// what is about to be added to it (app_streams.go): its text, and every
// word its blocks and its cards show. What a link's own page or app says of
// it, put on the message later, and its files' names aren't its writer's
// words and aren't looked over, as Slack's rules leave them.
func (w *web) looked(ctx context.Context, me caller, channel store.Channel, said saying) (caught, error) {
	rules, err := w.dlp.of(ctx, me.data, me.workspace.Org)
	found := caught{}
	if err != nil || len(rules) == 0 || me.itself {
		return found, err
	}
	whole := said.text
	for _, shown := range []string{said.blocks, said.attachments} {
		if shown != "" {
			whole += "\n" + everyWord(shown)
		}
	}
	for _, one := range rulesIn(rules, channel) {
		what := one.finder.find(whole)
		if what == "" {
			continue
		}
		alert := w.alertOf(one.rule, what, store.DLPAlert{Conversation: channel.PK, User: me.user.PK})
		if hides(alert) {
			alert.Text, alert.Blocks = said.text, said.blocks
			found.hidden = true
		}
		found.alerts = append(found.alerts, alert)
	}
	return found, nil
}

// hiddenSaid is what stands for a message a rule hid.
const hiddenSaid = `{"hidden_by":"dlp"}`

// note keeps the alerts of a message once it has its time.
func (found caught) note(writer *store.Writer, ts int64) error {
	for _, alert := range found.alerts {
		alert.TS = ts
		if err := writer.AddDLPAlert(alert); err != nil {
			return err
		}
	}
	return nil
}

// tell tells the administrators' screens there is something to look over,
// and whoever wrote what a rule warns of, at once (dlp_notices.go).
func (w *web) tellCaught(ctx context.Context, me caller, found caught) {
	if len(found.alerts) == 0 {
		return
	}
	w.toAdministrators(ctx, me, realtime.Event{"type": "dlp_alert"})
	w.warnCaught(ctx, me, found)
}

func (w *web) dlpRules(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	rules, err := me.data.DLPRules(ctx, me.workspace.Org, w.alertsSince())
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, one := range rules {
		objects = append(objects, map[string]any{"id": one.ID, "name": one.Name, "conditions": json.RawMessage(one.Conditions), "action": one.Action, "notice": one.Notice,
			"is_enabled": one.Enabled, "date_updated": one.UpdatedAt, "alerts": one.Alerts})
	}
	return slackapi.Result{"rules": objects}, nil
}

// dlpRulesSet makes a rule, or changes one named by rule_id.
func (w *web) dlpRulesSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	conditions := dlpConditions{}
	if given, err := structured(call, "conditions", &conditions); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	kept, err := json.Marshal(conditions)
	if err != nil {
		return nil, err
	}
	if _, ok := newDLPFinder(string(kept)); !ok {
		return nil, slackapi.Refuse("invalid_conditions")
	}
	one := store.DLPRule{ID: arg(call, "rule_id"), Org: me.workspace.Org, Name: strings.TrimSpace(arg(call, "name")), Conditions: string(kept),
		Action: arg(call, "action"), Enabled: arg(call, "is_enabled") != "false", CreatedBy: me.user.PK}
	// What a warning says is the rule's own where it gives some.
	if one.Action == "warn" {
		one.Notice = strings.TrimSpace(arg(call, "notice"))
	}
	if one.Name == "" || utf8.RuneCountInString(one.Name) > 100 || one.Action != "alert" && one.Action != "warn" && one.Action != "tombstone" ||
		utf8.RuneCountInString(one.Notice) > maxNotice {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	action := "dlp_rule_edited"
	if one.ID == "" {
		action = "dlp_rule_created"
		if one.ID, err = ids.Named("Dr", 10); err != nil {
			return nil, err
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KeepDLPRule(one, w.now()); err != nil {
			return err
		}
		return w.audit(writer, me, action, map[string]any{"type": "dlp_rule", "dlp_rule": map[string]any{"id": one.ID, "name": one.Name}}, nil)
	}); err != nil {
		return nil, err
	}
	w.dlp.forget()
	return slackapi.Result{"rule_id": one.ID}, nil
}

func (w *web) dlpRulesRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "rule_id")
	// What it hid would be gone for good with its alerts: those are looked
	// over first (DropDLPRule refuses meanwhile).
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.DropDLPRule(me.workspace.Org, id); err != nil {
			return err
		}
		return w.audit(writer, me, "dlp_rule_deleted", map[string]any{"type": "dlp_rule", "dlp_rule": map[string]any{"id": id}}, nil)
	}); errors.Is(err, store.ErrAlertsWaiting) {
		return nil, slackapi.Refuse("alerts_waiting")
	} else if err != nil {
		return nil, found(err, "rule_not_found")
	}
	w.dlp.forget()
	return slackapi.Result{}, nil
}

func (w *web) dlpAlerts(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	before, _ := strconv.ParseInt(arg(call, "cursor"), 10, 64)
	const page = 50
	alerts, err := me.data.DLPAlerts(ctx, me.workspace.Org, flag(call, "waiting"), before, w.alertsSince(), page+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(alerts) > page {
		alerts, next = alerts[:page], strconv.FormatInt(alerts[page-1].ID, 10)
	}
	objects := []map[string]any{}
	for _, one := range alerts {
		people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.User, one.ResolvedBy})
		if err != nil {
			return nil, err
		}
		object := map[string]any{"id": strconv.FormatInt(one.ID, 10), "rule_id": one.Rule, "rule": one.RuleName, "user": people[one.User].ID, "found": one.Found, "action": one.Action, "ts": store.TS(one.TS),
			"date_created": one.CreatedAt, "date_resolved": one.ResolvedAt, "resolved_by": people[one.ResolvedBy].ID, "text": wholeOf(one)}
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.Conversation); err == nil {
			object["channel"], object["channel_name"], object["channel_kind"] = channel.ID, channel.Name, channel.Kind
		}
		if err := w.alertedFile(ctx, me.data, one, object); err != nil {
			return nil, err
		}
		objects = append(objects, object)
	}
	return slackapi.Result{"alerts": objects, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// wholeOf is all a hidden message said, its cards' words after its own, for
// whoever decides whether it is put back.
func wholeOf(one store.DLPAlert) string {
	if one.Attachments == "" {
		return one.Text
	}
	return strings.TrimSpace(one.Text + "\n" + everyWord(one.Attachments))
}

// dlpResolve looks an alert over: dismissed, its hidden message put back, or
// the message taken away.
func (w *web) dlpResolve(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	id, _ := strconv.ParseInt(arg(call, "alert_id"), 10, 64)
	one, err := me.data.DLPAlertByID(ctx, me.workspace.Org, id, w.alertsSince())
	if err != nil {
		return nil, found(err, "alert_not_found")
	}
	if one.ResolvedAt != 0 {
		return nil, slackapi.Refuse("already_resolved")
	}
	what := arg(call, "action")
	if what != "dismiss" && what != "restore" && what != "delete" || what == "restore" && one.Action != "tombstone" || what == "dismiss" && one.Action == "tombstone" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if one.File != 0 {
		if err := w.resolveFile(ctx, me, one, what); err != nil {
			return nil, err
		}
		return slackapi.Result{}, w.tellTakenAway(ctx, me, one, what)
	}
	channel, err := me.data.ChannelByPK(ctx, 0, one.Conversation)
	if err != nil {
		return nil, err
	}
	message, err := me.data.Message(ctx, one.Conversation, one.TS)
	gone := errors.Is(err, store.ErrNotFound) || err == nil && message.Deleted
	if err != nil && !gone {
		return nil, err
	}
	writer := caller{data: me.data, workspace: me.workspace, user: store.User{PK: one.User}}
	if what == "delete" && !gone {
		if err := w.deleteMessage(ctx, writer, channel, message); err != nil {
			return nil, err
		}
	}
	if err := me.data.Write(ctx, func(kept *store.Writer) error {
		if what == "restore" && !gone {
			if err := kept.SetSaid(one.Conversation, one.TS, one.Text, one.Blocks, one.Metadata); err != nil {
				return err
			}
			if err := kept.SetAttachments(one.Conversation, one.TS, one.Attachments); err != nil {
				return err
			}
		}
		if err := kept.ResolveDLPAlert(one.ID, me.user.PK, what, w.now()); err != nil {
			return err
		}
		return w.audit(kept, me, "dlp_violation_"+what, map[string]any{"type": "message", "message": map[string]any{"channel": channel.ID, "timestamp": store.TS(one.TS)}}, nil)
	}); err != nil {
		return nil, err
	}
	if what == "restore" && !gone {
		if _, _, err := w.messageEdited(ctx, caller{data: me.data, workspace: me.workspace}, channel, message); err != nil {
			return nil, err
		}
	}
	if what == "delete" && !gone {
		return slackapi.Result{}, w.tellTakenAway(ctx, me, one, what)
	}
	return slackapi.Result{}, nil
}
