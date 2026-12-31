package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/devicecode"
)

// A signed-in device lets another join the same account with a one-time code
// (devices join by a QR or a
// code from a signed-in device, as Signal and WhatsApp link theirs). The
// code shows as a QR of <server>/device/<code> and as twelve digits to type;
// it lasts ten minutes and is used once. A device that joins stays signed in
// until it is cut off — its token changes as it is used, out of sight, so an
// old copy of it stops working (auth_session_token_rotation.go) — and
// carries the second factor of the device that made its code. Failed tries are limited by address and across the server,
// so no code can be guessed while it lasts: ten minutes, or the week of an
// administrator's link for a person to choose their password, whose 200
// failed tries an hour across the server come to one in about 30 million of
// the codes there are.

const (
	// What a code looks like is devicecode's, which the apps read codes by.
	deviceCodeLength   = devicecode.Length
	deviceCodeAlphabet = devicecode.Alphabet
	deviceCodeLifetime = 10 * time.Minute
	// deviceCodeLiveLimit is how many codes an account holds at once; a new
	// one past it ends the oldest.
	deviceCodeLiveLimit = 5
	deviceCodePagePath  = devicecode.PagePath
	// authSessionMethodDevice is a sign-in a device made by joining with a
	// code; it lasts until it is cut off.
	authSessionMethodDevice = "device"
	// authDeviceSessionLifetime is a joined device's sign-in: until cut off,
	// with no idle end: what limits an old token is its rotation.
	authDeviceSessionLifetime = 100 * 365 * 24 * time.Hour

	deviceCodeFailuresByAddress = 10
	deviceCodeFailureSpan       = 15 * time.Minute
	deviceCodeFailuresOnServer  = 200
	deviceCodeServerSpan        = time.Hour
	deviceCodeLimiterStoreKey   = "leafen.deviceCodeLimiter"
)

var (
	errDeviceCodeInvalid = errors.New(errorCodeDeviceCodeInvalid)
	// errDeviceCodeEnded is a code this server gave that was used, ran out
	// or was ended as the window showing it closed, while it still holds it
	// (deviceCodeEndedKept): refused as a wrong code is, said as its own
	// cause (deviceCodeEndedCause).
	errDeviceCodeEnded   = errors.New(errorCodeDeviceCodeInvalid)
	errDeviceCodeLimited = errors.New(errorCodeDeviceCodeLimited)
)

type deviceCodeLimiter struct {
	byAddress *requestWindowLimiter
	server    *requestWindowLimiter
}

func deviceCodeLimiterOf(app core.App) *deviceCodeLimiter {
	return app.Store().GetOrSet(deviceCodeLimiterStoreKey, func() any {
		return &deviceCodeLimiter{
			byAddress: newRequestWindowLimiter(deviceCodeFailuresByAddress, deviceCodeFailureSpan),
			server:    newRequestWindowLimiter(deviceCodeFailuresOnServer, deviceCodeServerSpan),
		}
	}).(*deviceCodeLimiter)
}

func registerAccountDeviceCodeRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/account/device-codes", createAccountDeviceCode)
	event.Router.DELETE(apiRoot+"/account/device-codes/{codeId}", cancelAccountDeviceCode)
	event.Router.POST(apiRoot+deviceCodeRetirePath, retireOwnDeviceCode)
	event.Router.POST(apiRoot+"/auth/device", joinWithDeviceCode)
}

// readTypedCode reads a code of the device code's letters as typed
// (devicecode.ReadTyped): the apps read one by the same rule.
func readTypedCode(typed string) string { return devicecode.ReadTyped(typed) }

// normalizeDeviceCode reads a device code as typed (readTypedCode).
func normalizeDeviceCode(typed string) (string, bool) { return devicecode.Normalize(typed) }

// deviceCodeShown is a code as a person reads it, in fours.
func deviceCodeShown(code string) string { return devicecode.Shown(code) }

// codeInFours puts a hyphen between each four characters of a code.
func codeInFours(code string) string { return devicecode.InFours(code) }

// createAccountDeviceCode makes a code for another device to join the
// signed-in account, on this device's sign-in: a key can't.
func createAccountDeviceCode(event *core.RequestEvent) error {
	user, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	// A code its organization would refuse is not made.
	if err := authorizeDeviceSignIn(event.App, user.Id); err != nil {
		return deviceCodeAPIError(event, err)
	}
	origin, err := outwardServerOrigin(event.Request)
	if err != nil {
		return deviceCodeAPIError(event, err)
	}
	factor, err := browserSessionSecondFactor(event.App, currentBrowserSessionID(event), user.Id)
	if err != nil {
		return deviceCodeAPIError(event, err)
	}
	if factor != "totp" && factor != "passkey" {
		factor = ""
	}
	proof, err := signInProofOf(event.App, user.Id, currentBrowserSessionID(event))
	if err != nil {
		return deviceCodeAPIError(event, err)
	}
	by, err := letInByOf(event)
	if err != nil {
		return deviceCodeAPIError(event, err)
	}
	response, err := issueAccountDeviceCodeProved(event.App, user.Id, user.Id, factor, origin, deviceCodeLifetime, proof.At)
	if err == nil {
		err = by.noteLogin(event.App, response.ID, user.Id)
	}
	if err != nil {
		return deviceCodeAPIError(event, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusCreated, response)
}

// issueAccountDeviceCode makes a code that joins one device to the account
// ownerID, issued by issuedBy (the account itself, an administrator, or ""
// for the server's command line) and carrying secondFactor. Its address is
// at origin, or none where the server's address isn't known.
func issueAccountDeviceCode(app core.App, ownerID, issuedBy, secondFactor, origin string) (accountDeviceCodeResponse, error) {
	return issueAccountDeviceCodeLasting(app, ownerID, issuedBy, secondFactor, origin, deviceCodeLifetime)
}

// issueAccountDeviceCodeLasting is issueAccountDeviceCode's code lasting
// lifetime: an administrator's link for a person to choose their password
// lasts a week (administrator_account_links.go), as handing a link over by
// mail or a message takes longer than ten minutes.
func issueAccountDeviceCodeLasting(app core.App, ownerID, issuedBy, secondFactor, origin string, lifetime time.Duration) (accountDeviceCodeResponse, error) {
	return issueAccountDeviceCodeProved(app, ownerID, issuedBy, secondFactor, origin, lifetime, 0)
}

// issueAccountDeviceCodeProved is issueAccountDeviceCodeLasting's code made
// from a sign-in of the account itself, whose person last proved it is them
// at provedAt (sign_in_proved.go): the device that joins has that too.
func issueAccountDeviceCodeProved(app core.App, ownerID, issuedBy, secondFactor, origin string, lifetime time.Duration, provedAt int64) (accountDeviceCodeResponse, error) {
	code := security.RandomStringWithAlphabet(deviceCodeLength, deviceCodeAlphabet)
	now := time.Now().UTC()
	response := accountDeviceCodeResponse{
		ID: "ldc_" + security.RandomString(20), Code: deviceCodeShown(code), ExpiresAt: now.Add(lifetime).UnixMilli(),
	}
	if origin != "" {
		response.URL = origin + deviceCodePagePath + deviceCodeShown(code)
	}
	err := app.RunInTransaction(func(txApp core.App) error {
		// An ended code stays a while, so a refusal of it says it ended (account_device_code_refusal.go).
		if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_account_device_codes}}
			WHERE [[owner_id]] = {:owner} AND ([[expires_at]] <= {:kept} OR ([[used_at]] > 0 AND [[used_at]] <= {:kept}))`).
			Bind(dbx.Params{"owner": ownerID, "kept": now.Add(-deviceCodeEndedKept).UnixMilli()}).Execute(); err != nil {
			return err
		}
		// Past the limit the oldest live code ends, held as ended as the others are.
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_account_device_codes}} SET [[used_at]] = {:now} WHERE [[id]] IN (
			SELECT [[id]] FROM {{leafen_account_device_codes}} WHERE [[owner_id]] = {:owner} AND [[used_at]] = 0 AND [[expires_at]] > {:now}
			ORDER BY [[created_at]] DESC, [[id]] DESC LIMIT -1 OFFSET {:keep})`).
			Bind(dbx.Params{"owner": ownerID, "now": now.UnixMilli(), "keep": deviceCodeLiveLimit - 1}).Execute(); err != nil {
			return err
		}
		_, err := txApp.DB().Insert(accountDeviceCodesTable, dbx.Params{
			"id": response.ID, "owner_id": ownerID, "code_hash": mcpTokenHash(code), "issued_by": issuedBy,
			"second_factor": secondFactor, "proved_at": provedAt, "expires_at": response.ExpiresAt, "created_at": now.UnixMilli(),
		}).Execute()
		return err
	})
	return response, err
}

// cancelAccountDeviceCode ends a code not yet used, as when the window
// showing it closes: marked used with no sign-in of its own, as a used code
// is, so the code typed afterwards is told it ended.
func cancelAccountDeviceCode(event *core.RequestEvent) error {
	user, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	if _, err := event.App.DB().NewQuery(`UPDATE {{leafen_account_device_codes}} SET [[used_at]] = {:now}
		WHERE [[id]] = {:id} AND [[owner_id]] = {:owner} AND [[used_at]] = 0`).
		Bind(dbx.Params{"id": event.Request.PathValue("codeId"), "owner": user.Id, "now": time.Now().UTC().UnixMilli()}).Execute(); err != nil {
		return deviceCodeAPIError(event, err)
	}
	return event.NoContent(http.StatusNoContent)
}

// joinWithDeviceCode signs this device in to the account whose code it
// brings, once. A try that fails counts against its address and the
// server; one that joins doesn't.
func joinWithDeviceCode(event *core.RequestEvent) error {
	input := authDeviceCodeInput{}
	_ = event.BindBody(&input)
	if strings.TrimSpace(input.Code) == "" {
		return refuseMissingInput(event, errorCodeDeviceCodeInvalid, "code", "the login code a logged-in device shows.")
	}
	metadata := browserSessionMetadataFromEvent(event)
	limiter := deviceCodeLimiterOf(event.App)
	// Behind a hidden address, by browser: one person's wrong codes don't stop the office's (request_limits.go).
	address := requestLimitClient(event)
	now := time.Now()
	if admitted, _ := limiter.byAddress.admit(address, now); !admitted {
		return deviceCodeAPIError(event, errDeviceCodeLimited)
	}
	if admitted, _ := limiter.server.admit("server", now); !admitted {
		limiter.byAddress.refund(address)
		return deviceCodeAPIError(event, errDeviceCodeLimited)
	}
	code, ok := normalizeDeviceCode(input.Code)
	session := sessionResponse{}
	ownerID := ""
	err := errDeviceCodeInvalid
	if ok {
		err = event.App.RunInTransaction(func(txApp core.App) error {
			nowMillis := time.Now().UTC().UnixMilli()
			stored := struct {
				ID           string `db:"id"`
				OwnerID      string `db:"owner_id"`
				SecondFactor string `db:"second_factor"`
				ProvedAt     int64  `db:"proved_at"`
				IssuedBy     string `db:"issued_by"`
				Lifetime     int64  `db:"lifetime"`
				ExpiresAt    int64  `db:"expires_at"`
				UsedAt       int64  `db:"used_at"`
			}{}
			err := txApp.DB().NewQuery(`SELECT [[id]], [[owner_id]], [[second_factor]], [[proved_at]], [[issued_by]],
				[[expires_at]] - [[created_at]] AS [[lifetime]], [[expires_at]], [[used_at]] FROM {{leafen_account_device_codes}}
				WHERE [[code_hash]] = {:hash}`).
				Bind(dbx.Params{"hash": mcpTokenHash(code)}).One(&stored)
			// One this server never gave — mistyped, or another server's,
			// as a person with a server on each computer types — or gave
			// long ago; one it holds that ended is this server's for
			// certain, and said so.
			if errors.Is(err, sql.ErrNoRows) {
				return errDeviceCodeInvalid
			}
			if err != nil {
				return err
			}
			if stored.UsedAt != 0 || stored.ExpiresAt <= nowMillis {
				return errDeviceCodeEnded
			}
			user, err := txApp.FindRecordById("users", stored.OwnerID)
			if err != nil {
				return refusedUnlessStorage(errDeviceCodeInvalid, err)
			}
			ownerID = user.Id
			// An administrator's first link signs in where only a registered device is refused (account_link_sign_in.go).
			method, err := deviceCodeSignInMethod(txApp, user.Id, stored.IssuedBy, stored.Lifetime)
			if err != nil {
				return err
			}
			metadata.ProvedAt, metadata.CameOf = stored.ProvedAt, stored.ID
			session, err = issueAuthenticatedBrowserSessionInTransaction(
				// At its account's limit, the person may end its oldest sign-in for this one, as signing in by password does.
				txApp, user, metadata, input.ReplaceOldestSession, method, "", stored.SecondFactor,
			)
			if err != nil {
				return err
			}
			if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_account_device_codes}}
				SET [[used_at]] = {:now}, [[session_id]] = {:session} WHERE [[id]] = {:id} AND [[used_at]] = 0`).
				Bind(dbx.Params{"id": stored.ID, "now": nowMillis, "session": session.SessionID}).Execute(); err != nil {
				return err
			}
			return recordAuthAttemptInTransactionSuccessWithMetadata(
				txApp, user.Id, user.Email(), authAuditMethodDeviceCode, authAuditPhaseVerify, metadata,
			)
		})
	}
	if err != nil {
		if _, auditErr := recordSignInTry(event.App, event.Request, authAuditAttempt{
			OwnerID: ownerID, Method: authAuditMethodDeviceCode, Phase: authAuditPhaseVerify,
			Outcome: authAuditOutcomeFailure, ReasonCode: deviceCodeFailureCode(err), ReasonStatus: deviceCodeFailureStatus(err),
			Metadata: metadata,
		}); auditErr != nil {
			event.App.Logger().Warn("leafen device code audit failed", "error", auditErr)
		}
		return deviceCodeAPIError(event, err)
	}
	limiter.byAddress.refund(address)
	limiter.server.refund("server")
	recheckCollaborationAccessAfterCommit(event.App)
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusCreated, session)
}

func deviceCodeFailureCode(err error) string {
	switch {
	case errors.Is(err, errDeviceCodeInvalid), errors.Is(err, errDeviceCodeEnded), errors.Is(err, errAdministratorAccountDisabled),
		errors.Is(err, errAccountBeingDeleted):
		return errorCodeDeviceCodeInvalid
	case errors.Is(err, errDeviceCodeLimited):
		return errorCodeDeviceCodeLimited
	case errors.Is(err, errAuthSessionCapacity):
		return errorCodeAuthSessionCapacity
	case errors.Is(err, errSAMLRequired):
		return errorCodeSAMLRequired
	case errors.Is(err, errDeviceSignInRestricted):
		return errorCodeDeviceSignInRestricted
	default:
		return errorCodeDeviceCodeFailed
	}
}

// deviceCodeFailureStatus is the status deviceCodeAPIError answers a failure with.
func deviceCodeFailureStatus(err error) int {
	switch {
	case errors.Is(err, errDeviceCodeInvalid), errors.Is(err, errDeviceCodeEnded), errors.Is(err, errAccountBeingDeleted):
		return http.StatusBadRequest
	case errors.Is(err, errDeviceCodeLimited):
		return http.StatusTooManyRequests
	case errors.Is(err, errAuthSessionCapacity):
		return http.StatusConflict
	case errors.Is(err, errSAMLRequired), errors.Is(err, errDeviceSignInRestricted), errors.Is(err, errAdministratorAccountDisabled):
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

func deviceCodeAPIError(event *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, errDeviceCodeEnded):
		apiErrorBecause(event, "", deviceCodeEndedCause)
		return apiError(event, http.StatusBadRequest, errorCodeDeviceCodeInvalid,
			"That code is one this server gave, but it ended: it was used, ran out, or the window showing it closed. Get a new code.")
	case errors.Is(err, errDeviceCodeInvalid), errors.Is(err, errAccountBeingDeleted):
		return apiError(event, http.StatusBadRequest, errorCodeDeviceCodeInvalid, deviceCodeUnknownMessage(event.Request))
	case errors.Is(err, errDeviceCodeLimited):
		event.Response.Header().Set("Retry-After", "900")
		return apiError(event, http.StatusTooManyRequests, errorCodeDeviceCodeLimited, "Too many codes were tried. Wait a while and try again.")
	case errors.Is(err, errAuthSessionCapacity):
		return apiError(event, http.StatusConflict, errorCodeAuthSessionCapacity, "This account is logged in on as many devices as it may be. Log one out on another device first.")
	case errors.Is(err, errSAMLRequired):
		return apiError(event, http.StatusForbidden, errorCodeSAMLRequired,
			"Your organization logs its people in with its single sign-on, not with a device code.")
	case errors.Is(err, errDeviceSignInRestricted):
		return apiError(event, http.StatusForbidden, errorCodeDeviceSignInRestricted,
			"Your organization asks its people to log in with a password and 2-step verification, not with a device code.")
	case errors.Is(err, errAdministratorAccountDisabled):
		return apiError(event, http.StatusForbidden, errorCodeDeviceCodeInvalid, "This account can't join a device this way.")
	default:
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeDeviceCodeFailed,
			"Couldn't join this device.", diagnosticOperation(event), "device-code", errorCodeDeviceCodeFailed, err)
	}
}
