package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether an account came to the server as one of the company's own or as
// someone from outside, kept as it is made (leafen_account_belongings): one
// an administrator made, one whose person signed up where anyone may, and one
// the company's login or directory made are the company's; one an invitation
// to a page made is from outside. Who is a guest is told by it
// (accountBelonging.guest), for what an account is in says it only until that
// changes: a page shared with someone makes them its organization's guest,
// colleague or not, and an invitation is forgotten with its workspace.
//
// An invitation to a workspace makes one from outside where whoever lets
// them in is from outside themselves (letInFromOutside), and one who signed
// up where anyone may; another of the company's says nothing here, nor does a
// service's own, which says whose they are itself (account.Standings). Nor has an account a word that was
// made before the server kept this, where nothing shows how it came
// (account_belongings_schema.go). It goes by what it is in, as each did, and
// an administrator says of it (account_belongings_choices.go). What is kept
// here stays as someone is made a guest of an organization: whether that is
// the company's word on them is kept beside it (guest_words.go).
//
// An account that is deleted stays what it was as it left, for whom it let
// into the company: what it was in goes with it (keepAccountLeaving).

const accountBelongingsTable = "leafen_account_belongings"

const (
	accountOfCompany   = "company"
	accountFromOutside = "outside"
)

// Why an account is kept as one or the other.
const (
	accountBelongsByAdministrator     = "administrator"
	accountBelongsBySignUp            = "sign_up"
	accountBelongsByCompanyLogin      = "company_login"
	accountBelongsByCompanyAddress    = "company_address"
	accountBelongsByPageInvitation    = "page_invitation"
	accountBelongsByServiceInvitation = "service_invitation"
	// accountBelongsByGuestInvitation is that someone from outside let them
	// into a workspace someone from outside started.
	accountBelongsByGuestInvitation = "guest_invitation"
	// accountBelongsAsLeft is what a deleted account was as it left.
	accountBelongsAsLeft = "left"
	// accountBelongsHeld is one an update found the company's people only by
	// the word of someone from outside, with nothing to show whose it is:
	// it stays theirs until an administrator says (company_word_schema.go).
	accountBelongsHeld = "held"
	// accountBelongsChosen is an administrator's word on one that had none.
	accountBelongsChosen = "chosen"
)

// keepAccountBelonging keeps how an account just made came, by whom where
// someone made or invited it. The first word stays.
func keepAccountBelonging(app core.App, userID, belongs, why, by string) error {
	_, err := app.DB().NewQuery(`INSERT INTO {{` + accountBelongingsTable + `}} ([[user_id]], [[belongs]], [[why]], [[by_id]], [[kept_at]])
		VALUES ({:user}, {:belongs}, {:why}, {:by}, {:now}) ON CONFLICT ([[user_id]]) DO NOTHING`).
		Bind(dbx.Params{"user": userID, "belongs": belongs, "why": why, "by": by, "now": time.Now().UTC().UnixMilli()}).Execute()
	return err
}

// KeepAccountOfCompanyLogin keeps an account the company's login or directory
// just made as one of the company's.
func KeepAccountOfCompanyLogin(app core.App, userID string) error {
	return keepAccountBelonging(app, userID, accountOfCompany, accountBelongsByCompanyLogin, "")
}

// keepInvitedAccountBelonging keeps one an invitation to a page made, or
// someone from outside let into a workspace, as someone from outside, and one
// an invitation to a workspace made where anyone may sign up as having signed
// up, by whom: whether the company knows them goes by that (companyKnows), and
// the invitation is forgotten with its workspace. Any other says nothing here.
func keepInvitedAccountBelonging(app core.App, userID string, join accountJoin) error {
	switch {
	case join.Kind == accountJoinPageEmail || join.Kind == accountJoinPageLink:
		return keepAccountBelonging(app, userID, accountFromOutside, accountBelongsByPageInvitation, join.InviterID)
	case join.FromOutside:
		return keepAccountBelonging(app, userID, accountFromOutside, accountBelongsByGuestInvitation, join.InviterID)
	case join.Service != "":
		return nil
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil || settings.SignupPolicy != administratorSignupPolicyPublic {
		return err
	}
	return keepAccountBelonging(app, userID, accountOfCompany, accountBelongsBySignUp, join.InviterID)
}

// keepAccountLeaving keeps what an account is as its deletion begins, company
// being what companyWord said of it before the transaction.
func keepAccountLeaving(app core.App, userID string, company bool) error {
	belongs := accountFromOutside
	if company {
		belongs = accountOfCompany
	}
	_, err := app.DB().NewQuery(`INSERT INTO {{` + accountBelongingsTable + `}} ([[user_id]], [[belongs]], [[why]], [[kept_at]])
		VALUES ({:user}, {:belongs}, '` + accountBelongsAsLeft + `', {:now})
		ON CONFLICT ([[user_id]]) DO UPDATE SET [[belongs]] = excluded.[[belongs]], [[why]] = excluded.[[why]], [[by_id]] = '', [[kept_at]] = excluded.[[kept_at]]
			WHERE [[belongs]] <> excluded.[[belongs]]`).
		Bind(dbx.Params{"user": userID, "belongs": belongs, "now": time.Now().UTC().UnixMilli()}).Execute()
	return err
}

// forgetAccountLeaving takes back what was kept of an account as its deletion
// began, canceled: what it is in says it again.
func forgetAccountLeaving(app core.App, userID string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{` + accountBelongingsTable + `}} WHERE [[user_id]] = {:user} AND [[why]] = {:why}`).
		Bind(dbx.Params{"user": userID, "why": accountBelongsAsLeft}).Execute()
	return err
}

// accountBelongsSQL is what is kept of an account, the expression, "" for
// nothing.
func accountBelongsSQL(user string) string {
	return `COALESCE((SELECT [[kept_belonging]].[[belongs]] FROM {{` + accountBelongingsTable + `}} [[kept_belonging]]
		WHERE [[kept_belonging]].[[user_id]] = ` + user + `), '')`
}

// organizationGuestSQL is true of an account that is in an organization as
// its guest, as whoever a page was shared with is, from then on.
func organizationGuestSQL(user string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[guest_of]] WHERE [[guest_of]].[[user]] = ` + user + `
		AND [[guest_of]].[[role]] = '` + organizationRoleGuest + `')`
}
