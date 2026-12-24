package app

import (
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// Inviting a company isn't mailing it: a move says both, how many of its
// people are invited and what becomes of their mail — sent in turn past the
// limits an owner's invitations keep (invitation_mail_line.go), so of many
// hundreds the last go hours later,
// or not at all where the server sends none, with the links to hand on
// instead. The report page, the finished move on the import screen and the
// agent's status say it alike, as it stood when the run ended.

// notionMigrationInviteMail is what becomes of the mail of those the plan
// invites whose invitation waits.
type notionMigrationInviteMail struct {
	// Invited is how many invitations of the plan's wait.
	Invited int `db:"invited"`
	// Later is how many of them have mail waiting its turn, and Until when
	// the last of it goes.
	Later int   `db:"later"`
	Until int64 `db:"until"`
	// Unsent is how many have none going: the server sends no mail, or it
	// couldn't be sent.
	Unsent int `db:"unsent"`
}

// notionMigrationInviteMailOf reads it for a plan's invited people.
func notionMigrationInviteMailOf(app core.App, workspaceID string, plan notionMigrationPlan, summary notionMigrationSummary) (notionMigrationInviteMail, error) {
	mail := notionMigrationInviteMail{}
	addresses := map[string]string{}
	for _, person := range summary.People {
		addresses[notionMigrationSourceKey(person.ID)] = strings.ToLower(strings.TrimSpace(person.Email))
	}
	invited := []string{}
	for _, person := range plan.People {
		if address := addresses[notionMigrationSourceKey(person.NotionUserID)]; address != "" && notionMigrationPersonChoice(person) == notionMigrationChoiceInvite {
			invited = append(invited, address)
		}
	}
	if len(invited) == 0 {
		return mail, nil
	}
	encoded, err := json.Marshal(invited)
	if err != nil {
		return mail, err
	}
	err = app.DB().NewQuery(`
		SELECT COUNT(*) AS [[invited]], COALESCE(SUM(` + inviteMailWaitingSQL("mail_status", "mail_error") + `), 0) AS [[later]],
			COALESCE(MAX(CASE WHEN ` + inviteMailWaitingSQL("mail_status", "mail_error") + ` THEN [[mail_next_at]] END), 0) AS [[until]],
			COALESCE(SUM([[mail_status]] NOT IN ('pending', 'sent')), 0) AS [[unsent]]
		FROM {{leafen_workspace_invitations}}
		WHERE [[workspace_id]] = {:workspace} AND [[status]] = 'pending' AND [[email]] IN (SELECT [[value]] FROM json_each({:invited}))
	`).Bind(dbx.Params{"workspace": workspaceID, "invited": string(encoded)}).One(&mail)
	return mail, err
}

var notionMigrationInviteMailText = map[string]map[string]string{
	accountLanguageKo: {
		"later": "초대한 Notion 사람 %d명 가운데 %d명에게는 초대 메일이 나중에 갑니다 — 워크스페이스 소유자가 보내는 초대 메일은 한 시간에 %d통까지라 차례로 나가고, 마지막 메일은 %s쯤 갑니다. " +
			"먼저 알리려면 [설정 → 사람](" + notionMigrationPeopleSettings + ")에서 초대 링크를 복사해 전하세요.",
		"unsent": "초대한 Notion 사람 %d명 가운데 %d명에게는 초대 메일이 가지 않았습니다. [설정 → 사람](" + notionMigrationPeopleSettings + ")에서 초대 링크를 복사해 전하세요.",
	},
	accountLanguageEn: {
		"later": "Notion people invited: %d. The invitation mail goes later for %d of them: a workspace owner’s invitation mail goes %d an hour, in turn, the last at about %s. " +
			"To reach them sooner, copy their invite links in [Settings → People](" + notionMigrationPeopleSettings + ").",
		"unsent": "Notion people invited: %d. No invitation mail went to %d of them. Copy their invite links in [Settings → People](" + notionMigrationPeopleSettings + ") and pass them on.",
	},
}

// lines says it in the report, the time in the person's place.
func (mail notionMigrationInviteMail) lines(language string, place *time.Location) []string {
	text := notionMigrationInviteMailText[language]
	if text == nil {
		text = notionMigrationInviteMailText[accountLanguageEn]
	}
	lines := []string{}
	if mail.Later > 0 {
		lines = append(lines, countwords.Sprintf(text["later"], mail.Invited, mail.Later, ownerInviteMailsAnHour,
			time.UnixMilli(mail.Until).In(place).Format("2006-01-02 15:04")))
	}
	if mail.Unsent > 0 {
		lines = append(lines, countwords.Sprintf(text["unsent"], mail.Invited, mail.Unsent))
	}
	return lines
}
