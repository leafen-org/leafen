package app

import (
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A device link that carries a person's login on from another address of
// this server (a tab at a gone address, the proper address's band), opened
// where that person is already logged in, has no one to log in there. The
// app there says nothing of it and has it ended here, as a code is used once
// and nothing else holds it (web/src/components/auth/ownDeviceLink.ts): none
// is left to work for whoever finds it later in the address or a log. A link
// of someone else's is still said there, and stays theirs to use. Only the
// server knows whose a code is; it answers the same for a code of someone
// else's and for one it never gave, so the answer tells nothing of anyone
// else's code.

const deviceCodeRetirePath = "/account/device-codes/retire"

type deviceCodeRetireInput struct {
	// Code is the code the device link carries, as written there.
	Code string `json:"code"`
}

type deviceCodeRetireAnswer struct {
	// Retired is whether the code is the logged-in person's own; one not yet used ended with this.
	Retired bool `json:"retired"`
}

// retireOwnDeviceCode ends the logged-in person's own device code, as above.
func retireOwnDeviceCode(event *core.RequestEvent) error {
	user, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	input := deviceCodeRetireInput{}
	_ = event.BindBody(&input)
	if strings.TrimSpace(input.Code) == "" {
		return refuseMissingInput(event, errorCodeDeviceCodeInvalid, "code", "the login code a device link carries.")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	code, ok := normalizeDeviceCode(input.Code)
	if !ok {
		return event.JSON(http.StatusOK, deviceCodeRetireAnswer{})
	}
	params := dbx.Params{"hash": mcpTokenHash(code), "owner": user.Id, "now": time.Now().UTC().UnixMilli()}
	// Marked used with no sign-in of its own, as a used code is: a code the person makes a day on clears it (deviceCodeEndedKept).
	if _, err := event.App.DB().NewQuery(`UPDATE {{leafen_account_device_codes}} SET [[used_at]] = {:now}
		WHERE [[code_hash]] = {:hash} AND [[owner_id]] = {:owner} AND [[used_at]] = 0`).Bind(params).Execute(); err != nil {
		return deviceCodeAPIError(event, err)
	}
	own := 0
	if err := event.App.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_account_device_codes}}
		WHERE [[code_hash]] = {:hash} AND [[owner_id]] = {:owner}`).Bind(params).Row(&own); err != nil {
		return deviceCodeAPIError(event, err)
	}
	return event.JSON(http.StatusOK, deviceCodeRetireAnswer{Retired: own > 0})
}
