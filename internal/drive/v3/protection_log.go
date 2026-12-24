package v3

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/drive/dlp"
)

// What the data protection rules find and do stands in a log of its own, and,
// for a rule that raises alerts, in the alert center's list, its administrators
// told by mail and notice.

// The rules' log's events.
const (
	// eventMatched and eventUnmatched tell that a rule began to find what it
	// looks for in a file, and that it no longer does.
	eventMatched   = "content_matched"
	eventUnmatched = "content_unmatched"
	// eventActed tells that a rule kept someone from something, or asked them
	// first: with the action, and what they did.
	eventActed = "action_complete"
)

// alertsADay is how many alerts a rule raises in a day.
const alertsADay = 50

// ruleEvent is an event of a rule about a file, its actor the one who last
// changed the file where a change had it looked at.
func ruleEvent(rule *protectionRule, item *file, event string, walking bool, finds []dlp.Find) happening {
	scan, actor := "ONLINE_SCAN", item.LastModifier.String
	if walking {
		scan, actor = "CONTINUOUS_SCAN", ""
	}
	var detectors []string
	for _, find := range finds {
		if find.Name != "" {
			detectors = append(detectors, fmt.Sprintf("%s (%d)", find.Name, find.Count))
		}
	}
	return rule.event(item, event, member{}, actor, map[string]any{"scan_type": scan, "matched_detectors": strings.Join(detectors, ", "), "triggered_action": rule.Action.Type})
}

// event is an event of the rule's log.
func (rule *protectionRule) event(item *file, event string, person member, actor string, detail map[string]any) happening {
	detail["rule_id"], detail["rule_name"], detail["severity"] = rule.ID, rule.Name, rule.Severity
	one := happened(person, item, event, detail)
	one.log, one.owner = logOfRules, ""
	if actor != "" {
		one.actorID = actor
	}
	return one
}

// tellFound tells of what a rule found in a file.
func (api *API) tellFound(ctx context.Context, tx *sql.Tx, rule *protectionRule, item *file, finds []dlp.Find, walking bool, administrators people) error {
	if err := writeLog(ctx, tx, ruleEvent(rule, item, eventMatched, walking, finds)); err != nil {
		return err
	}
	actor := item.LastModifier.String
	if walking {
		actor = ""
	}
	return api.raise(ctx, tx, rule, item, eventMatched, actor, administrators)
}

// ruleActed tells of what a rule did as someone shared a file, beside the
// request: one that was refused leaves nothing else behind.
func (api *API) ruleActed(person member, rule *protectionRule, item *file, to recipient, outcome string) {
	whom := to.shown
	switch {
	case whom != "":
	case to.address != "":
		whom = to.address
	case to.group != "":
		whom = to.group
	case to.organization != "":
		whom = to.organization
	case to.userID == "":
		whom = "anyone"
	}
	one := rule.event(item, eventActed, person, "", map[string]any{"triggered_action": rule.Action.Type, "outcome": outcome, "recipients": whom})
	one.alerts, one.item = rule, item
	api.keep(one)
}

// people reads some people's IDs, when they are needed.
type people func() ([]string, error)

// raise puts an alert of a rule in the alert center's list and tells those
// the rule names, as far as a day's alerts go.
func (api *API) raise(ctx context.Context, tx *sql.Tx, rule *protectionRule, item *file, event, actor string, administrators people) error {
	if !rule.Alerts.Center {
		return nil
	}
	var today int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM protection_alerts WHERE rule_id = ? AND time >= ?`, rule.ID,
		time.Now().UTC().Format(time.DateOnly)).Scan(&today); err != nil || today >= alertsADay {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO protection_alerts (time, rule_id, rule, severity, event, file_id, title, owner, actor)
		VALUES (?, ?, ?, ?, ?, ?, ?, COALESCE((SELECT COALESCE(d.name, NULLIF(m.email_address, ''), m.display_name) FROM files f
			LEFT JOIN drives d ON d.id = f.drive_id LEFT JOIN members m ON m.user_id = f.owner_id WHERE f.id = ?), ''),
			COALESCE((SELECT COALESCE(NULLIF(email_address, ''), display_name) FROM members WHERE user_id = ?), ''))`,
		Now(), rule.ID, rule.Name, rule.Severity, event, item.ID, item.Name, item.ID, actor); err != nil {
		return err
	}
	hear := slices.Clone(rule.Alerts.People)
	if rule.Alerts.Administrators {
		all, err := administrators()
		if err != nil {
			return err
		}
		hear = append(hear, all...)
	}
	api.protection.raised.Store(len(hear) > 0)
	slices.Sort(hear)
	for _, one := range slices.Compact(hear) {
		if err := tell(ctx, tx, notice{user: one, kind: "protectionAlert", file: item.ID, message: rule.Name}); err != nil {
			return err
		}
	}
	return nil
}

// alertNotice is an alert as a notice tells it: what happened, not what the
// file holds, whose name the administrator could read in the log anyway.
func (api *API) alertNotice(ctx context.Context, user, fileID, rule string) (told, bool, error) {
	var title, drive string
	_ = api.store.DB().QueryRowContext(ctx, `SELECT name, COALESCE(drive_id, '') FROM files WHERE id = ?`, fileID).Scan(&title, &drive)
	handed, err := api.handedPlaces(ctx, api.store.DB(), user)
	if err != nil {
		return told{}, false, err
	}
	if without, is := api.unnamed(ctx, user, handed)(drive); is {
		title = without
	}
	words := noticeWords[api.languageOf(context.Background(), user)]
	return told{fmt.Sprintf(words["protectionAlert"], rule, title), "", "/drive/ac/alertcenter", words}, title != "", nil
}
