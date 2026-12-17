package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Scheduled exports, as Slack's "내보내기 예약": a workspace's owner has its
// export made every week, on Mondays, or every month, on the 1st — each of
// the week or the month before — and its link sent to them in their own
// direct messages, said by the messenger itself, which their notifications
// bring them as any message does (by mail too, where the server mails; a
// server needn't). The link works a week, while they still look after the
// workspace.

const (
	exportScheduleKey = "export_schedule"
	// scheduledExportLife is how long a scheduled export's link works.
	scheduledExportLife = 7 * 24 * time.Hour
)

// exportSchedule is how often a workspace's export is made ("" for never),
// whom for, and the time the last one covered up to.
type exportSchedule struct {
	Every string `json:"every"`
	By    string `json:"by"`
	Last  int64  `json:"last"`
}

// An agent's person is asked before it schedules the workspace's exports,
// as before it exports it (admin_questions.go).
func init() {
	adminQuestions["admin.export.schedule.set"] = asking{ko: "워크스페이스 데이터 내보내기 예약", en: "Schedule the workspace’s data exports", once: true}
}

func exportScheduleOf(ctx context.Context, data *store.Store, workspace string) (exportSchedule, error) {
	schedule := exportSchedule{}
	kept, err := data.WorkspaceSetting(ctx, workspace, exportScheduleKey)
	if err != nil || kept == "" {
		return schedule, err
	}
	return schedule, json.Unmarshal([]byte(kept), &schedule)
}

// exportScheduleGet says how often the workspace's export is made, and
// whom for.
func (w *web) exportScheduleGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	schedule, err := exportScheduleOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	every := schedule.Every
	if every == "" {
		every = "none"
	}
	return slackapi.Result{"frequency": every, "user": schedule.By}, nil
}

// exportScheduleSet has the export made weekly, monthly or no more, for the
// owner who says so; the first is of the first whole week or month after.
func (w *web) exportScheduleSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	if self.Role != "owner" && self.Role != "primary_owner" {
		return nil, slackapi.Refuse("not_an_owner")
	}
	every := arg(call, "frequency")
	switch every {
	case "none":
		every = ""
	case "weekly", "monthly":
	default:
		return nil, slackapi.Refuse("invalid_arguments")
	}
	kept, err := json.Marshal(exportSchedule{Every: every, By: me.user.ID, Last: periodStart(w.now(), every).Unix()})
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceSetting(me.workspace.ID, exportScheduleKey, string(kept)); err != nil {
			return err
		}
		return w.audit(writer, me, "pref.settings", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}},
			map[string]any{"setting": "export_schedule", "new_value": every})
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// periodStart is when the week (from Monday) or month a time is in began,
// at midnight of the server's clock; the time itself for none.
func periodStart(at time.Time, every string) time.Time {
	day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
	switch every {
	case "weekly":
		return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	case "monthly":
		return day.AddDate(0, 0, 1-day.Day())
	}
	return at
}

// exportsDue makes each scheduled export whose period has ended since the
// last, once, and sends it.
func (w *web) exportsDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	now := w.now()
	for _, workspace := range workspaces {
		schedule, err := exportScheduleOf(ctx, data, workspace.ID)
		if err != nil || schedule.Every == "" {
			continue
		}
		to := periodStart(now, schedule.Every)
		if schedule.Last >= to.Unix() {
			continue
		}
		from := periodStart(to.Add(-time.Second), schedule.Every)
		person, err := data.PersonByID(ctx, workspace, schedule.By)
		if err != nil || !isAdmin(person.Role) || person.Deactivated {
			continue
		}
		schedule.Last = to.Unix()
		kept, err := json.Marshal(schedule)
		if err != nil {
			continue
		}
		// Kept first, so a period is sent once whatever happens next.
		if err := data.Write(ctx, func(writer *store.Writer) error {
			return writer.SetWorkspaceSetting(workspace.ID, exportScheduleKey, string(kept))
		}); err != nil {
			continue
		}
		w.sendScheduledExport(ctx, data, workspace, person, from.Unix(), to.Unix())
	}
}

// sendScheduledExport sends an export's link to whom it was scheduled for.
func (w *web) sendScheduledExport(ctx context.Context, data *store.Store, workspace store.Workspace, person store.Person, from, to int64) {
	address, err := w.exportAddress(ctx, workspace, person.ID, from, to, w.now().Add(scheduledExportLife))
	if err != nil {
		return
	}
	words := exportWords[w.writtenFor(ctx, person.AccountID)]
	me := caller{data: data, user: store.User{PK: person.PK, ID: person.ID}, workspace: workspace}
	w.tellOwn(ctx, me, fmt.Sprintf(words["line"], workspace.Name), w.origin()+address, words["open"])
}

// exportWords are a scheduled export's line's words.
var exportWords = map[string]map[string]string{
	delivery.Korean:  {"line": "%s 워크스페이스의 예약된 내보내기가 준비되었습니다.", "open": "내보내기 받기"},
	delivery.English: {"line": "The scheduled export of %s is ready.", "open": "Download the export"},
}

// writtenFor is the language of the two the server writes that a person
// reads, English where theirs is neither or isn't known.
func (w *web) writtenFor(ctx context.Context, accountID string) string {
	if w.service.language != nil {
		if said, err := w.service.language(ctx, accountID); err == nil {
			if written := delivery.WrittenLanguage(said); exportWords[written] != nil {
				return written
			}
		}
	}
	return delivery.English
}

// tellOwn says a line in someone's own direct messages, said by the
// messenger itself, with a link after it.
func (w *web) tellOwn(ctx context.Context, me caller, line, link, label string) {
	channel, err := w.directBetween(ctx, me, me.user.PK)
	if err != nil {
		return
	}
	text := line + " <" + link + "|" + label + ">"
	blocks, _ := json.Marshal([]map[string]any{{"type": "rich_text", "elements": []map[string]any{
		{"type": "rich_text_section", "elements": []map[string]any{{"type": "text", "text": line + " "}, {"type": "link", "url": link, "text": label}}}}}})
	var ts int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		ts, err = writer.Post(store.Message{Conversation: channel.PK, Text: text, Blocks: string(blocks), Metadata: `{"slackbot":"1"}`, At: w.now()})
		return err
	}); err != nil {
		return
	}
	if posted, err := me.data.Message(ctx, channel.PK, ts); err == nil {
		w.sendMessage(ctx, me, channel, messageObject(posted, nil, me.workspace.ID))
	}
}
