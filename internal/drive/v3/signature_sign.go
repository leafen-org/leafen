package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/drive/signing"
)

// signInput is what a signer gives: their name, their signature and initials,
// and the words of their text fields, by field.
type signInput struct {
	Name      string            `json:"name"`
	Signature *signedMark       `json:"signature"`
	Initials  *signedMark       `json:"initials"`
	Texts     map[string]string `json:"texts"`
	Pictures  map[string][]byte `json:"pictures"`
	Zone      int               `json:"zoneMinutes"`
}

// check keeps a mark to what can be drawn, nil for none.
func (mark *signedMark) check() (*signedMark, error) {
	if mark == nil {
		return nil, nil
	}
	if len(mark.Strokes) == 0 {
		text := strings.Join(strings.Fields(mark.Text), " ")
		if text == "" {
			return nil, nil
		}
		if utf8.RuneCountInString(text) > signedNameMost {
			return nil, invalid("A signature has at most 200 letters.")
		}
		return &signedMark{Text: text}, nil
	}
	spots := 0
	for _, stroke := range mark.Strokes {
		spots += len(stroke)
		for at := range stroke {
			for side := range stroke[at] {
				if math.IsNaN(stroke[at][side]) {
					return nil, invalid("A signature's strokes are in parts of its width and height, 0 to 1.")
				}
				stroke[at][side] = math.Min(math.Max(stroke[at][side], 0), 1)
			}
		}
	}
	if len(mark.Strokes) > strokesMost || spots > spotsMost {
		return nil, invalid("The signature is drawn in too many lines.")
	}
	if !(mark.Aspect > 0.05 && mark.Aspect < 50) {
		return nil, invalid("Invalid value for a signature's aspect.")
	}
	return &signedMark{Strokes: mark.Strokes, Aspect: mark.Aspect}, nil
}

// fill makes what a signer gives whole for their fields, refusing a field
// left empty.
func (wanted *signInput) fill(fields []signatureField, position int) (signedWith, error) {
	signed := signedWith{Texts: map[string]string{}, Pictures: map[string][]byte{}}
	wanted.Name = strings.Join(strings.Fields(wanted.Name), " ")
	if wanted.Name == "" || utf8.RuneCountInString(wanted.Name) > signedNameMost {
		return signed, invalid("A signer gives their name, of at most 200 letters.")
	}
	if wanted.Zone < -14*60 || wanted.Zone > 14*60 {
		return signed, invalid("Invalid value for zoneMinutes.")
	}
	var err error
	if signed.Signature, err = wanted.Signature.check(); err != nil {
		return signed, err
	}
	if signed.Initials, err = wanted.Initials.check(); err != nil {
		return signed, err
	}
	signed.Date = time.Now().UTC().Add(time.Duration(wanted.Zone) * time.Minute).Format("2006-01-02")
	texts := []string{wanted.Name}
	for _, field := range fields {
		if field.Signer != position {
			continue
		}
		switch field.Type {
		case "signature":
			if signed.Signature == nil {
				return signed, invalid("A signature field is empty.")
			}
		case "initials":
			if signed.Initials == nil {
				return signed, invalid("An initials field is empty.")
			}
		case "text":
			text := strings.Join(strings.Fields(wanted.Texts[field.ID]), " ")
			if text == "" || utf8.RuneCountInString(text) > signedTextMost {
				return signed, invalid("A text field takes 1 to 1000 letters.")
			}
			signed.Texts[field.ID] = text
			texts = append(texts, text)
		}
	}
	for _, mark := range []*signedMark{signed.Signature, signed.Initials} {
		if mark != nil && mark.Text != "" {
			texts = append(texts, mark.Text)
		}
	}
	for _, text := range texts {
		if picture := wanted.Pictures[text]; len(picture) > 0 && !signing.HasLetters(text) && pictureOfText(picture) {
			signed.Pictures[text] = picture
		}
	}
	return signed, nil
}

// signatureTx runs a change of a file's signature request in one transaction,
// and answers the request after it.
func (api *API) signatureTx(response http.ResponseWriter, request *http.Request, person member,
	work func(ctx context.Context, q querier, item *file, role string, asked *signatureRequest) error) bool {
	id := request.PathValue("fileId")
	ctx := request.Context()
	err := inTransaction(ctx, api.store.DB(), func(tx querier) error {
		item, role, err := api.find(ctx, tx, person, id, "reader")
		if err != nil {
			return err
		}
		asked, err := loadSignature(ctx, tx, item.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return &apiError{status: http.StatusNotFound, reason: "notFound", message: "No signatures are asked of this file."}
		}
		if err != nil {
			return err
		}
		if err := work(ctx, tx, item, role, asked); err != nil {
			return err
		}
		return noteChange(ctx, tx, item.ID)
	})
	return api.answerRefused(response, id, err)
}

// answerRequest answers the request after a change of it.
func (api *API) answerRequest(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	item, role, err := api.find(request.Context(), api.store.DB(), person, id, "reader")
	if api.answerFind(response, id, err) {
		api.answerSignature(response, request, person, item, role)
	}
}

// errNotAsked refuses one who isn't waited for.
func errNotAsked() error {
	return &apiError{status: http.StatusForbidden, reason: "notASigner", message: "This file doesn't wait for the user's signature."}
}

// sign takes a signer's signature; the last one's has the signed file written.
// A signature is given by its person's own hand: nothing that acts for them —
// an agent with their key, an app, a program with a password of theirs — can.
func (api *API) sign(response http.ResponseWriter, request *http.Request, person member) {
	if person.Key() || person.App.ID != "" || person.PasswordID != "" {
		writeForbidden(response, "signedByHand", "A signature is given by its person on their own screen, not for them.")
		return
	}
	var wanted signInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	all := false
	if !api.signatureTx(response, request, person, func(ctx context.Context, q querier, item *file, _ string, asked *signatureRequest) error {
		signer := asked.waitsFor(person.UserID)
		if signer == nil {
			return errNotAsked()
		}
		signed, err := wanted.fill(asked.places.Fields, signer.position)
		if err != nil {
			return err
		}
		kept, err := json.Marshal(signed)
		if err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE signature_signers SET status = 'SIGNED', name = ?, signed = ?, signed_time = ? WHERE file_id = ? AND position = ?`,
			wanted.Name, string(kept), Now(), item.ID, signer.position); err != nil {
			return err
		}
		if err := logSignature(ctx, q, item.ID, person.UserID, "SIGNED"); err != nil {
			return err
		}
		if err := api.record(ctx, q, person, item, "leafenSignature", map[string]any{"event": "SIGN"}); err != nil {
			return err
		}
		all = true
		for _, other := range asked.signers {
			all = all && (other.position == signer.position || other.status == "SIGNED")
		}
		if all {
			_, err = q.ExecContext(ctx, `UPDATE signature_requests SET status = 'SIGNED', remind_time = '' WHERE file_id = ?`, item.ID)
		}
		return err
	}) {
		return
	}
	if all {
		// One that can't be written now is written in the hourly upkeep.
		if err := api.writeSigned(context.WithoutCancel(request.Context()), request.PathValue("fileId")); err != nil {
			log.Printf("drive: a signed file isn't written yet, and is tried again within the hour: %v", err)
		}
	}
	api.answerRequest(response, request, person)
}

// declineSignature ends a request by a signer who won't sign.
func (api *API) declineSignature(response http.ResponseWriter, request *http.Request, person member) {
	if api.signatureTx(response, request, person, func(ctx context.Context, q querier, item *file, _ string, asked *signatureRequest) error {
		signer := asked.waitsFor(person.UserID)
		if signer == nil {
			return errNotAsked()
		}
		if _, err := q.ExecContext(ctx, `UPDATE signature_signers SET status = 'DECLINED', signed_time = ? WHERE file_id = ? AND position = ?`,
			Now(), item.ID, signer.position); err != nil {
			return err
		}
		return api.endSignature(ctx, q, person, item, asked, "DECLINED", "DECLINE")
	}) {
		api.answerRequest(response, request, person)
	}
}

// cancelSignature takes a request back.
func (api *API) cancelSignature(response http.ResponseWriter, request *http.Request, person member) {
	if api.signatureTx(response, request, person, func(ctx context.Context, q querier, item *file, role string, asked *signatureRequest) error {
		if asked.status != "PENDING" {
			return invalid("The request is no longer open.")
		}
		if !mayCancelSignature(asked, item, role, person) {
			return forbidden("insufficientFilePermissions", "Only whoever asked for the signatures, or the file's owner, can cancel the request.")
		}
		return api.endSignature(ctx, q, person, item, asked, "CANCELED", "CANCEL")
	}) {
		api.answerRequest(response, request, person)
	}
}

// endSignature ends a request before all have signed: its file's lock goes,
// and whoever else is in it is told.
func (api *API) endSignature(ctx context.Context, q querier, person member, item *file, asked *signatureRequest, status, event string) error {
	if _, err := q.ExecContext(ctx, `UPDATE signature_requests SET status = ?, remind_time = '', completed_time = ? WHERE file_id = ?`, status, Now(), item.ID); err != nil {
		return err
	}
	if err := setRestrictions(ctx, q, item.ID, false, restriction{}); err != nil {
		return err
	}
	if err := logSignature(ctx, q, item.ID, person.UserID, status); err != nil {
		return err
	}
	if err := api.record(ctx, q, person, item, "leafenSignature", map[string]any{"event": event}); err != nil {
		return err
	}
	return asked.tellAll(ctx, q, person.UserID, status)
}

// tellAll tells the requester and the signers who have an account how a
// request ended, each once.
func (asked *signatureRequest) tellAll(ctx context.Context, q querier, actor, status string) error {
	told := map[string]bool{"": true}
	people := []string{asked.requester}
	for _, signer := range asked.signers {
		people = append(people, signer.user)
	}
	for _, userID := range people {
		if told[userID] {
			continue
		}
		told[userID] = true
		if err := tell(ctx, q, notice{user: userID, kind: "signatureResult", file: asked.fileID, actor: actor, role: status, ref: asked.fileID}); err != nil {
			return err
		}
	}
	return nil
}
