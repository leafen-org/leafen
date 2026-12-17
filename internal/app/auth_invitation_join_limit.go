package app

import (
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The invitation name step limits by address only what could make account
// after account from one place: a link many may use (a workspace's or
// teamspace's invite link, a guest invite link for anyone) and a code that
// lets no one in. An invitation made for one person — by name, by email, or
// a guest invite link for one person — makes one account at most, and its
// owner made each one: a team joining on its first morning from one office,
// behind one outside address, is let in however many they are (2026-12-02:
// the eleventh colleague of an office met "too many accounts were made from
// here" for an hour, their own invitation in hand).

// A link many may use, opened where the person who shares it is signed in
// from — their office, behind its one outside address — lets that team in
// however many they are, as invitations made for one person do: its
// eleventh colleague met "too many accounts were made from here" for an
// hour, with the link the office was handed (2026-12-02). Anywhere else the
// link counts against the address's limit as before, so a link passed on
// makes no more accounts from one place than it did.

// invitationFromItsMakersPlace is whether a link many may use, still
// letting people in, is opened at an address the person who made it or
// last set it is signed in from now (a sign-in not ended or run out).
func invitationFromItsMakersPlace(app core.App, token, address string, asked serviceInvitationsAsked, now time.Time) bool {
	if strings.HasPrefix(token, signupInvitationTokenPrefix) || strings.HasPrefix(token, nameInvitationTokenPrefix) {
		return false
	}
	admission, err := resolveSignupAdmission(app, token, "", now, asked)
	// dropped read: unread, it counts against the limit (above)
	if err != nil || !admission.Invited || admission.Join.InviterID == "" {
		return false
	}
	here := requestLimitAddress(address)
	signedInFrom := []string{}
	// dropped read: unread, it counts against the limit (above)
	if err := app.DB().NewQuery(`SELECT [[ip]] FROM {{leafen_auth_sessions}}
		WHERE [[owner_id]] = {:owner} AND [[revoked_at]] = 0 AND [[expires_at]] > {:now} AND [[ip]] <> ''`).
		Bind(dbx.Params{"owner": admission.Join.InviterID, "now": now.UTC().UnixMilli()}).Column(&signedInFrom); err != nil {
		return false
	}
	for _, ip := range signedInFrom {
		if requestLimitAddress(ip) == here {
			return true
		}
	}
	return false
}

// invitationForOnePerson is whether a code is an invitation made for one
// person that still lets them in. A code it can't read as one — refused,
// ended, or unread for whatever cause — counts against the address's limit,
// the stricter way; the name step reads the code again and says why.
func invitationForOnePerson(app core.App, token string, asked serviceInvitationsAsked, now time.Time) bool {
	switch {
	case strings.HasPrefix(token, nameInvitationTokenPrefix):
		_, err := loadWaitingNameInvitation(app, token, now)
		// dropped read: unread, it counts against the limit (above)
		return err == nil
	case strings.HasPrefix(token, signupInvitationTokenPrefix), strings.HasPrefix(token, serviceInvitationTokenPrefix):
		email, err := invitedAddress(app, token)
		// A service's link many may use names no address, and is counted.
		// dropped read: unread, it counts against the limit (above)
		if err != nil || email == "" {
			return false
		}
		admission, err := resolveSignupAdmission(app, token, email, now, asked)
		// dropped read: unread, it counts against the limit (above)
		return err == nil && admission.Invited
	case strings.HasPrefix(token, pageGuestLinkTokenPrefix):
		link, err := loadUsablePageGuestLink(app, token, now)
		// dropped read: unread, it counts against the limit (above)
		return err == nil && link.SingleUse
	}
	return false
}
