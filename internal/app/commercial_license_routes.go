package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// The server's commercial license for its administrators: Server admin
// › General and their agents read it, put a file in, take it out and check
// its number against the revoked ones (commercial_license.go).

const (
	errorCodeCommercialLicenseFileInvalid = "LEAFEN_COMMERCIAL_LICENSE_FILE_INVALID"
	errorCodeCommercialLicenseUntrusted   = "LEAFEN_COMMERCIAL_LICENSE_SIGNATURE_UNTRUSTED"
	errorCodeCommercialLicenseNotFound    = "LEAFEN_COMMERCIAL_LICENSE_NOT_FOUND"
	errorCodeCommercialLicenseListOff     = "LEAFEN_COMMERCIAL_LICENSE_LIST_OFF"
	errorCodeCommercialLicenseListFailed  = "LEAFEN_COMMERCIAL_LICENSE_LIST_UNREACHABLE"
	errorCodeCommercialLicenseFailed      = "LEAFEN_COMMERCIAL_LICENSE_FAILED"
)

// commercialLicenseAnswer is what the server says of its license.
type commercialLicenseAnswer struct {
	// none, held, not_yet, ended, other_company, revoked or unverified.
	State string `json:"state"`
	// zero kept: false says the server holds no license that holds today.
	Held bool `json:"held"`
	// Why a file it holds doesn't hold, in words.
	Reason  string                  `json:"reason,omitempty"`
	License *commercialLicenseShown `json:"license,omitempty"`
	// The members set against the seats, for the server's administrators.
	Members *commercialLicenseSeatsAnswer `json:"members,omitempty"`
	// The revoked numbers: where they are, this number's hash in them, and
	// when the server last read them (never on its own).
	Revocations *commercialLicenseRevocationAnswer `json:"revocations,omitempty"`
	// Where a person reads the license and how to get one.
	Page string `json:"page"`
}

type commercialLicenseShown struct {
	Number      string `json:"number"`
	IssuedOn    string `json:"issuedOn"`
	ValidFrom   string `json:"validFrom"`
	ValidUntil  string `json:"validUntil"`
	Licensee    string `json:"licensee"`
	Country     string `json:"country"`
	EmailDomain string `json:"emailDomain,omitempty"`
	OwnerEmail  string `json:"ownerEmail,omitempty"`
	Seats       int    `json:"seats"`
	Temporary   bool   `json:"temporary,omitzero"`
	// Where the licensee's reports go privately.
	Support string `json:"support"`
	AddedAt string `json:"addedAt"`
}

type commercialLicenseSeatsAnswer struct {
	// zero kept: a server with no members yet says 0.
	Members int    `json:"members"`
	Seats   int    `json:"seats"`
	Note    string `json:"note"`
}

type commercialLicenseRevocationAnswer struct {
	List       string `json:"list,omitempty"`
	NumberHash string `json:"numberHash"`
	CheckedAt  string `json:"checkedAt,omitempty"`
}

type commercialLicenseFileInput struct {
	Content string `json:"content"`
}

// commercialLicenseToday is the day the term is judged on, kindly at both
// ends: a term has begun once its first day has begun anywhere, and lasts
// until its last day has ended everywhere.
func commercialLicenseToday(now time.Time) (starts, ends string) {
	return now.In(time.FixedZone("", 14*3600)).Format(time.DateOnly), now.In(time.FixedZone("", -12*3600)).Format(time.DateOnly)
}

// readCommercialLicenseAnswer says what the server holds, the seats set
// against its members for an administrator.
func readCommercialLicenseAnswer(app core.App, administrator bool) (commercialLicenseAnswer, error) {
	answer := commercialLicenseAnswer{State: commercialLicenseNone, Page: commercialLicensePage}
	stored, held, err := loadCommercialLicense(app)
	if err != nil || !held {
		return answer, err
	}
	terms, err := readCommercialLicenseFile(stored.Content)
	if err != nil {
		answer.State = commercialLicenseUnverified
		answer.Reason = "This build doesn't trust the key the held file is signed with, so it can't be read as Leafen's license."
		return answer, nil
	}
	addresses, err := commercialLicenseAdministratorAddresses(app)
	if err != nil {
		return answer, err
	}
	starts, ends := commercialLicenseToday(time.Now())
	answer.State = commercialLicenseState(terms, starts, ends, addresses, stored.Revoked)
	answer.Held = answer.State == commercialLicenseHeld
	answer.Reason = commercialLicenseReason(answer.State, terms)
	answer.License = &commercialLicenseShown{
		Number: terms.Number, IssuedOn: terms.IssuedOn, ValidFrom: terms.ValidFrom, ValidUntil: terms.ValidUntil,
		Licensee: terms.Licensee.Name, Country: terms.Licensee.Country, EmailDomain: terms.EmailDomain, OwnerEmail: terms.OwnerEmail,
		Seats: terms.Seats, Temporary: terms.Temporary, Support: terms.Support,
		AddedAt: time.UnixMilli(stored.AddedAt).UTC().Format(time.RFC3339),
	}
	answer.Revocations = &commercialLicenseRevocationAnswer{List: commercialLicenseRevocationAddress(), NumberHash: commercialLicenseNumberHash(terms.Number)}
	if stored.RevocationCheckedAt > 0 {
		answer.Revocations.CheckedAt = time.UnixMilli(stored.RevocationCheckedAt).UTC().Format(time.RFC3339)
	}
	if administrator {
		members, err := commercialLicenseMembers(app)
		if err != nil {
			return answer, err
		}
		answer.Members = &commercialLicenseSeatsAnswer{Members: members, Seats: terms.Seats, Note: commercialLicenseSeatsNote(members, terms.Seats)}
	}
	return answer, nil
}

// commercialLicenseReason says why a file doesn't hold.
func commercialLicenseReason(state string, terms commercialLicenseTerms) string {
	switch state {
	case commercialLicenseNotYet:
		return "The license's term begins on " + terms.ValidFrom + "."
	case commercialLicenseEnded:
		return "The license's term ended on " + terms.ValidUntil + "; a renewal comes as a new file."
	case commercialLicenseOtherOwner:
		company := "an address at " + terms.EmailDomain
		if terms.OwnerEmail != "" {
			company = "the address " + terms.OwnerEmail
		}
		return "No administrator of this server has " + company + ", confirmed: the license is " + terms.Licensee.Name +
			"'s, and holds on a server whose administrators include one of its people."
	case commercialLicenseRevoked:
		return "Leafen revoked this license's number."
	}
	return ""
}

// commercialLicenseSeatsNote sets the members against the seats, to say so:
// seats are added freely during the term, and the next renewal is by the
// members then.
func commercialLicenseSeatsNote(members, seats int) string {
	if members > seats {
		return countwords.Sprintf("%d members now, %d seats in the license: the next renewal is for %d seats. Nothing is limited meanwhile.", members, seats, members)
	}
	return countwords.Sprintf("%d members now, within the license's %d seats.", members, seats)
}

func registerCommercialLicenseRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/admin/commercial-license", readCommercialLicense)
	event.Router.PUT(apiRoot+"/admin/commercial-license", putCommercialLicenseFile)
	event.Router.DELETE(apiRoot+"/admin/commercial-license", removeCommercialLicenseFile)
	event.Router.POST(apiRoot+"/admin/commercial-license/check", checkCommercialLicenseRevoked)
}

func readCommercialLicense(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	answer, err := readCommercialLicenseAnswer(event.App, true)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the server's commercial license.", err)
	}
	return event.JSON(http.StatusOK, answer)
}

// putCommercialLicenseFile keeps a license file Leafen issued, in place of
// any held before; one whose signature or terms don't read is refused.
func putCommercialLicenseFile(event *core.RequestEvent) error {
	administrator, ok := administratorOfRequest(event)
	if !ok {
		return nil
	}
	input := commercialLicenseFileInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Check content: the license file's text, exactly as Leafen sent it.")
	}
	// No file at all is said as content left out, under the code a file
	// that isn't one gets, so the screen says an empty file as it says that.
	content := strings.TrimSpace(input.Content)
	if content == "" {
		return refuseMissingInput(event, errorCodeCommercialLicenseFileInvalid, "content", "the license file's text, exactly as Leafen sent it.")
	}
	terms, err := readCommercialLicenseFile(content)
	if errors.Is(err, errCommercialLicenseSignature) {
		return apiError(event, http.StatusBadRequest, errorCodeCommercialLicenseUntrusted,
			"Check content: its signature isn't Leafen's license key this build trusts. Put in the file exactly as Leafen sent it.")
	}
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeCommercialLicenseFileInvalid,
			"Check content: it isn't a Leafen commercial license file. Put in the file exactly as Leafen sent it.")
	}
	if stored, held, err := loadCommercialLicense(event.App); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeCommercialLicenseFailed, "Couldn't keep the commercial license file.", err)
	} else if held && stored.Content == content {
		administratorRequestChangedNothing(event)
	} else if _, err := putCommercialLicense(event.App, content, terms, administrator.Id); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeCommercialLicenseFailed, "Couldn't keep the commercial license file.", err)
	} else {
		keptOwnAuditLine(event)
	}
	return answerCommercialLicense(event)
}

// removeCommercialLicenseFile takes the held file out; the license itself
// isn't touched, and the file can be put in again.
func removeCommercialLicenseFile(event *core.RequestEvent) error {
	administrator, ok := administratorOfRequest(event)
	if !ok {
		return nil
	}
	removed, err := removeCommercialLicense(event.App, administrator.Id)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeCommercialLicenseFailed, "Couldn't take the commercial license file out.", err)
	}
	if removed == "" {
		administratorRequestChangedNothing(event)
	} else {
		keptOwnAuditLine(event)
	}
	return answerCommercialLicense(event)
}

// checkCommercialLicenseRevoked reads the revoked numbers once, as the
// administrator asks, and sets the held number against them.
func checkCommercialLicenseRevoked(event *core.RequestEvent) error {
	administrator, ok := administratorOfRequest(event)
	if !ok {
		return nil
	}
	if _, held, err := loadCommercialLicense(event.App); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the server's commercial license.", err)
	} else if !held {
		return apiError(event, http.StatusNotFound, errorCodeCommercialLicenseNotFound, "This server holds no commercial license file to check.")
	}
	ctx, cancel := context.WithTimeout(event.Request.Context(), commercialLicenseRevocationLimit)
	defer cancel()
	// The list answers in its own time; kept after it is what it said of the one license.
	giveTurnsBack(event.Request)
	changed, err := checkCommercialLicenseRevocation(ctx, event.App, administrator.Id)
	if errors.Is(err, errCommercialLicenseListUnreachable) && (outwardConnectionsOff() || commercialLicenseRevocationAddress() == "") {
		return apiError(event, http.StatusConflict, errorCodeCommercialLicenseListOff, commercialLicenseListUnreachableWords())
	}
	if errors.Is(err, errCommercialLicenseListUnreachable) {
		return apiErrorFrom(event, http.StatusBadGateway, errorCodeCommercialLicenseListFailed, commercialLicenseListUnreachableWords(), err)
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeCommercialLicenseFailed, "Couldn't keep what the revoked license numbers said.", err)
	}
	if !changed {
		administratorRequestChangedNothing(event)
	} else {
		keptOwnAuditLine(event)
	}
	return answerCommercialLicense(event)
}

// commercialLicenseListUnreachableWords say why the revoked numbers weren't
// read and that the license holds by its signature meanwhile.
func commercialLicenseListUnreachableWords() string {
	switch {
	case outwardConnectionsOff():
		return "This server's outside connections are off, so it can't read Leafen's revoked license numbers; the license holds by its signature meanwhile."
	case commercialLicenseRevocationAddress() == "":
		return "This build names no address for Leafen's lists, so it can't read the revoked license numbers; the license holds by its signature meanwhile."
	}
	return "Couldn't read Leafen's revoked license numbers at " + commercialLicenseRevocationAddress() +
		"; the license holds by its signature meanwhile. Try again once the server reaches it."
}

func answerCommercialLicense(event *core.RequestEvent) error {
	answer, err := readCommercialLicenseAnswer(event.App, true)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the server's commercial license.", err)
	}
	return event.JSON(http.StatusOK, answer)
}
