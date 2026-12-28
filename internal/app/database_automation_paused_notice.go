package app

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An automation that stops after an error tells whoever last turned it on or
// saved it, in their inbox: which automation, on which database, and why, in
// the words its list says (automationPausedReason) — 2026-12-02: one whose
// email the server couldn't send stopped while the inbox said nothing, and
// only opening the automations list showed it. The notice opens the page
// holding the database; an unnamed automation is named by its maker's, as
// its messages are (automationSenderName).
const databaseAutomationPausedActivityPrefix = "automation-paused:"

// noticeDatabaseAutomationPaused puts a paused automation's notice in the
// inbox of whoever last turned it on or saved it, once per pause.
func noticeDatabaseAutomationPaused(app core.App, candidate databaseAutomationEvaluationCandidate, reason string) error {
	if !tableKnown(app, "leafen_notifications") {
		return nil
	}
	definition := struct {
		WorkspaceID string `db:"workspace_id"`
		Name        string `db:"name"`
		CreatedBy   string `db:"created_by"`
		UpdatedBy   string `db:"updated_by"`
	}{}
	err := app.DB().NewQuery(`SELECT [[workspace_id]], [[name]], [[created_by]], [[updated_by]] FROM {{leafen_database_automation_definitions}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": candidate.DefinitionID}).One(&definition)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	recipient := firstNonEmpty(definition.UpdatedBy, definition.CreatedBy)
	if recipient == "" {
		return nil
	}
	target, err := pageNotificationTarget(app, candidate.PageID)
	if err != nil {
		return err
	}
	maker := ""
	if definition.Name == "" {
		maker = definition.CreatedBy
	}
	now := time.Now().UTC().UnixMilli()
	key := databaseAutomationPausedActivityPrefix + candidate.DefinitionID + ":" + strconv.Itoa(candidate.DefinitionRevision)
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
		ID:          automationDigest("automation-paused", key, recipient)[:32],
		EventID:     automationDigest("automation-paused-event", key)[:32],
		WorkspaceID: definition.WorkspaceID, UserID: recipient, ActivityKey: key,
		Kind: "system", PageID: candidate.PageID, ActorID: maker, Title: definition.Name, Preview: reason,
		Target: target, OccurredAt: now, Personal: true,
	}}, now)
	return err
}

// automationSenderName names the automation a notice is about: by its name,
// one left unnamed by its maker's ("〈사람〉님의 자동화 기능").
func automationSenderName(language, name, maker string) string {
	switch {
	case name != "":
		return name
	case language == accountLanguageKo && maker == koreanUnnamedActor:
		return maker + "의 자동화 기능"
	case language == accountLanguageKo:
		return maker + "님의 자동화 기능"
	}
	return maker + "’s automation"
}

// databaseAutomationPausedReasonWords says why an automation stopped, as its
// list says it (web databaseView automationPausedReason).
func databaseAutomationPausedReasonWords(language, reason string) string {
	words := map[string][2]string{
		databaseAutomationPausedReasonAction: {"An action can’t run — it may use a deleted property or database. Fix the actions, then turn it back on.",
			"동작을 실행할 수 없어 멈췄습니다. 삭제한 속성이나 데이터베이스를 사용하는지 확인하고 동작을 수정한 뒤 다시 켜세요."},
		databaseAutomationPausedReasonView: {"The view it applies to is gone. Choose where it applies, then turn it back on.",
			"적용하는 보기가 없어 멈췄습니다. 적용 범위를 수정한 뒤 다시 켜세요."},
		databaseAutomationPausedReasonSchedule: {"Its schedule can’t be read. Fix the schedule, then turn it back on.",
			"일정을 읽을 수 없어 멈췄습니다. 일정을 수정한 뒤 다시 켜세요."},
		databaseAutomationPausedReasonPermission: {"Whoever last saved or turned it on can no longer edit this database. Someone who can edit it can turn it back on.",
			"자동화를 마지막으로 저장하거나 켠 사람이 이 데이터베이스를 편집할 수 없게 되어 멈췄습니다. 편집할 수 있는 사람이 다시 켤 수 있습니다."},
		databaseAutomationPausedReasonProperty: {"It uses a property that whoever last saved or turned it on can’t see or change. Someone who can may turn it back on, or take the property out of it.",
			"자동화를 마지막으로 저장하거나 켠 사람이 볼 수 없거나 바꿀 수 없는 속성을 사용해 멈췄습니다. 그 속성을 사용할 수 있는 사람이 다시 켜거나 자동화에서 그 속성을 빼야 합니다."},
		databaseAutomationPausedReasonDlp: {"Your organization’s data rules blocked an action. Change the action, then turn it back on.",
			"조직의 데이터 규칙이 동작을 막아 멈췄습니다. 동작을 수정한 뒤 다시 켜세요."},
		databaseAutomationPausedReasonDelivery: {"A notification, email or webhook couldn’t be sent after several tries. Check where it goes, then turn it back on.",
			"알림·메일·웹훅을 여러 번 보내지 못해 멈췄습니다. 받는 곳을 확인한 뒤 다시 켜세요."},
		databaseAutomationPausedReasonWebhooksOff: {"Webhooks from automations are turned off in this workspace’s settings. Turn them on, then turn this back on.",
			"워크스페이스 설정에서 자동화 웹훅이 꺼져 있어 멈췄습니다. 설정에서 켠 뒤 다시 켜세요."},
		databaseAutomationPausedReasonEmailOff: {"This server doesn’t send email yet. An administrator sets up its mail in Server admin → Email delivery, or take out the email step; then turn this back on.",
			"이 서버가 아직 메일을 보내지 않아 멈췄습니다. 관리자가 서버 관리 → 이메일 전송에서 메일을 설정하거나 메일 단계를 뺀 뒤 다시 켜세요."},
	}[reason]
	if words[0] == "" {
		words = [2]string{"It stopped after an error. Open it to check, then turn it back on.", "오류로 멈췄습니다. 자동화를 열어 확인한 뒤 다시 켜세요."}
	}
	if language == accountLanguageKo {
		return words[1]
	}
	return words[0]
}
