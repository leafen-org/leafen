package v3

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/drive/signing"
)

// Once all have signed, the server writes what they signed into the
// request's PDF, with the page that tells who signed and when at its end, as
// the file's new version; the signers each get a copy in their My Drive.

// writeSigned writes a request's signed PDF, if all have signed and nobody
// has written it yet.
func (api *API) writeSigned(ctx context.Context, fileID string) error {
	db := api.store.DB()
	asked, err := loadSignature(ctx, db, fileID)
	if err != nil || asked.status != "SIGNED" {
		return err
	}
	requester := member{}
	requester.UserID = asked.requester
	if err := db.QueryRowContext(ctx, `SELECT organization_id, root_folder_id, display_name, email_address FROM members WHERE user_id = ?`, asked.requester).Scan(
		&requester.organizationID, &requester.rootFolderID, &requester.Name, &requester.Email); err != nil {
		return err
	}
	// The PDF is held whole, twice over as it is written: one the server
	// ended with again and again isn't written at every start (Begin).
	var size int64
	if err := db.QueryRowContext(ctx, `SELECT size FROM revisions WHERE id = ?`, asked.revision).Scan(&size); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	over, err := api.checks.Begin("sign", fileID, size)
	defer over()
	if err != nil {
		return err
	}
	pdf, err := api.contentOf(ctx, fileID, asked.revision)
	if err != nil {
		return err
	}
	pages, err := api.paper.Pages(ctx, pdf)
	if err != nil {
		return err
	}
	drawings, err := signing.Marks(pages, asked.marks())
	if err != nil {
		return err
	}
	item, err := loadFile(ctx, db, requester, fileID)
	if err != nil {
		return err
	}
	trail, err := api.trailOf(ctx, db, requester, item, asked)
	if err != nil {
		return err
	}
	signed, err := api.paper.Write(ctx, pdf, drawings, trail.Pages())
	if err != nil {
		return err
	}
	stored, err := api.putPieces(ctx, bytes.NewReader(signed), int64(len(signed)))
	if err != nil {
		return err
	}
	stored.mimeType, stored.originalName = pdfType, item.Name
	err = inTransaction(ctx, db, func(tx querier) error { return api.keepSigned(ctx, tx, requester, asked, stored) })
	if err != nil {
		api.dropPieces(context.WithoutCancel(ctx), stored.pieces)
		return err
	}
	api.indexSoon()
	return nil
}

// keepSigned makes the signed PDF the file's newest version, locked, ends the
// request, and gives the signers their copies.
func (api *API) keepSigned(ctx context.Context, q querier, requester member, asked *signatureRequest, stored *content) error {
	var open bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM signature_requests WHERE file_id = ? AND status = 'SIGNED')`, asked.fileID).Scan(&open); err != nil {
		return err
	}
	if !open {
		return errors.New("drive: the signed file was written already")
	}
	if err := setRestrictions(ctx, q, asked.fileID, false, restriction{}); err != nil {
		return err
	}
	item, err := loadFile(ctx, q, requester, asked.fileID)
	if err != nil {
		return err
	}
	if err := api.applyUpdate(ctx, q, requester, item, "organizer", metadata{}, "", "", stored); err != nil {
		return err
	}
	// The PDF as it was sent stays among its versions.
	if _, err := q.ExecContext(ctx, `UPDATE revisions SET keep_forever = 1 WHERE file_id = ?`, item.ID); err != nil {
		return err
	}
	lock := restriction{ReadOnly: true, Reason: "signature", User: requester.UserID, Time: Now(), OwnerRestricted: !item.Drive.Valid}
	if err := setRestrictions(ctx, q, item.ID, true, lock); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE signature_requests SET status = 'COMPLETED', completed_time = ? WHERE file_id = ?`, Now(), item.ID); err != nil {
		return err
	}
	if err := logSignature(ctx, q, item.ID, "", "COMPLETED"); err != nil {
		return err
	}
	for _, signer := range asked.signers {
		if signer.user == "" || signer.user == requester.UserID {
			continue
		}
		if err := api.copyForSigner(ctx, q, signer.user, item.ID); err != nil {
			return err
		}
	}
	return asked.tellAll(ctx, q, "", "COMPLETED")
}

// copyForSigner puts a copy of the signed PDF in a signer's My Drive, unless
// they have no room for it or keep no drive of their own.
func (api *API) copyForSigner(ctx context.Context, q querier, userID, fileID string) error {
	signer := member{}
	signer.UserID = userID
	err := q.QueryRowContext(ctx, `SELECT organization_id, root_folder_id, display_name, email_address FROM members WHERE user_id = ?`, userID).Scan(
		&signer.organizationID, &signer.rootFolderID, &signer.Name, &signer.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var name string
	if err := q.QueryRowContext(ctx, `SELECT name FROM files WHERE id = ?`, fileID).Scan(&name); err != nil {
		return err
	}
	signed, err := scanRevision(q.QueryRowContext(ctx, revisionSelect+` JOIN files f ON f.head_revision_id = r.id WHERE f.id = ?`, fileID))
	if err != nil {
		return err
	}
	// The copy stands or goes whole: one past their storage limit isn't made.
	if _, err := q.ExecContext(ctx, `SAVEPOINT signed_copy`); err != nil {
		return err
	}
	kind := pdfType
	made, err := api.insertFile(ctx, q, signer, metadata{fileChangeWire: fileChangeWire{Name: &name, MimeType: &kind, Parents: []string{signer.rootFolderID}}, unseen: true}, signed.content(pdfType))
	if err == nil {
		err = api.roomFor(ctx, q, made, signed.size)
	}
	var refused *apiError
	if errors.As(err, &refused) {
		_, err = q.ExecContext(ctx, `ROLLBACK TO signed_copy`)
	}
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `RELEASE signed_copy`)
	return err
}

// marks are what the signers signed, each in its field's place.
func (asked *signatureRequest) marks() []signing.Mark {
	var marks []signing.Mark
	for _, field := range asked.places.Fields {
		if field.Signer >= len(asked.signers) {
			continue
		}
		signer := asked.signers[field.Signer]
		mark := signing.Mark{Page: field.Page, At: signing.Rect(field.Rect)}
		drawn := (*signatureMarkWire)(nil)
		switch field.Type {
		case "signature":
			drawn = signer.signed.Signature
		case "initials":
			drawn = signer.signed.Initials
		case "name":
			mark.Text = signer.name
		case "text":
			mark.Text, mark.Size = signer.signed.Texts[field.ID], field.FontSize
			if mark.Size == 0 {
				mark.Size = 11
			}
		case "date":
			mark.Text = signer.signed.Date
		}
		if drawn != nil {
			mark.Text, mark.Strokes, mark.Aspect = drawn.Text, strokesOf(drawn.Strokes), drawn.Aspect
		}
		mark.Picture = signer.signed.Pictures[mark.Text]
		marks = append(marks, mark)
	}
	return marks
}

// trailWords are what the trail says, in the languages the drive writes.
var trailWords = map[string]map[string]string{
	delivery.Korean: {"title": "감사 추적", "file": "파일 이름", "id": "문서 ID", "requester": "요청한 사람", "signers": "서명자", "people": "%d명",
		"REQUESTED": "서명을 요청함", "SIGNED": "서명함", "COMPLETED": "서명이 완료됨", "signedAs": "서명한 이름: %s", "foot": "리펜 드라이브 전자 서명",
		"to": "%s에게"},
	delivery.English: {"title": "Audit trail", "file": "File name", "id": "Document ID", "requester": "Requested by", "signers": "Signers", "people": "%d",
		"REQUESTED": "Signatures requested", "SIGNED": "Signed", "COMPLETED": "Signing completed", "signedAs": "Signed as: %s", "foot": "Leafen Drive eSignature",
		"to": "To %s"},
}

// trailOf is the trail of a request all have signed.
func (api *API) trailOf(ctx context.Context, q querier, requester member, item *file, asked *signatureRequest) (signing.Trail, error) {
	language := asked.language
	if trailWords[language] == nil {
		language = api.languageOf(ctx, asked.requester)
	}
	words := trailWords[language]
	known := func(userID string) (name, address string) {
		person := api.userRecordByID(ctx, q, userID, member{})
		return person.DisplayName, person.EmailAddress
	}
	requesterName, requesterAddress := known(asked.requester)
	var asksOf []string
	for _, signer := range asked.signers {
		name, address := known(signer.user)
		if address == "" {
			address = name
		}
		asksOf = append(asksOf, address)
	}
	trail := signing.Trail{Title: words["title"], Foot: words["foot"], Facts: []signing.Fact{{Name: words["file"], Text: item.Name, Picture: asked.titlePicture},
		{Name: words["id"], Text: item.ID}, {Name: words["requester"], Text: requesterName}, {Name: words["signers"], Text: fmt.Sprintf(words["people"], len(asked.signers))}}}
	trail.Steps = append(trail.Steps, signing.Event{What: words["REQUESTED"], Who: requesterName, When: asked.told(asked.created, language),
		More: shown(requesterAddress, fmt.Sprintf(words["to"], strings.Join(asksOf, ", ")))})
	signers := append([]signatureSigner{}, asked.signers...)
	for len(signers) > 0 {
		// In the order they signed.
		first := 0
		for at := range signers {
			if signers[at].when < signers[first].when {
				first = at
			}
		}
		signer := signers[first]
		signers = append(signers[:first], signers[first+1:]...)
		name, address := known(signer.user)
		if name == signer.name {
			name = ""
		}
		trail.Steps = append(trail.Steps, signing.Event{What: words["SIGNED"], Who: signer.name, Picture: signer.signed.Pictures[signer.name],
			When: asked.told(signer.when, language), More: shown(name, address)})
	}
	trail.Steps = append(trail.Steps, signing.Event{What: words["COMPLETED"], Who: item.Name, Picture: asked.titlePicture, When: asked.told(Now(), language)})
	return trail, nil
}

// shown are the lines that say something.
func shown(lines ...string) []string {
	var said []string
	for _, line := range lines {
		if line != "" {
			said = append(said, line)
		}
	}
	return said
}

// told is a time as the trail writes it, where the requester is.
func (asked *signatureRequest) told(when, language string) string {
	at, err := time.Parse(time.RFC3339, when)
	if err != nil {
		return when
	}
	sign, off := "+", asked.zone
	if off < 0 {
		sign, off = "-", -off
	}
	zone := fmt.Sprintf("GMT%s%d:%02d", sign, off/60, off%60)
	local := at.UTC().Add(time.Duration(asked.zone) * time.Minute)
	if language == delivery.Korean {
		half := "오전"
		if local.Hour() >= 12 {
			half = "오후"
		}
		return fmt.Sprintf("%d. %d. %d. %s %s %s", local.Year(), local.Month(), local.Day(), half, local.Format("3:04:05"), zone)
	}
	return local.Format("Jan 2, 2006, 3:04:05 PM ") + zone
}

// tendSignatures writes signed files that couldn't be written as their last
// signer signed, and reminds those who haven't signed.
func (api *API) tendSignatures(ctx context.Context, now time.Time) error {
	db := api.store.DB()
	waiting, err := idsOf(ctx, db, `SELECT file_id FROM signature_requests INDEXED BY signature_requests_signed WHERE status = 'SIGNED'`)
	if err != nil {
		return err
	}
	var failed []error
	for _, id := range waiting {
		if err := api.writeSigned(ctx, id); err != nil {
			failed = append(failed, err)
		}
	}
	due, err := idsOf(ctx, db, `SELECT file_id FROM signature_requests INDEXED BY signature_requests_remind WHERE remind_time <> '' AND remind_time <= ?`,
		now.UTC().Format(timeLayout))
	if err != nil {
		return errors.Join(append(failed, err)...)
	}
	for _, id := range due {
		if err := inTransaction(ctx, db, func(tx querier) error { return api.remindSigners(ctx, tx, id, now) }); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// remindSigners asks those of a request who haven't signed again, and says
// when next: three times in all.
func (api *API) remindSigners(ctx context.Context, q querier, fileID string, now time.Time) error {
	asked, err := loadSignature(ctx, q, fileID)
	if err != nil {
		return err
	}
	var trashed bool
	if err := q.QueryRowContext(ctx, `SELECT trashed FROM files WHERE id = ?`, fileID).Scan(&trashed); err != nil {
		return err
	}
	if asked.status == "PENDING" && !trashed {
		for _, signer := range asked.signers {
			if signer.status != "PENDING" {
				continue
			}
			if err := api.tellSigner(ctx, q, asked.requester, fileID, signer, "signatureReminder", asked.message); err != nil {
				return err
			}
		}
		if err := logSignature(ctx, q, fileID, "", "REMINDED"); err != nil {
			return err
		}
	}
	_, err = q.ExecContext(ctx, `UPDATE signature_requests SET reminded = reminded + 1, remind_time = CASE WHEN status = 'PENDING' AND reminded + 1 < ? THEN ? ELSE '' END
		WHERE file_id = ?`, remindersMost, now.Add(remindEvery).UTC().Format(timeLayout), fileID)
	return err
}
