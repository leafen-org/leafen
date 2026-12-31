package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// "이메일로 사본 받기" after a form is sent, as its submit screen offers: a
// signed-in respondent gets their answers
// at their account's address, when the server can send email. The response
// is the one their submit request made — its request id names it, as the
// submit did (formSubmissionRowID) — and the copy goes to the one who gave
// it alone, who the request id doesn't prove: an app or an agent makes its
// own, which may be guessed. An answer that says who gave it is asked for by
// them; an anonymous one, whose respondent nothing here remembers, with the
// ticket its submit answered (newFormCopyTicket). A copy asked for again in
// the same submit window isn't mailed again, and a respondent's copies share
// that window's limit.

// errFormAnswerUnknown is an answer its asker may have no copy of: none by
// that request, another's, or an anonymous one without its ticket. They read
// the same, so asking tells nothing of another's answer.
var errFormAnswerUnknown = fmt.Errorf("%w: no answer of theirs", errFormNotFound)

const (
	formCopyTicketKind = "form-copy:v1"
	// formCopyTicketLasts is how long an anonymous answer's copy may be asked for.
	formCopyTicketLasts    = time.Hour
	maxFormCopyTicketBytes = 1024
)

// formCopyTicket is what an anonymous answer's submit hands the screen that
// sent it, sealed, to ask for its copy with: the answer, and until when. It
// never says who gave the answer, and the server keeps none of it.
type formCopyTicket struct {
	Kind    string `json:"kind"`
	RowID   string `json:"rowId"`
	Expires int64  `json:"expires"`
}

// newFormCopyTicket makes an anonymous answer's ticket. The answer is in by
// now, so one that can't be made leaves only its copy unoffered.
func newFormCopyTicket(app core.App, rowID string) string {
	raw, err := json.Marshal(formCopyTicket{
		Kind: formCopyTicketKind, RowID: rowID, Expires: time.Now().Add(formCopyTicketLasts).UnixMilli(),
	})
	if err != nil {
		return ""
	}
	sealed, err := encryptAdministratorSetting(app, cipherFormCopyTicket, string(raw))
	if err != nil {
		app.Logger().Warn("leafen: an anonymous answer went without its copy's ticket", "error", err)
		return ""
	}
	return sealed
}

// formCopyTicketHolds says a ticket is this answer's and still lasts.
func formCopyTicketHolds(app core.App, sealed, rowID string) bool {
	if sealed == "" || len(sealed) > maxFormCopyTicketBytes {
		return false
	}
	raw, err := decryptAdministratorSetting(app, sealed)
	if err != nil {
		return false
	}
	ticket := formCopyTicket{}
	return json.Unmarshal([]byte(raw), &ticket) == nil && ticket.Kind == formCopyTicketKind &&
		ticket.RowID == rowID && ticket.Expires > time.Now().UnixMilli()
}

// formAnswerAskedBy finds the answer a request made, asked for by the one
// who gave it, and whom its copies count for: them, or an anonymous answer
// itself, its respondent being written beside it nowhere, not even here.
func formAnswerAskedBy(app core.App, link storedFormLink, principalID, requestID, ticket string) (rowID, counted string, err error) {
	if rowID, err = formSubmissionRowID(app, link.ID, requestID); err != nil {
		return "", "", err
	}
	author := ""
	found, err := queryRow(app.DB().NewQuery(`
		SELECT [[page]].[[created_by]] FROM {{leafen_database_rows}} AS [[row]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[row]].[[id]]
		WHERE [[row]].[[id]] = {:row} AND [[row]].[[data_source_id]] = {:source}
	`).Bind(dbx.Params{"row": rowID, "source": link.DataSourceID}), &author)
	switch {
	case err != nil:
		return "", "", err
	case found && author == principalID:
		return rowID, principalID, nil
	case found && author == leafenAnonymousAuthorID && formCopyTicketHolds(app, ticket, rowID):
		return rowID, "answer\x00" + rowID, nil
	}
	return "", "", errFormAnswerUnknown
}

// formResponseCopyAvailable says whether a form's submit screen offers a
// copy: to someone signed in with an address for it to go to, on a server
// that sends email.
func formResponseCopyAvailable(app core.App, principalID string) bool {
	if principalID == "" {
		return false
	}
	settings, err := loadAdministratorSettings(app)
	// dropped read: an offer only; unread, the response copy isn't offered this time
	if err != nil || !notificationEmailConfigured(settings) {
		return false
	}
	address, err := formResponseCopyAddress(app, principalID)
	// dropped read: as above
	return err == nil && address != ""
}

// formResponseCopyAddress is where a respondent's copies go, or "" for an
// account without an email address.
func formResponseCopyAddress(app core.App, principalID string) (string, error) {
	user, err := app.FindRecordById("users", principalID)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(user.GetString("email")), nil
}

func sendFormResponseCopy(request *http.Request, app core.App, principalID string, input formResponseCopyRequest) (formResponseCopyResponse, error) {
	token, err := normalizeFormIdentifier(input.Token)
	if err != nil {
		return formResponseCopyResponse{}, err
	}
	requestID := strings.TrimSpace(input.RequestID)
	if requestID == "" || len(requestID) > maxFormRequestIDBytes {
		return formResponseCopyResponse{}, errFormInvalid
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return formResponseCopyResponse{}, err
	}
	if !notificationEmailConfigured(settings) {
		return formResponseCopyResponse{}, refuse(errFormForbidden, "this server isn't set up to send email")
	}
	link, err := loadStoredFormLinkByToken(app, token)
	if err != nil {
		return formResponseCopyResponse{}, err
	}
	rowID, counted, err := formAnswerAskedBy(app, link, principalID, requestID, strings.TrimSpace(input.CopyTicket))
	if err != nil {
		return formResponseCopyResponse{}, err
	}
	recipient, err := formResponseCopyAddress(app, principalID)
	if err != nil {
		return formResponseCopyResponse{}, refusedUnlessStorage(errFormForbidden, err)
	}
	if recipient == "" {
		return formResponseCopyResponse{}, refuse(errFormForbidden, "your account has no email address for it to go to")
	}
	source, err := loadAskedFormSource(app, link)
	if err != nil {
		return formResponseCopyResponse{}, err
	}
	language, err := serverTextLanguageIn(request.Context(), app, principalID)
	if err != nil {
		return formResponseCopyResponse{}, err
	}
	if strings.TrimSpace(source.Form.Title) == "" {
		// A form without its own title goes by its database's name.
		// dropped read: the name only heads the respondent's copy; unread, it
		// goes without one.
		_, _ = queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source}`).
			Bind(dbx.Params{"source": link.DataSourceID}), &source.Form.Title)
	}
	subject, body := formResponseCopyContent(app, source, rowID, language)
	password, err := decryptAdministratorSetting(app, settings.SMTPPasswordCipher)
	if err != nil {
		return formResponseCopyResponse{}, err
	}
	// Marked as mailed once it is ready to go: a copy that couldn't be written
	// isn't taken for a sent one when it is asked for again.
	admitted, again, err := admitFormResponseCopy(app, counted, rowID)
	if err != nil {
		return formResponseCopyResponse{}, err
	}
	if again {
		return formResponseCopyResponse{Sent: true}, nil
	}
	if !admitted {
		return formResponseCopyResponse{}, errFormRateLimit
	}
	// The mail server answers in its own time; after it goes at most the one mark of this copy.
	giveTurnsBack(request)
	if outcome, err := sendConfiguredSMTP(settings, password, recipient, buildAuthEmail(settings, recipient, subject, body)); err != nil {
		logNotificationEmailFailure(app, "form.response_copy", err)
		// A copy the server surely did not hand over may be asked for again.
		if outcome == smtpDeliverySettledFailure {
			_, _ = app.DB().NewQuery(`
				DELETE FROM {{leafen_form_submission_admission_logical_ids}}
				WHERE [[key_digest]] = {:keyDigest} AND [[logical_digest]] = {:logicalDigest}
			`).Bind(dbx.Params{
				"keyDigest":     formSubmissionAdmissionDigest(formActionResponseCopy, counted),
				"logicalDigest": formSubmissionAdmissionDigest(rowID),
			}).Execute()
		}
		return formResponseCopyResponse{}, errorCode(errorCodeEmailDeliveryFailed)
	}
	return formResponseCopyResponse{Sent: true}, nil
}

// formResponseCopyContent is the copy's subject and its lines: the form's
// title, then each shown question and the answer given, as it reads.
func formResponseCopyContent(app core.App, source formSource, rowID, language string) (string, string) {
	title := strings.TrimSpace(source.Form.Title)
	korean := language == accountLanguageKo
	if title == "" {
		title = map[bool]string{true: "폼", false: "Form"}[korean]
	}
	subject := map[bool]string{true: title + " 응답 사본", false: "Your response to " + title}[korean]
	properties := make(map[string]storedFormProperty, len(source.Properties))
	for _, property := range source.Properties {
		properties[property.ID] = property
	}
	lines := []string{title, ""}
	for _, question := range source.Form.Questions {
		property, known := properties[question.PropertyID]
		if question.Hidden || !known {
			continue
		}
		label := strings.TrimSpace(question.Label)
		if label == "" {
			label = property.Name
		}
		answer := formResponseCopyAnswer(app, rowID, language, property)
		// A question its condition left out was not asked.
		if answer == "" && question.ConditionGroupID != "" {
			continue
		}
		if answer == "" {
			answer = "—"
		}
		lines = append(lines, label, answer, "")
	}
	return subject, strings.Join(lines, "\r\n")
}

// formResponseCopyAnswer reads an answer as its person or page names, or as
// the row's value reads. Anyone the form reaches may have answered it: a
// person without a name isn't told them by their address.
func formResponseCopyAnswer(app core.App, rowID, language string, property storedFormProperty) string {
	if property.Type != graphValueTypePerson && property.Type != graphValueTypeRelation {
		return appEventRowValueText(app, rowID, property.ID, property.Type, property.Config)
	}
	var raw string
	// dropped read: a copy's words only; unread, the answer reads empty in the copy
	if err := app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
		Bind(dbx.Params{"row": rowID, "property": property.ID}).Row(&raw); err != nil {
		return ""
	}
	ids := []string{}
	if json.Unmarshal([]byte(raw), &ids) != nil {
		var single string
		if json.Unmarshal([]byte(raw), &single) != nil || single == "" {
			return ""
		}
		ids = []string{single}
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		name := ""
		// dropped read: names only word the respondent's copy of their answer;
		// one unread is left out of it.
		query := app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`)
		if property.Type == graphValueTypePerson {
			query = app.DB().NewQuery(`SELECT COALESCE(NULLIF(` + accountNameSQL("users") + `, ''), {:unnamed}) FROM {{users}} WHERE [[id]] = {:id}`)
		}
		_, _ = queryRow(query.Bind(dbx.Params{"id": id, "unnamed": personWithoutName(id, language)}), &name) // dropped read: as above
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

// admitFormResponseCopy keeps the copies counted for one — a respondent, or
// an anonymous answer alone (formAnswerAskedBy) — within the form submit
// window's limit and says when this response was already mailed in it.
func admitFormResponseCopy(app core.App, counted, rowID string) (admitted, again bool, err error) {
	keyDigest := formSubmissionAdmissionDigest(formActionResponseCopy, counted)
	logicalDigest := formSubmissionAdmissionDigest(rowID)
	now := time.Now().UTC().UnixMilli()
	resetAt := now + int64(formSubmissionAdmissionWindowSeconds)*1000
	err = app.RunInTransaction(func(txApp core.App) error {
		if err := cleanupExpiredFormSubmissionAdmission(txApp, now); err != nil {
			return err
		}
		window := storedFormSubmissionAdmissionWindow{}
		err := txApp.DB().NewQuery(`
			SELECT [[key_digest]], [[reset_at]] FROM {{leafen_form_submission_admission_windows}}
			WHERE [[key_digest]] = {:keyDigest}
		`).Bind(dbx.Params{"keyDigest": keyDigest}).One(&window)
		if errors.Is(err, sql.ErrNoRows) {
			return createFormSubmissionAdmissionWindow(txApp, keyDigest, logicalDigest, resetAt, now, &admitted)
		}
		if err != nil {
			return err
		}
		summary := storedFormSubmissionAdmissionSummary{}
		if err := txApp.DB().NewQuery(`
			SELECT COUNT(*) AS [[logical_count]], COALESCE(MAX([[logical_digest]] = {:logicalDigest}), 0) AS [[duplicate]]
			FROM {{leafen_form_submission_admission_logical_ids}} WHERE [[key_digest]] = {:keyDigest}
		`).Bind(dbx.Params{"keyDigest": keyDigest, "logicalDigest": logicalDigest}).One(&summary); err != nil {
			return err
		}
		if summary.Duplicate == 1 {
			again = true
			return nil
		}
		if summary.Count >= maxFormSubmissionAdmission {
			return nil
		}
		if err := insertFormSubmissionAdmissionLogicalID(txApp, keyDigest, logicalDigest, now); err != nil {
			return err
		}
		admitted = true
		return nil
	})
	return admitted, again, err
}
