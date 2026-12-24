package v3

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/delivery"
)

// What the drive tells people: an item shared with them, a request for
// access to theirs and one they made refused, an approval to give or one that
// ended, a comment that concerns them (comment_notices.go), a letter about an
// item (letters.go), an invitation to an address that has no account yet
// (visitors.go). Each is written
// in the drive's inbox in the transaction that made it, listed on the
// person's Activity page as Leafen's inbox resource, and — after the
// transaction, beside the request — queued in the drive's mail and push
// outboxes, which the server's delivery sends by the person's settings.

type notice struct {
	// id is the notice's own, made when empty; user may be an address, for an
	// invitation.
	id, user, kind, file, actor, role, subject, message, ref string
	// quiet keeps it to the Activity page: no mail, no push; an item shared
	// without notifying shows there all the same.
	quiet bool
}

// tell writes a notice to a person, none to whoever caused it.
func tell(ctx context.Context, q querier, n notice) error {
	if n.user == "" || n.user == n.actor {
		return nil
	}
	if n.id == "" {
		n.id = NewID()
	}
	_, err := q.ExecContext(ctx, `INSERT INTO notifications (id, user_id, kind, file_id, actor_id, role, subject, message, ref_id, created_time, queued)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, n.id, n.user, n.kind, n.file, nilIfEmpty(n.actor), n.role, n.subject, n.message, nilIfEmpty(n.ref), Now(),
		boolInt(n.quiet))
	return err
}

// keepers are those an access request goes to: the owner, or a shared
// drive's managers, the people of a group that manages it among them.
func (api *API) keepers(ctx context.Context, q querier, item *file) ([]string, error) {
	if !item.Drive.Valid {
		return []string{item.Owner.String}, nil
	}
	const managers = ` FROM permissions WHERE drive_id = ? AND role = 'organizer' AND `
	people, err := idsOf(ctx, q, `SELECT user_id`+managers+`user_id IS NOT NULL`, item.Drive.String)
	if err != nil {
		return nil, err
	}
	groups, err := idsOf(ctx, q, `SELECT group_id`+managers+`group_id IS NOT NULL`, item.Drive.String)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		in, err := api.reachedBy(ctx, q, recipient{group: group})
		if err != nil {
			return nil, err
		}
		people = append(people, in...)
	}
	slices.Sort(people)
	return slices.Compact(people), nil
}

type delivering struct {
	mutex  sync.Mutex
	server *delivery.Server
	mail   *delivery.MailOutbox
	push   *delivery.PushOutbox
}

// UseDelivery takes the server's delivery and runs the drive's outboxes in it.
func (api *API) UseDelivery(server *delivery.Server) {
	store := delivery.FileStore(dbx.NewFromDB(api.store.DB().Writes(), "sqlite"))
	api.delivery.mutex.Lock()
	defer api.delivery.mutex.Unlock()
	api.delivery.server = server
	api.delivery.mail = server.MailOutbox(delivery.MailQueue{Store: store, Table: "drive_mail_outbox", Operation: "drive-mail", Letter: api.letter})
	api.delivery.push = server.PushOutbox(delivery.PushQueue{Store: store, Table: "drive_push_outbox", Operation: "drive-push", Push: api.push})
	server.Run(api.delivery.mail)
	server.Run(api.delivery.push)
}

// queueNoticesTurn hands a turn's worth of the notices not yet queued to
// the outboxes, saying whether more wait.
func (api *API) queueNoticesTurn(ctx context.Context) (bool, error) {
	api.delivery.mutex.Lock()
	mail, push := api.delivery.mail, api.delivery.push
	api.delivery.mutex.Unlock()
	if mail == nil || push == nil {
		return false, nil
	}
	db := api.store.DB()
	// A letter is mail from one person to another, and an invitation goes to
	// no one's settings: both are mailed whatever a person's say.
	rows, err := db.QueryContext(ctx, `SELECT n.id, n.user_id, COALESCE(s.notify_email, 1) OR n.kind IN ('letter', 'invitation'), COALESCE(s.notify_browser, 1)
		FROM notifications n LEFT JOIN user_settings s ON s.user_id = n.user_id WHERE n.queued = 0 LIMIT ?`, noticeTurn)
	if err != nil {
		return false, err
	}
	type pending struct {
		id, user    string
		mail, shown bool
	}
	var all []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.user, &p.mail, &p.shown); err != nil {
			rows.Close()
			return false, err
		}
		all = append(all, p)
	}
	rows.Close()
	now := time.Now().UnixMilli()
	for _, p := range all {
		item := delivery.Queued{ID: p.id, Place: "drive", UserID: p.user, Due: now}
		if strings.Contains(p.user, "@") {
			item.UserID, item.Address, p.shown = "", p.user, false
		}
		if p.mail {
			if err := mail.Queue(ctx, nil, now, item); err != nil {
				return false, err
			}
		}
		if p.shown {
			if err := push.Queue(ctx, nil, now, item); err != nil {
				return false, err
			}
		}
		if _, err := db.ExecContext(ctx, `UPDATE notifications SET queued = 1 WHERE id = ?`, p.id); err != nil {
			return false, err
		}
	}
	return len(all) == noticeTurn, nil
}

// noticeTurn is how many notices a turn queues.
const noticeTurn = 200

// told is a notice as it reads, when it still goes: its person may still
// open the item, and a request is still open.
type told struct {
	title, line, link string
	words             map[string]string
}

// noticeWords are what a notice says, in Korean and English, as the server
// writes its mail and pushes in the one or the other.
var noticeWords = map[string]map[string]string{
	delivery.Korean: {
		"share": "%s님이 '%s' 항목을 공유했습니다", "accessRequest": "%s님이 '%s'에 대한 액세스를 요청했습니다",
		"shareRequest": "%s님이 '%s' 항목을 %s님과 공유해 달라고 요청했습니다", "accessDenied": "%s님이 '%s'에 대한 액세스 요청을 거부했습니다",
		"approvalRequest": "%s님이 '%s'의 승인을 요청했습니다", "APPROVED": "'%s' 승인 요청이 승인되었습니다",
		"DECLINED": "'%s' 승인 요청이 거부되었습니다", "CANCELLED": "'%s' 승인 요청이 취소되었습니다",
		"DUE": "'%s' 승인 요청에 기한이 추가되었습니다", "DUEGONE": "'%s' 승인 요청의 기한이 삭제되었습니다",
		"templateRequest": "%s님이 '%s' 파일을 조직 템플릿으로 제출했습니다", "templateAPPROVED": "템플릿 '%s' 제출이 승인되어 조직 갤러리에 올라갔습니다",
		"templateDECLINED": "템플릿 '%s' 제출이 거부되었습니다",
		"signatureRequest": "%s님이 '%s'에 서명을 요청했습니다", "signatureReminder": "%s님이 요청한 '%s'의 서명을 기다리고 있습니다",
		"signatureCOMPLETED": "'%s'의 서명이 모두 끝났습니다", "signatureDECLINED": "'%s' 서명 요청이 거부되었습니다", "signatureCANCELED": "'%s' 서명 요청이 취소되었습니다",
		"commented": "%s님이 '%s'에 댓글을 남겼습니다", "replied": "%s님이 '%s'의 댓글에 답글을 남겼습니다",
		"mentioned": "%s님이 '%s'의 댓글에서 나를 언급했습니다", "assigned": "%s님이 '%s'의 댓글로 나에게 작업을 할당했습니다",
		"edit":            "%s님이 '%s' 파일을 수정했습니다",
		"protectionAlert": "데이터 보호 규칙 '%s'에 일치하는 콘텐츠가 '%s'에서 발견되었습니다",
		"restore":         "드라이브 파일 복원이 끝났습니다", "restorestopped": "드라이브 파일 복원이 도중에 멈췄습니다",
		"restoredBack": "복원한 파일: %d개", "restoredLocked": "잠겨 있어 그대로 둔 파일: %d개",
		"restoredFull": "저장용량이 부족해 복원하지 못한 파일: %d개", "restoredRefused": "복원하지 못한 파일: %d개",
		"open": "열기", "more": "외 %d건", "subject": "리펜 드라이브",
	},
	delivery.English: {
		"share": "%s shared “%s” with you", "accessRequest": "%s is asking for access to “%s”",
		"shareRequest": "%s asked you to share “%s” with %s", "accessDenied": "%s denied your request for access to “%s”",
		"approvalRequest": "%s asked you to approve “%s”", "APPROVED": "“%s” was approved",
		"DECLINED": "The approval of “%s” was declined", "CANCELLED": "The approval of “%s” was canceled",
		"DUE": "The approval of “%s” has a due date now", "DUEGONE": "The approval of “%s” has no due date now",
		"templateRequest": "%s submitted “%s” as a template for the organization", "templateAPPROVED": "The template “%s” was approved and is in the organization’s gallery",
		"templateDECLINED": "The template “%s” was declined",
		"signatureRequest": "%s asked you to sign “%s”", "signatureReminder": "%s is waiting for you to sign “%s”",
		"signatureCOMPLETED": "Everyone has signed “%s”", "signatureDECLINED": "The request to sign “%s” was declined", "signatureCANCELED": "The request to sign “%s” was canceled",
		"commented": "%s commented on “%s”", "replied": "%s replied to a comment on “%s”",
		"mentioned": "%s mentioned you in a comment on “%s”", "assigned": "%s gave you a task in a comment on “%s”",
		"edit":            "%s edited “%s”",
		"protectionAlert": "The data protection rule “%s” found matching content in “%s”",
		"restore":         "Restoring your Drive files is done", "restorestopped": "Restoring your Drive files stopped partway",
		"restoredBack": "Files restored: %d", "restoredLocked": "Locked files left as they are: %d",
		"restoredFull": "Files not restored for lack of storage: %d", "restoredRefused": "Files that couldn’t be restored: %d",
		"open": "Open", "more": "and %d more", "subject": "Leafen Drive",
	},
}

// languageOf is the language a person's mail and pushes are written in.
func (api *API) languageOf(ctx context.Context, userID string) string {
	if api.checks.Language == nil {
		return delivery.English
	}
	tag, err := api.checks.Language(ctx, userID)
	if err != nil {
		return delivery.English
	}
	return delivery.WrittenLanguage(tag)
}

func (api *API) readNotice(ctx context.Context, id string) (told, bool, error) {
	db := api.store.DB()
	var user, kind, fileID, role, subject, message string
	var actor, ref sql.NullString
	err := db.QueryRowContext(ctx, `SELECT user_id, kind, file_id, actor_id, role, subject, message, ref_id FROM notifications WHERE id = ?`, id).Scan(
		&user, &kind, &fileID, &actor, &role, &subject, &message, &ref)
	if err == sql.ErrNoRows {
		return told{}, false, nil
	}
	if err != nil {
		return told{}, false, err
	}
	if kind == "protectionAlert" {
		return api.alertNotice(ctx, user, fileID, message)
	}
	if kind == "restore" {
		return api.restoreNotice(user, role, message)
	}
	person := member{}
	person.UserID = user
	_ = db.QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, user).Scan(&person.organizationID, &person.rootFolderID)
	item, _, err := api.find(ctx, db, person, fileID, "reader")
	if err != nil && (kind == "letter" || kind == "accessDenied" || kind == "approvalRequest") {
		// Sent to whoever the writer named, or refused: they may ask for
		// access from where its link leads.
		item, err = loadFile(ctx, db, person, fileID)
	}
	if err != nil {
		return told{}, false, nil
	}
	whom := ""
	if kind == "accessRequest" {
		var open bool
		proposal, err := api.loadProposal(ctx, db, ref.String)
		if err == nil {
			open, whom = !proposal.resolved, proposal.forWhom()
		}
		if !open {
			return told{}, false, nil
		}
	}
	var who string
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(display_name, ''), email_address) FROM members WHERE user_id = ?`, actor.String).Scan(&who)
	link := "/drive/file/d/" + item.ID + "/view"
	if item.isFolder() {
		link = "/drive/folders/" + item.ID
	}
	words := noticeWords[api.languageOf(context.Background(), user)]
	if kind == "templateRequest" {
		var waits bool
		_ = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM templates WHERE file_id = ? AND status = 'PENDING')`, fileID).Scan(&waits)
		if !waits {
			return told{}, false, nil
		}
	}
	if strings.HasPrefix(kind, "template") {
		// Answered, or seen, in the gallery of the file's kind.
		link = "/office/" + officeKind(item.MimeType) + "?ftv=1&tab=organization"
	}
	if kind == "signatureRequest" || kind == "signatureReminder" {
		// Not once they signed, or it ended.
		asked, err := loadSignature(ctx, db, fileID)
		if err != nil || asked.waitsFor(user) == nil {
			return told{}, false, nil
		}
		link = signPage(item.ID)
	}
	switch {
	case kind == "signatureResult":
		return told{fmt.Sprintf(words["signature"+role], item.Name), message, link, words}, true, nil
	case kind == "templateResult":
		return told{fmt.Sprintf(words["template"+role], item.Name), message, link, words}, true, nil
	case kind == "approvalResult":
		return told{fmt.Sprintf(words[role], item.Name), message, link, words}, true, nil
	case kind == "letter":
		return told{who + ": " + subject, message, link, words}, true, nil
	case whom != "":
		return told{fmt.Sprintf(words["shareRequest"], who, item.Name, whom), message, link, words}, true, nil
	}
	if kind == "comment" {
		// One taken back since, or resolved, isn't told of.
		var open bool
		_ = db.QueryRowContext(ctx, `SELECT deleted = 0 AND resolved = 0 FROM comments WHERE id = ?`, ref.String).Scan(&open)
		return told{fmt.Sprintf(words[role], who, item.Name), message, link + "?disco=" + ref.String, words}, open, nil
	}
	return told{fmt.Sprintf(words[kind], who, item.Name), message, link, words}, true, nil
}

func (api *API) letter(ctx context.Context, userID string, due []delivery.Queued, now time.Time) (delivery.Letter, error) {
	if len(due) == 1 && due[0].Address != "" {
		return api.invitationMail(ctx, due[0])
	}
	if len(due) == 1 && strings.HasPrefix(due[0].ID, digestID) {
		return api.digest(ctx, userID, due[0])
	}
	letter := delivery.Letter{Skip: map[string]string{}}
	var lines []told
	for _, item := range due {
		notice, goes, err := api.readNotice(ctx, item.ID)
		if err != nil {
			return delivery.Letter{}, err
		}
		if !goes {
			letter.Skip[item.ID] = "gone"
			continue
		}
		lines = append(lines, notice)
	}
	if len(lines) == 0 {
		return letter, nil
	}
	letter.Write = func(context.Context) (delivery.Mail, error) {
		// Links go by the server's address for mail, none where it has none
		// a reader elsewhere could open.
		origin := api.linkOrigin()
		words := lines[0].words
		var plain strings.Builder
		for _, line := range lines {
			plain.WriteString(line.title + "\r\n")
			if line.line != "" {
				plain.WriteString("  " + line.line + "\r\n")
			}
			if origin != "" {
				plain.WriteString("  " + origin + line.link + "\r\n")
			}
		}
		subject := lines[0].title
		if len(lines) > 1 {
			subject = words["subject"] + ": " + lines[0].title + " " + fmt.Sprintf(words["more"], len(lines)-1)
		}
		mail := delivery.Mail{Subject: subject, Plain: plain.String(), Language: api.languageOf(context.Background(), userID), Origin: origin}
		if origin != "" && len(lines) == 1 {
			mail.Action = delivery.MailAction{Label: words["open"], URL: origin + lines[0].link}
		}
		return mail, nil
	}
	return letter, nil
}

func (api *API) push(ctx context.Context, item delivery.Queued, now time.Time) (delivery.Push, bool, error) {
	notice, goes, err := api.readNotice(ctx, item.ID)
	if err != nil || !goes {
		return delivery.Push{}, false, err
	}
	return delivery.Push{Title: notice.title, Body: notice.line, URL: notice.link, Tag: "drive-" + item.ID}, true, nil
}
