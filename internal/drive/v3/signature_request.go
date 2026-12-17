package v3

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/signing"
)

// signatureInput is a request as a client writes it: the places to sign, who
// each of their signers is, and what goes with it.
type signatureInput struct {
	signaturePlaces
	Title string `json:"title"`
	// Emails name each signer, in the order of their labels: an address, or
	// the ID of someone the drive suggests. A signer with no field isn't asked.
	Emails  []string `json:"signerEmails"`
	Message string   `json:"message"`
	// Language is the trail's, as the drive writes: ko or en.
	Language string `json:"language"`
	// Remind sends those who haven't signed a reminder every three days, for nine.
	Remind bool `json:"remind"`
	// Zone is the requester's minutes ahead of UTC, for the trail's times.
	Zone int `json:"zoneMinutes"`
	// TitlePicture is the title as a PNG, kept where the trail's letters lack one of it.
	TitlePicture []byte `json:"titlePicture"`
	// WarnOutside asks to be told before it goes outside the organization.
	WarnOutside bool `json:"leafenWarnOutside"`
	// SourceRevision names the version of the document the PDF was made of.
	SourceID       string `json:"sourceId"`
	SourceRevision string `json:"sourceRevisionId"`
}

// remindEvery and remindersMost are when reminders go out, as the original's.
const (
	remindEvery   = 72 * time.Hour
	remindersMost = 3
)

// check makes a request whole, or refuses it.
func (wanted *signatureInput) check() error {
	if err := wanted.signaturePlaces.check(); err != nil {
		return err
	}
	wanted.Title = strings.Join(strings.Fields(wanted.Title), " ")
	if wanted.Title == "" || utf8.RuneCountInString(wanted.Title) > 255 {
		return invalid("A request needs a title of at most 255 letters.")
	}
	if utf8.RuneCountInString(wanted.Message) > 5000 {
		return invalid("A message has at most 5000 letters.")
	}
	if wanted.Zone < -14*60 || wanted.Zone > 14*60 {
		return invalid("Invalid value for zoneMinutes.")
	}
	if len(wanted.TitlePicture) > 0 && (signing.HasLetters(wanted.Title) || !pictureOfText(wanted.TitlePicture)) {
		wanted.TitlePicture = nil
	}
	// Those with no field are left out, and the fields name who is left.
	signs, moved := map[int]bool{}, map[int]int{}
	for _, field := range wanted.Fields {
		signs[field.Signer] = signs[field.Signer] || field.Type == "signature"
	}
	var labels, emails []string
	for at, label := range wanted.Signers {
		signed, has := signs[at]
		if !has {
			continue
		}
		if !signed {
			return invalid("Each signer needs a signature field: " + label + " has none.")
		}
		email := ""
		if at < len(wanted.Emails) {
			email = strings.TrimSpace(wanted.Emails[at])
		}
		if email == "" {
			return invalid("Each signer needs an address: " + label + " has none.")
		}
		moved[at] = len(labels)
		labels, emails = append(labels, label), append(emails, email)
	}
	if len(labels) == 0 {
		return invalid("A request needs a signature field.")
	}
	for at := range wanted.Fields {
		wanted.Fields[at].Signer = moved[wanted.Fields[at].Signer]
	}
	wanted.Signers, wanted.Emails = labels, emails
	return nil
}

// pictureOfText says whether bytes are a text's picture as it may be kept.
func pictureOfText(data []byte) bool {
	if len(data) > textPictureMost {
		return false
	}
	_, _, err := signing.PictureSize(data)
	return err == nil
}

// mostSigned is the largest PDF signatures are asked of.
const mostSigned = 64 << 20

// contentOf reads the bytes of one of an item's versions.
func (api *API) contentOf(ctx context.Context, fileID, revision string) ([]byte, error) {
	r, err := scanRevision(api.store.DB().QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, fileID, revision))
	if err != nil {
		return nil, err
	}
	if r.size > mostSigned {
		return nil, invalid("Signatures are asked of PDFs of at most 64 MB.")
	}
	content, err := api.openContent(ctx, r.key)
	if err != nil {
		return nil, err
	}
	defer content.Close()
	return io.ReadAll(io.LimitReader(content, mostSigned+1))
}

// refusedPaper is why a PDF can't be signed, as a client reads it.
func refusedPaper(err error) error {
	switch {
	case errors.Is(err, signing.ErrProtected):
		return &apiError{status: http.StatusBadRequest, reason: "pdfProtected", message: "The PDF is protected by a password or a permission, so it can't be signed."}
	case errors.Is(err, signing.ErrUnreadable):
		return &apiError{status: http.StatusBadRequest, reason: "pdfUnreadable", message: "The PDF can't be read, so it can't be signed."}
	case errors.Is(err, signing.ErrUnavailable):
		return &apiError{status: http.StatusServiceUnavailable, reason: "signingUnavailable", message: "The PDF couldn't be worked on now; try again."}
	}
	return err
}

// requestSignature asks people to sign a PDF: a copy of it is made for the
// request beside it, locked, and shared with them.
func (api *API) requestSignature(response http.ResponseWriter, request *http.Request, person member) {
	var wanted signatureInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	source, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	// With no fields of its own it asks by those kept with the PDF, under its name.
	if len(wanted.Fields) == 0 {
		if wanted.signaturePlaces, err = savedPlaces(ctx, api.store.DB(), id); err != nil {
			writeBackendError(response)
			return
		}
	}
	if strings.TrimSpace(wanted.Title) == "" {
		wanted.Title = source.Name
	}
	if err := wanted.check(); err != nil {
		writeFailure(response, err)
		return
	}
	if !maySignWith(source, role) || !source.HeadRevision.Valid {
		writeFailure(response, forbidden("insufficientFilePermissions", "Signatures are asked of a PDF one can edit and copy, that isn't locked."))
		return
	}
	// Whether it can be signed is found out now, not once everyone has signed.
	pdf, err := api.contentOf(ctx, source.ID, source.HeadRevision.String)
	if err == nil {
		var pages []signing.Size
		if pages, err = api.paper.Pages(ctx, pdf); err == nil {
			for _, field := range wanted.Fields {
				if field.Page >= len(pages) {
					err = invalid("A field is on a page the PDF hasn't.")
				}
			}
		}
	}
	if err == nil {
		_, err = api.paper.Write(ctx, pdf, nil, nil)
	}
	if err != nil {
		writeFailure(response, refusedPaper(err))
		return
	}
	var made string
	err = inTransaction(ctx, api.store.DB(), func(tx querier) error {
		made, err = api.askToSign(ctx, tx, person, id, source.HeadRevision.String, &wanted)
		return err
	})
	if !api.answerRefused(response, id, err) {
		return
	}
	item, role, err := api.find(ctx, api.store.DB(), person, made, "reader")
	if !api.answerFind(response, made, err) {
		return
	}
	api.answerSignature(response, request, person, item, role)
}

// copyToSign makes the copy of a PDF that a request is of, and answers it
// with the PDF it was made of.
func (api *API) copyToSign(ctx context.Context, q querier, person member, id, revision, title string) (item *file, role string, source *file, err error) {
	source, role, err = api.find(ctx, q, person, id, "writer")
	if err != nil {
		return nil, "", nil, err
	}
	if !maySignWith(source, role) {
		return nil, "", nil, forbidden("insufficientFilePermissions", "Signatures are asked of a PDF one can edit and copy, that isn't locked.")
	}
	found, err := scanRevision(q.QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, source.ID, revision))
	if err != nil {
		return nil, "", nil, err
	}
	kind := pdfType
	copied := metadata{Name: &title, MimeType: &kind}
	if source.Parent.Valid {
		// Beside the PDF where the person may add there, else in their My Drive.
		if parent, _, err := api.find(ctx, q, person, source.Parent.String, "writer"); err == nil && parent.isFolder() {
			copied.Parents = []string{parent.ID}
		}
	}
	made, err := api.insertFile(ctx, q, person, copied, found.content(pdfType))
	if err != nil {
		return nil, "", nil, err
	}
	if err := api.roomFor(ctx, q, made, found.size); err != nil {
		return nil, "", nil, err
	}
	if err := copyThumbnail(ctx, q, source.ID, made); err != nil {
		return nil, "", nil, err
	}
	item, role, err = api.find(ctx, q, person, made, "writer")
	return item, role, source, err
}

// askToSign makes the request's copy and asks its signers.
func (api *API) askToSign(ctx context.Context, q querier, person member, id, revision string, wanted *signatureInput) (string, error) {
	item, role, source, err := api.copyToSign(ctx, q, person, id, revision, wanted.Title)
	if err != nil {
		return "", err
	}
	made := item.ID
	places, err := json.Marshal(wanted.signaturePlaces)
	if err != nil {
		return "", err
	}
	origin, originRevision := source.ID, revision
	if wanted.SourceID != "" {
		// The document the PDF was made of, for whoever asked to find it again.
		if _, _, err := api.find(ctx, q, person, wanted.SourceID, "reader"); err != nil {
			return "", err
		}
		origin, originRevision = wanted.SourceID, wanted.SourceRevision
	}
	now, remind := time.Now(), ""
	if wanted.Remind {
		remind = now.Add(remindEvery).UTC().Format(timeLayout)
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO signature_requests (file_id, requester_id, source_id, source_revision, revision, status, places, message,
		language, zone, title_picture, remind_time, created_time) VALUES (?, ?, ?, ?, ?, 'PENDING', ?, ?, ?, ?, ?, ?, ?)`, made, person.UserID, origin, originRevision,
		item.HeadRevision.String, string(places), wanted.Message, wanted.Language, wanted.Zone, wanted.TitlePicture, remind, now.UTC().Format(timeLayout)); err != nil {
		return "", err
	}
	for at, label := range wanted.Signers {
		if err := api.askSigner(ctx, q, person, item, role, wanted, at, label); err != nil {
			return "", err
		}
	}
	lock := restriction{ReadOnly: true, Reason: "signature", User: person.UserID, Time: Now(), System: true}
	if err := setRestrictions(ctx, q, made, true, lock); err != nil {
		return "", err
	}
	if err := logSignature(ctx, q, made, person.UserID, "REQUESTED"); err != nil {
		return "", err
	}
	if err := api.record(ctx, q, person, item, "leafenSignature", map[string]any{"event": "REQUEST"}); err != nil {
		return "", err
	}
	return made, noteChange(ctx, q, made)
}

// askSigner lets one signer open the request's copy, and tells them of it: an
// account by its notice, an address with none by an invitation to come.
func (api *API) askSigner(ctx context.Context, q querier, person member, item *file, role string, wanted *signatureInput, at int, label string) error {
	email := wanted.Emails[at]
	signer := signatureSigner{position: at, label: label}
	known, found, err := api.personFor(ctx, person, email)
	if err != nil {
		return err
	}
	if found {
		signer.user = known
	}
	switch {
	case found && known == person.UserID:
		// Whoever asks may sign too.
	default:
		given, err := api.grant(ctx, q, person, item, role, permissionInput{Type: "user", Role: "reader", EmailAddress: email, warn: wanted.WarnOutside, unlisted: true}, false, false)
		var refusal *apiError
		switch {
		case errors.As(err, &refusal) && refusal.reason == "cannotDowngradeInheritedPermission" && found:
			// They have more already, by the folder it is in.
		case err != nil:
			return err
		default:
			signer.permission, signer.user = given.rowID, given.userID
		}
	}
	if signer.user == "" {
		signer.address = strings.ToLower(email)
	}
	var twice bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM signature_signers WHERE file_id = ? AND (user_id = ? AND user_id <> '' OR address = ? AND address <> ''))`,
		item.ID, signer.user, signer.address).Scan(&twice); err != nil {
		return err
	}
	if twice {
		return about(invalid("Each signer is someone else: "+email+" is named twice."), email)
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO signature_signers (file_id, position, label, permission_id, user_id, address) VALUES (?, ?, ?, ?, ?, ?)`,
		item.ID, at, label, signer.permission, nilIfEmpty(signer.user), signer.address); err != nil {
		return err
	}
	return api.tellSigner(ctx, q, person.UserID, item.ID, signer, "signatureRequest", wanted.Message)
}

// tellSigner asks a signer to sign, at first or again.
func (api *API) tellSigner(ctx context.Context, q querier, requester, fileID string, signer signatureSigner, kind, message string) error {
	if signer.user == "" {
		return api.invite(ctx, q, member{Identity: account.Identity{UserID: requester}}, signer.permission, fileID, signer.address, kind, message)
	}
	return tell(ctx, q, notice{user: signer.user, kind: kind, file: fileID, actor: requester, message: message, ref: fileID})
}

// tryToAsk makes the copy a request would be of and shares it with each
// signer, for a try to undo: neither the PDF's pages nor its fields are read.
func (api *API) tryToAsk(ctx context.Context, q querier, person member, fileID string, emails []string) error {
	source, _, err := api.find(ctx, q, person, fileID, "reader")
	if err != nil {
		return err
	}
	item, role, _, err := api.copyToSign(ctx, q, person, source.ID, source.HeadRevision.String, source.Name)
	if err != nil {
		return err
	}
	for _, email := range emails {
		known, found, err := api.personFor(ctx, person, email)
		if err != nil {
			return err
		}
		if found && known == person.UserID {
			continue
		}
		_, err = api.grant(ctx, q, person, item, role, permissionInput{Type: "user", Role: "reader", EmailAddress: email}, false, false)
		var refusal *apiError
		if errors.As(err, &refusal) && refusal.reason == "cannotDowngradeInheritedPermission" && found {
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}
