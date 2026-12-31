package app

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A browser's sign-in carries over to the server's new address (2026-10-20
// "주소가 여러 번 바뀌었다 해도 이어받기"): a browser keeps its sign-ins by
// address, so a page opened at an earlier address that still forwards gets a
// small page there instead of the redirect (address_handoff_pages.go). That
// page, with each sign-in the browser kept there, asks for a pass — used
// once, for two minutes, tied to that sign-in — and goes to the new address's
// own small page with them in its fragment, which no server or log sees and
// no page of Leafen's opens with; that page trades them for this device's
// sign-ins there and goes on to the place that was opened: a page, an app's,
// the messenger's, a file's alike, none of which knows of a pass. The ones at
// the earlier address end once their new ones are used
// (address_handoff_arrives.go). The page at the earlier address also hands
// over the push subscription its address held, which ends with it, so the
// new address asks to turn notifications on again. So does what the installed
// apps had not sent yet (address_handoff_apps.go). A page with no sign-in
// kept, or one the server refuses, just goes on to the new address. Requests
// other than page loads are redirected as before.

const (
	addressHandoffIssuePath    = "/account/address-handoff"
	addressHandoffExchangePath = "/auth/address-handoff/exchange"
	addressHandoffArrivePath   = "/auth/address-handoff/arrive"
	addressHandoffLifetime     = 2 * time.Minute
	// addressHandoffLifetimeMillis is the same in the page's script.
	addressHandoffLifetimeMillis = "120000"
	// addressHandoffArrivingKey is where a browser keeps what a page left before its sign-ins came was about.
	addressHandoffArrivingKey = "leafen:sign-ins-arriving"
	addressHandoffPassBytes   = 32
	// addressHandoffHeldMost is how many of the sign-ins a browser says it
	// holds are looked at: more accounts than anyone has in one.
	addressHandoffHeldMost = 32
)

var errAddressHandoffInvalid = errors.New(errorCodeDeviceCodeInvalid)

func registerAddressHandoffRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+addressHandoffIssuePath, issueAddressHandoff)
	event.Router.POST(apiRoot+addressHandoffAppsPath, handAddressHandoffApps).Bind(requestBodyLimit(addressHandoffAppsMost))
	event.Router.POST(apiRoot+addressHandoffExchangePath, exchangeAddressHandoff)
	event.Router.GET(apiRoot+addressHandoffArrivePath, serveAddressHandoffArrival)
}

// issueAddressHandoff gives the signed-in browser at an earlier address a
// pass to its sign-in at the new one.
func issueAddressHandoff(event *core.RequestEvent) error {
	user, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	sessionID := currentBrowserSessionID(event)
	if sessionID == "" {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := authAddressHandoffInput{}
	_ = event.BindBody(&input)
	from := EarlierAddressOf(event.Request)
	to := forwardedOrigin(from)
	if from == "" || to == "" {
		return apiError(event, http.StatusConflict, errorCodeDeviceCodeInvalid, "This address doesn't forward to another.")
	}
	random := make([]byte, addressHandoffPassBytes)
	if _, err := rand.Read(random); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeDeviceCodeFailed, "Couldn't make the pass.", err)
	}
	pass := base64.RawURLEncoding.EncodeToString(random)
	now := time.Now().UTC().UnixMilli()
	err = event.App.RunInTransaction(func(txApp core.App) error {
		notifications := 0
		// The push subscription the earlier address held ends here; the new
		// address asks to turn notifications on again.
		if endpoint := strings.TrimSpace(input.PushEndpoint); endpoint != "" && len(endpoint) <= 2048 {
			result, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_web_push_subscriptions}}
				WHERE [[user_id]] = {:userId} AND [[endpoint]] = {:endpoint}`).
				Bind(dbx.Params{"userId": user.Id, "endpoint": endpoint}).Execute()
			if err != nil {
				return err
			}
			if removed, _ := result.RowsAffected(); removed > 0 {
				notifications = 1
			}
		}
		// What a pass before this one, never traded, took from there is still to be said.
		if notifications == 0 {
			if err := txApp.DB().NewQuery(`SELECT COALESCE(MAX([[notifications]]), 0) FROM {{leafen_auth_address_handoffs}}
				WHERE [[session_id]] = {:sessionId}`).Bind(dbx.Params{"sessionId": sessionID}).Row(&notifications); err != nil {
				return err
			}
		}
		if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_auth_address_handoffs}}
			WHERE [[owner_id]] = {:ownerId} AND [[expires_at]] <= {:now}`).
			Bind(dbx.Params{"ownerId": user.Id, "now": now}).Execute(); err != nil {
			return err
		}
		_, err := txApp.DB().NewQuery(`INSERT INTO {{leafen_auth_address_handoffs}}
			([[pass_hash]], [[session_id]], [[owner_id]], [[from_origin]], [[notifications]], [[expires_at]], [[created_at]])
			VALUES ({:hash}, {:sessionId}, {:ownerId}, {:from}, {:notifications}, {:expires}, {:now})`).
			Bind(dbx.Params{"hash": mcpTokenHash(pass), "sessionId": sessionID, "ownerId": user.Id, "from": from,
				"notifications": notifications, "expires": now + addressHandoffLifetime.Milliseconds(), "now": now}).Execute()
		return err
	})
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeDeviceCodeFailed, "Couldn't make the pass.", err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusCreated, authAddressHandoffResponse{Pass: pass, To: to})
}

// exchangeAddressHandoff signs the browser in at the new address with its
// pass, once, its sign-in at the earlier one ending as it uses the new one;
// it says whether that address held its notifications and whether its
// passkeys were made there. The browser that lost the answer — its page was
// left or loaded again before it came — asks again with the same pass and the
// secret it sent along (Claim), and is given the same sign-in till it has
// used it (address_handoff_arrives.go); any other is refused a pass used.
// A browser that says which address's page sent it (its own word for it,
// which no page can put there) is refused a pass another address gave: a
// link someone else made. One signed in here already as the same person
// goes on in that sign-in, with no second one made: what it holds — its
// notifications here, its open pages — is that sign-in's.
func exchangeAddressHandoff(event *core.RequestEvent) error {
	input := authAddressHandoffExchangeInput{}
	_ = event.BindBody(&input)
	if strings.TrimSpace(input.Pass) == "" {
		return refuseMissingInput(event, errorCodeDeviceCodeInvalid, "pass", "the pass the address it moved from gave.")
	}
	pass := strings.TrimSpace(input.Pass)
	cameFrom, claim := strings.TrimSpace(input.From), strings.TrimSpace(input.Claim)
	held := input.HeldSignIns[:min(len(input.HeldSignIns), addressHandoffHeldMost)]
	metadata := browserSessionMetadataFromEvent(event)
	response := authAddressHandoffExchangeResponse{}
	from := ""
	ownerID := ""
	err := errAddressHandoffInvalid
	if pass != "" && len(pass) <= 128 {
		err = event.App.RunInTransaction(func(txApp core.App) error {
			now := time.Now().UTC().UnixMilli()
			stored := struct {
				SessionID     string `db:"session_id"`
				OwnerID       string `db:"owner_id"`
				FromOrigin    string `db:"from_origin"`
				Notifications bool   `db:"notifications"`
				UsedAt        int64  `db:"used_at"`
			}{}
			err := txApp.DB().NewQuery(`SELECT [[session_id]], [[owner_id]], [[from_origin]], [[notifications]], [[used_at]]
				FROM {{leafen_auth_address_handoffs}} WHERE [[pass_hash]] = {:hash} AND [[expires_at]] > {:now}`).
				Bind(dbx.Params{"hash": mcpTokenHash(pass), "now": now}).One(&stored)
			if errors.Is(err, sql.ErrNoRows) {
				return errAddressHandoffInvalid
			}
			if err != nil {
				return err
			}
			// The sign-in at the earlier address must still be open.
			previous := struct {
				Method       string `db:"sign_in_method"`
				SecondFactor string `db:"second_factor"`
			}{}
			err = txApp.DB().NewQuery(`SELECT [[sign_in_method]], [[second_factor]] FROM {{leafen_auth_sessions}}
				WHERE [[id]] = {:id} AND [[owner_id]] = {:ownerId} AND [[revoked_at]] = 0 AND [[expires_at]] > {:now}`).
				Bind(dbx.Params{"id": stored.SessionID, "ownerId": stored.OwnerID, "now": now}).One(&previous)
			if errors.Is(err, sql.ErrNoRows) {
				return errAddressHandoffInvalid
			}
			if err != nil {
				return err
			}
			proof, err := signInProofOf(txApp, stored.OwnerID, stored.SessionID)
			if err != nil {
				return err
			}
			user, err := txApp.FindRecordById("users", stored.OwnerID)
			if err != nil {
				return refusedUnlessStorage(errAddressHandoffInvalid, err)
			}
			if cameFrom != "" && !sameAddress(cameFrom, stored.FromOrigin) {
				return errAddressHandoffInvalid
			}
			arriving, err := signInArrivingFrom(txApp, user.Id, stored.SessionID, now)
			if err != nil {
				return err
			}
			again := arriving.askedBy(claim)
			if stored.UsedAt != 0 && !again {
				return errAddressHandoffInvalid
			}
			ownerID, from = user.Id, stored.FromOrigin
			// It goes on with what it went through and what it still owes: held
			// to its first steps there, it is held to them here (account_link_sign_in.go).
			method := authSessionMethodAccountLink
			if owes, err := signInHeld(txApp, previous.Method, stored.SessionID, user.Id); err != nil {
				return err
			} else if !owes {
				if method, err = deviceOrFirstSignInMethod(txApp, user.Id); err != nil {
					return err
				}
			}
			if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_auth_address_handoffs}} SET [[used_at]] = {:now}
				WHERE [[pass_hash]] = {:hash} AND [[used_at]] = 0`).Bind(dbx.Params{"hash": mcpTokenHash(pass), "now": now}).Execute(); err != nil {
				return err
			}
			response.Notifications = stored.Notifications
			if response.HeldSignIn, err = openSignInAmong(txApp, user.Id, held, now); err != nil {
				return err
			}
			if response.HeldSignIn != "" {
				// The browser has it: nothing is on its way.
				if response.HeldSignIn == arriving.ID {
					_, err = signInArrives(txApp, user.Id, arriving.ID, stored.SessionID)
				} else {
					_, err = signInGoesOnIn(txApp, user.Id, stored.SessionID, response.HeldSignIn)
				}
				return err
			}
			if again {
				session, err := arriving.session(txApp, user)
				response.Session = &session
				return err
			}
			metadata.ProvedAt = proof.At
			session, err := signInComesFrom(txApp, user, metadata, method, previous.SecondFactor, stored.SessionID, arriving, claim)
			if err != nil {
				return err
			}
			response.Session = &session
			return recordAuthAttemptInTransactionSuccessWithMetadata(
				txApp, user.Id, user.Email(), authAuditMethodDeviceCode, authAuditPhaseVerify, metadata,
			)
		})
	}
	if err != nil {
		if errors.Is(err, errAddressHandoffInvalid) {
			return apiError(event, http.StatusBadRequest, errorCodeDeviceCodeInvalid, "That pass isn't one this server gave, or it was used or ran out.")
		}
		return deviceCodeAPIError(event, err)
	}
	if response.AppsUnsent = addressHandoffApps.of(mcpTokenHash(pass)); response.AppsUnsent != "" {
		response.From = from
	}
	// Passkeys are an address's: ones made at the earlier address only ask
	// for one here.
	response.Passkey = passkeysOnlyAt(event.App, ownerID, hostOf(from), event.Request.Host)
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusCreated, response)
}

// openSignInAmong is the one of these sign-ins that is the person's and
// still open, "" for none.
func openSignInAmong(app core.App, ownerID string, signIns []string, now int64) (string, error) {
	for _, signIn := range signIns {
		open := 0
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_auth_sessions}}
			WHERE [[id]] = {:id} AND [[owner_id]] = {:ownerId} AND [[revoked_at]] = 0 AND [[expires_at]] > {:now}`).
			Bind(dbx.Params{"id": signIn, "ownerId": ownerID, "now": now}).Row(&open); err != nil {
			return "", err
		}
		if open > 0 {
			return signIn, nil
		}
	}
	return "", nil
}

// passkeysOnlyAt says whether a person's passkeys include one for the
// earlier host and none for the current one.
func passkeysOnlyAt(app core.App, userID, earlier, current string) bool {
	if name, _, found := strings.Cut(current, ":"); found {
		current = name
	}
	if userID == "" || earlier == "" {
		return false
	}
	hosts := []string{}
	// dropped read: a hint only; unread, no passkey hint is given
	if err := app.DB().NewQuery(`SELECT DISTINCT [[rp_id]] FROM {{leafen_passkeys}} WHERE [[user_id]] = {:userId}`).
		Bind(dbx.Params{"userId": userID}).Column(&hosts); err != nil {
		return false
	}
	at, here := false, false
	for _, host := range hosts {
		at = at || strings.EqualFold(host, earlier)
		here = here || strings.EqualFold(host, current)
	}
	return at && !here
}
