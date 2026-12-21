package messenger

import (
	"context"
	"fmt"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// What data loss prevention tells the person whose words a rule found, as
// Slack's: a rule that warns shows them its warning at once, there and to
// them alone — never of a canvas, which Slack's warnings don't reach —, and
// whoever's flagged message or file an administrator deletes is told.

// maxNotice is how long a rule's warning may be.
const maxNotice = 1000

// alertLife is how long an alert is looked over, as Slack's expire.
const alertLife = 90 * 24 * time.Hour

// alertsSince is when the alerts looked over now were made, at the earliest.
func (w *web) alertsSince() int64 { return w.now().Add(-alertLife).Unix() }

// noticeWords are what the messenger says, in the two languages the server writes.
var noticeWords = map[string]map[string]string{
	delivery.Korean: {
		"warned":  "이 메시지에 조직의 데이터 손실 방지 규칙에 걸리는 내용이 있습니다. 관리자에게 알림이 전송되었습니다.",
		"message": "관리자가 데이터 손실 방지 규칙에 따라 %s에 보낸 메시지를 삭제했습니다.",
		"direct":  "관리자가 데이터 손실 방지 규칙에 따라 다이렉트 메시지에 보낸 메시지를 삭제했습니다.",
		"file":    "관리자가 데이터 손실 방지 규칙에 따라 파일 %s을(를) 삭제했습니다.",
	},
	delivery.English: {
		"warned":  "This message has something your organization’s data loss prevention rules look for. Your admins have been notified.",
		"message": "An admin deleted your message in %s because of a data loss prevention rule.",
		"direct":  "An admin deleted your message in a direct message because of a data loss prevention rule.",
		"file":    "An admin deleted your file %s because of a data loss prevention rule.",
	},
}

func (w *web) noticeWordsFor(ctx context.Context, account string) map[string]string {
	if said := noticeWords[w.writtenFor(ctx, account)]; said != nil {
		return said
	}
	return noticeWords[delivery.English]
}

// warnCaught shows whoever wrote what a rule that warns found its warning,
// in the conversation they wrote it in, to them alone (in its thread, for
// a reply), once a rule.
func (w *web) warnCaught(ctx context.Context, me caller, found caught) {
	if me.account.UserID == "" {
		return
	}
	rules, err := w.dlp.of(ctx, me.data, me.workspace.Org)
	if err != nil {
		return
	}
	notices := map[string]string{}
	for _, one := range rules {
		notices[one.rule.ID] = one.rule.Notice
	}
	told := map[string]bool{}
	for _, alert := range found.alerts {
		if alert.Action != "warn" || alert.Conversation == 0 || told[alert.Rule] {
			continue
		}
		if alert.File != 0 {
			if file, err := me.data.FileByPK(ctx, alert.File); err != nil || file.Filetype == store.CanvasFiletype {
				continue
			}
		}
		told[alert.Rule] = true
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, alert.Conversation)
		if err != nil {
			continue
		}
		text := notices[alert.Rule]
		if text == "" {
			text = w.noticeWordsFor(ctx, me.account.UserID)["warned"]
		}
		at := store.TS(w.now().UnixMicro())
		message := realtime.Event{"type": "message", "subtype": "bot_message", "is_ephemeral": true, "channel": channel.ID, "channel_type": channelType(channel.Kind),
			"ts": at, "event_ts": at, "user": slackbotID, "text": text}
		if said, err := me.data.Message(ctx, alert.Conversation, alert.TS); err == nil && said.ThreadTS != 0 && said.ThreadTS != said.TS {
			message["thread_ts"] = store.TS(said.ThreadTS)
		}
		w.live.Send([]string{me.account.UserID}, message)
	}
}

// tellTakenAway tells whoever wrote a flagged message or file an
// administrator deleted that it went, in their own direct messages, by the
// messenger itself.
func (w *web) tellTakenAway(ctx context.Context, me caller, alert store.DLPAlert, what string) error {
	if what != "delete" || alert.User == 0 {
		return nil
	}
	// Told in a workspace they are in: the administrator's needn't be theirs.
	places, err := me.data.MemberOf(ctx, alert.User)
	if err != nil || len(places) == 0 {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, places[0], []int64{alert.User})
	if err != nil {
		return err
	}
	person := people[alert.User]
	if person.AccountID == "" || person.Deactivated {
		return nil
	}
	said := w.noticeWordsFor(ctx, person.AccountID)
	text := said["direct"]
	if alert.File != 0 {
		file, err := me.data.FileByPK(ctx, alert.File)
		if err != nil {
			return err
		}
		text = fmt.Sprintf(said["file"], cmpOr(file.Title, file.Name))
	} else if channel, err := me.data.ChannelByPK(ctx, 0, alert.Conversation); err == nil && channel.Kind != "im" && channel.Kind != "mpim" {
		text = fmt.Sprintf(said["message"], "#"+channel.Name)
	}
	w.tellSlackbot(ctx, caller{data: me.data, user: store.User{PK: person.PK, ID: person.ID}, workspace: places[0]}, text, []any{})
	return nil
}
