package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

// Electronic signatures: an editor puts fields on a PDF for up to ten signers
// and asks them to sign. The request is of a copy of the PDF made for it,
// locked and shared with the signers, each of whom fills in their own fields;
// once all have signed, the server writes what they signed into the PDF with a
// page that tells who and when. A signer who declines ends the request, and so
// does whoever asked by canceling it. The Drive API has none of this: the
// resource is Leafen's, beside the file's.

const (
	signersMost    = 10
	signFieldsMost = 200
	// What one signer gives: their name, a text field's words, and a
	// drawing's lines and spots.
	signedNameMost  = 200
	signedTextMost  = 1000
	strokesMost     = 200
	spotsMost       = 6000
	textPictureMost = 200 << 10
)

var signatureTypes = []string{"signature", "initials", "name", "text", "date"}

// check refuses places that can't be signed, and gives each field an ID.
func (places *signaturePlacesWire) check() error {
	if len(places.Signers) == 0 || len(places.Signers) > signersMost {
		return invalid("A request has 1 to 10 signers.")
	}
	if len(places.Fields) > signFieldsMost {
		return invalid("A PDF has at most 200 fields.")
	}
	for at, label := range places.Signers {
		label = strings.Join(strings.Fields(label), " ")
		if label == "" || utf8.RuneCountInString(label) > 100 {
			return invalid("Each signer needs a label of at most 100 letters.")
		}
		places.Signers[at] = label
	}
	known := map[string]bool{}
	for at := range places.Fields {
		field := &places.Fields[at]
		if !slices.Contains(signatureTypes, field.Type) {
			return invalid("Invalid value for a field's type: " + field.Type)
		}
		if field.Signer < 0 || field.Signer >= len(places.Signers) || field.Page < 0 {
			return invalid("A field is for no signer, or on no page, of the request.")
		}
		for _, part := range []float64{field.Rect.X, field.Rect.Y, field.Rect.W, field.Rect.H} {
			if math.IsNaN(part) || part < 0 || part > 1 {
				return invalid("A field's place is in parts of its page, 0 to 1.")
			}
		}
		if field.Rect.W <= 0 || field.Rect.H <= 0 || field.Rect.X+field.Rect.W > 1.001 || field.Rect.Y+field.Rect.H > 1.001 {
			return invalid("A field's place runs past its page.")
		}
		if utf8.RuneCountInString(field.Label) > 200 {
			return invalid("A field's label has at most 200 letters.")
		}
		if field.FontSize != 0 {
			field.FontSize = math.Min(math.Max(field.FontSize, 6), 72)
		}
		if field.ID == "" || known[field.ID] || len(field.ID) > 64 {
			field.ID = NewID()
		}
		known[field.ID] = true
	}
	return nil
}

// signatureRequest is a request as it is kept.
type signatureRequest struct {
	fileID, requester, source, sourceRevision, revision, status string
	message, language, created                                  string
	completed                                                   sql.NullString
	zone                                                        int
	titlePicture                                                []byte
	places                                                      signaturePlacesWire
	signers                                                     []signatureSigner
}

// signatureSigner is someone a request asks.
type signatureSigner struct {
	position                                             int
	label, permission, user, address, status, name, when string
	signed                                               signatureSignedWire
}

// loadSignature reads the request a file is of, sql.ErrNoRows for none.
func loadSignature(ctx context.Context, q querier, fileID string) (*signatureRequest, error) {
	var asked signatureRequest
	var places string
	if err := q.QueryRowContext(ctx, `SELECT file_id, requester_id, source_id, source_revision, revision, status, places, message, language, zone,
		title_picture, created_time, completed_time FROM signature_requests WHERE file_id = ?`, fileID).Scan(&asked.fileID, &asked.requester,
		&asked.source, &asked.sourceRevision, &asked.revision, &asked.status, &places, &asked.message, &asked.language, &asked.zone,
		&asked.titlePicture, &asked.created, &asked.completed); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(places), &asked.places); err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT position, label, permission_id, COALESCE(user_id, ''), address, status, name, COALESCE(signed_time, ''), signed
		FROM signature_signers WHERE file_id = ? ORDER BY position`, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var signer signatureSigner
		var signed string
		if err := rows.Scan(&signer.position, &signer.label, &signer.permission, &signer.user, &signer.address, &signer.status, &signer.name,
			&signer.when, &signed); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(signed), &signer.signed); err != nil {
			return nil, err
		}
		asked.signers = append(asked.signers, signer)
	}
	return &asked, rows.Err()
}

// waitsFor is the signer a person is of a request still open, nil for none.
func (asked *signatureRequest) waitsFor(userID string) *signatureSigner {
	if asked.status != "PENDING" {
		return nil
	}
	for at := range asked.signers {
		if signer := &asked.signers[at]; signer.user == userID && signer.status == "PENDING" {
			return signer
		}
	}
	return nil
}

// awaitsSignatures says whether a file is a request's whose signatures are
// still awaited, or being written into it.
func awaitsSignatures(ctx context.Context, q querier, fileID string) (bool, error) {
	var awaits bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM signature_requests WHERE file_id = ? AND status IN ('PENDING', 'SIGNED'))`, fileID).Scan(&awaits)
	return awaits, err
}

func logSignature(ctx context.Context, q querier, fileID, userID, kind string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO signature_log (file_id, time, user_id, kind) VALUES (?, ?, ?, ?)`, fileID, Now(), userID, kind)
	return err
}

// signatureRoutes are the routes of a file's signatures.
func (api *API) signatureRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(signatureGetHTTPMethod+" "+signatureGetPath, api.getSignature)
	handle(signaturePutHTTPMethod+" "+signaturePutPath, api.asksForSignatures(api.putPlaces))
	handle(signatureRequestHTTPMethod+" "+signatureRequestPath, api.asksForSignatures(api.requestSignature))
	handle(signatureSignHTTPMethod+" "+signatureSignPath, api.sign)
	handle(signatureDeclineHTTPMethod+" "+signatureDeclinePath, api.declineSignature)
	handle(signatureCancelHTTPMethod+" "+signatureCancelPath, api.cancelSignature)
}

// asksForSignatures answers a route of asking for signatures only where the
// organization lets the person ask.
func (api *API) asksForSignatures(next func(http.ResponseWriter, *http.Request, member)) func(http.ResponseWriter, *http.Request, member) {
	return func(response http.ResponseWriter, request *http.Request, person member) {
		allowed, err := api.signaturesAllowed(request.Context(), person.UserID)
		switch {
		case err != nil:
			writeBackendError(response, err)
		case !allowed:
			writeError(response, http.StatusForbidden, "domainPolicy", "Electronic signatures are turned off for this user.")
		default:
			next(response, request, person)
		}
	}
}

const pdfType = "application/pdf"

// maySignWith says whether a person may ask for signatures of a file: a PDF
// they edit and may take the content of, as the request copies it.
func maySignWith(item *file, role string) bool {
	locked, _ := item.locked()
	return item.MimeType == pdfType && !item.Trashed && !locked && atLeast(role, "writer") && mayTakeContent(item, role)
}

// getSignature answers a file's signatures: the request it is of, or the
// places it was given for one.
func (api *API) getSignature(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	db := api.store.DB()
	item, role, err := api.find(ctx, db, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	api.answerSignature(response, request, person, item, role)
}

func (api *API) answerSignature(response http.ResponseWriter, request *http.Request, person member, item *file, role string) {
	ctx := request.Context()
	db := api.store.DB()
	asked, err := loadSignature(ctx, db, item.ID)
	if errors.Is(err, sql.ErrNoRows) {
		places, err := savedPlaces(ctx, db, item.ID)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		// allowed is the organization's: an editor of another kind of file asks by it before it makes a PDF.
		allowed, err := api.signaturesAllowed(ctx, person.UserID)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		may := allowed && maySignWith(item, role)
		writeJSON(response, http.StatusOK, written(signatureWire{Kind: "drive#leafenSignature", FileID: item.ID, Status: "NONE",
			Places: places, Capabilities: signatureCapabilitiesWire{Allowed: &allowed, CanRequest: may, CanSavePlaces: may}}))
		return
	}
	var resource signatureWire
	if err == nil {
		resource, err = api.signatureResource(ctx, db, person, item, role, asked)
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(resource))
}

func (api *API) signatureResource(ctx context.Context, q querier, person member, item *file, role string, asked *signatureRequest) (signatureWire, error) {
	signers := []signatureSignerWire{}
	for _, signer := range asked.signers {
		one := signatureSignerWire{Label: signer.label, Status: signer.status, Me: signer.user == person.UserID, PendingInvite: signer.user == ""}
		if signer.user != "" {
			one.User = api.userRecordByID(ctx, q, signer.user, person)
		} else {
			one.User = driveUserWire{Kind: "drive#user", EmailAddress: signer.address}
		}
		if signer.permission != "" && mayShare(item, role) && asked.status == "PENDING" && signer.status == "PENDING" {
			one.LeafenPermissionID = signer.permission
		}
		if signer.status == "SIGNED" {
			one.Name, one.SignedTime, one.Signed = &signer.name, &signer.when, &signer.signed
		}
		signers = append(signers, one)
	}
	rows, err := q.QueryContext(ctx, `SELECT time, user_id, kind FROM signature_log WHERE file_id = ? ORDER BY id DESC`, item.ID)
	if err != nil {
		return signatureWire{}, err
	}
	type step struct{ when, who, kind string }
	var steps []step
	for rows.Next() {
		var one step
		if err := rows.Scan(&one.when, &one.who, &one.kind); err != nil {
			rows.Close()
			return signatureWire{}, err
		}
		steps = append(steps, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return signatureWire{}, err
	}
	log := []signatureLogEntryWire{}
	for _, one := range steps {
		entry := signatureLogEntryWire{Time: one.when, Kind: one.kind}
		if one.who != "" {
			who := api.userRecordByID(ctx, q, one.who, person)
			entry.User = &who
		}
		log = append(log, entry)
	}
	waits := asked.waitsFor(person.UserID) != nil
	canCancel := asked.status == "PENDING" && mayCancelSignature(asked, item, role, person)
	requester := api.userRecordByID(ctx, q, asked.requester, person)
	resource := signatureWire{Kind: "drive#leafenSignature", FileID: item.ID, Status: asked.status, Places: asked.places,
		Requester: &requester, Message: &asked.message, CreateTime: asked.created, Signers: signers, Log: log,
		Capabilities: signatureCapabilitiesWire{CanSign: &waits, CanDecline: &waits, CanCancel: &canCancel}}
	if asked.completed.Valid {
		resource.CompleteTime = asked.completed.String
	}
	return resource, nil
}

// mayCancelSignature says whether a person may cancel a request: whoever
// asked, and the file's owner or a manager of its shared drive.
func mayCancelSignature(asked *signatureRequest, item *file, role string, person member) bool {
	return asked.requester == person.UserID || role == "owner" || item.Drive.Valid && atLeast(role, "fileOrganizer")
}

func savedPlaces(ctx context.Context, q querier, fileID string) (signaturePlacesWire, error) {
	places := signaturePlacesWire{Signers: []string{}, Fields: []signatureFieldWire{}}
	var kept string
	err := q.QueryRowContext(ctx, `SELECT places FROM signature_places WHERE file_id = ?`, fileID).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return places, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(kept), &places)
	}
	return places, err
}

// putPlaces keeps the places a PDF was given for signatures with it, to ask
// again from.
func (api *API) putPlaces(response http.ResponseWriter, request *http.Request, person member) {
	var places signaturePlacesWire
	if err := readJSON(request.Body, &places); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	item, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	if err := places.check(); err != nil {
		writeFailure(response, err)
		return
	}
	err = inTransaction(ctx, api.store.DB(), func(tx querier) error {
		if item, role, err = api.find(ctx, tx, person, id, "writer"); err != nil {
			return err
		}
		if !maySignWith(item, role) {
			return invalid("Signature fields go on a PDF that isn't locked.")
		}
		if len(places.Fields) == 0 && len(places.Signers) < 2 {
			_, err := tx.ExecContext(ctx, `DELETE FROM signature_places WHERE file_id = ?`, id)
			return err
		}
		kept, err := json.Marshal(places)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO signature_places (file_id, places) VALUES (?, ?) ON CONFLICT (file_id) DO UPDATE SET places = excluded.places`, id, string(kept))
		return err
	})
	if !api.answerRefused(response, id, err) {
		return
	}
	api.answerSignature(response, request, person, item, role)
}
