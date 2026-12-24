package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A password reset asked for an account whose company requires its single
// sign-on (sso_sign_in_policy.go) sends no link: the password its person
// would choose by it signs in nowhere. The mail says to log in with the
// company account instead. The one who asked gets the answer any address
// gets, so nothing at the login screen tells such an account, or whether
// there is one.

// passwordSignsIn says whether a password lets the account in at all: not
// where its company requires its single sign-on of it.
func passwordSignsIn(app core.App, userID string) (bool, error) {
	err := authorizeEnterpriseSSOSignIn(app, userID, samlAuthenticationMethodPassword, "")
	if errors.Is(err, errSAMLRequired) {
		return false, nil
	}
	return err == nil, err
}

// passwordTyped says whether the account's person logs in by typing a
// password: they know theirs, and it signs in.
func passwordTyped(app core.App, userID string) (bool, error) {
	known, err := accountPasswordKnown(app, userID)
	if err != nil || !known {
		return false, err
	}
	return passwordSignsIn(app, userID)
}

// companyLoginMailWords are the mail's subject and the lines above the
// server's address.
func companyLoginMailWords(language string) (subject, body string) {
	if language == accountLanguageKo {
		return "리펜에는 회사 계정으로 로그인하세요", "리펜 비밀번호를 재설정하려는 요청이 있었습니다. " +
			"이 계정은 비밀번호가 아니라 회사 계정으로 로그인하므로 재설정할 비밀번호가 없습니다. " +
			"아래 주소에서 리펜을 열고 회사 계정으로 로그인하세요."
	}
	return "Log in to Leafen with your company account", "Someone asked to reset your Leafen password. " +
		"This account logs in with your company account, not a password, so there is none to reset. " +
		"Open Leafen at the address below and log in with your company account."
}

// refuseWithoutMail answers a mail asked for at the login screen of a server
// that sends none (true), before any account is looked for: the same for
// every address, so the refusal doesn't tell which have an account.
func refuseWithoutMail(event *core.RequestEvent, code, refusal, unread string) (bool, error) {
	settings, err := loadAdministratorSettings(event.App)
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, code, unread, err)
	}
	if notificationEmailConfigured(settings) {
		return false, nil
	}
	return true, authEmailDeliveryAPIError(event, refusal, errorCode(errorCodeEmailDeliveryFailed))
}
