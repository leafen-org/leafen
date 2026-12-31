package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// An administrator never sets or sees a person's password. An account an
// administrator makes, or whose password they reset, has a password nobody
// knows and is to choose its own: the administrator hands its person a
// one-time link — a device code of the account (account_device_codes.go)
// that lasts a week, as an invitation by name does — and the person who
// opens it comes in and is asked to choose their password before anything
// else (firstPasswordAsked asks it of the first sign-in that may need one of
// an account whose password nobody knows and that is to choose it, not of one
// through a provider or the company's single sign-on). From then on they
// log in with their email and that password in any browser, reset it
// themselves where the server sends mail, and turn on two-step verification
// themselves or as their organization requires. Where the server sends mail
// the link goes to the account's email too, so the administrator need not
// hand it over. An account made by name alone, through an invitation by
// name, is another way in and keeps its own.

const administratorAccountLinkLifetime = 7 * 24 * time.Hour

// administratorAccountLinkMadeReason is a reset's request told apart from
// another: no password is ever given now, and a replay answers no link
// (one made is never kept).
const administratorAccountLinkMadeReason = "\x00link"

// errorAdministratorSetsNoPassword is the refusal of a password an
// administrator gives for someone else's account.
const errorAdministratorSetsNoPassword = "An administrator doesn't choose a person's password: leave password out. " +
	"The answer's firstLink (and firstLinkCode) lets the account's person in once, within 7 days, " +
	"to choose their own; a server that sends mail mails it to them too (linkMailed)."

// administratorGivesPassword says whether a request gave a password of its own.
func administratorGivesPassword(input *string) bool {
	return input != nil && *input != ""
}

// unknownAccountPassword is a password for an account nobody knows.
func unknownAccountPassword(app core.App) preparedPassword {
	return preparePassword(app, "users", security.RandomString(48))
}

// administratorAccountLink is the account's one-time link to choose its
// password, put in the answer, and mailed to the account's email where the
// server sends mail. reset says the person had a password before. An
// organization asking for a password and 2-step verification takes it as
// the account's first link (account_link_sign_in.go); one that logs in only
// with its identity provider would refuse it, so none is made and the answer
// carries none.
func administratorAccountLink(event *core.RequestEvent, account *core.Record, administrator *core.Record, reset bool, answer *administratorAccountMutation) {
	if err := authorizeDeviceSignIn(event.App, account.Id); err != nil && !errors.Is(err, errDeviceSignInRestricted) {
		return
	}
	origin, err := outwardServerOrigin(event.Request)
	if err != nil {
		origin = ""
	}
	code, err := issueAccountDeviceCodeLasting(event.App, account.Id, administrator.Id, "", origin, administratorAccountLinkLifetime)
	if err != nil {
		logDiagnostic(event.App, http.StatusInternalServerError, errorCodeDeviceCodeFailed, newDiagnosticReference(),
			diagnosticOperation(event), "administrator-account-link", errorCodeDeviceCodeFailed, err, diagnosticSourcePosition(1))
		return
	}
	answer.FirstLink, answer.FirstLinkCode, answer.FirstLinkExpiresAt = code.URL, code.Code, code.ExpiresAt
	if code.URL != "" {
		answer.LinkMailed = mailAdministratorAccountLink(event, account, administrator, reset, code.Code)
	}
}

// mailAdministratorAccountLink sends the link to the account's email, in the
// language the account will read (the asking administrator's, for an
// account that has none yet), at the server's address as any mail's link is
// (mailServerOrigin); it says whether the mail server took it.
func mailAdministratorAccountLink(event *core.RequestEvent, account *core.Record, administrator *core.Record, reset bool, code string) bool {
	origin := strings.TrimRight(mailServerOrigin(event.App, event.Request), "/")
	if origin == "" {
		return false
	}
	recipient := normalizePageShareEmail(account.Email())
	settings, err := loadAdministratorSettings(event.App)
	if err != nil {
		logDiagnostic(event.App, http.StatusInternalServerError, errorCodeEmailDeliveryFailed, newDiagnosticReference(),
			diagnosticOperation(event), "administrator-account-link-mail", errorCodeEmailDeliveryFailed, err, diagnosticSourcePosition(1))
		return false
	}
	if recipient == "" || !settings.SMTPEnabled || settings.SMTPHost == "" || settings.SenderAddress == "" {
		return false
	}
	password, err := decryptAdministratorSetting(event.App, settings.SMTPPasswordCipher)
	if err != nil {
		return false
	}
	language, err := serverTextLanguage(event.App, account.Id, event.Request)
	// dropped read: words' language only; unread, the request's language is used
	if err != nil {
		language = requestTextLanguageIn(event.App, event.Request)
	}
	subject, body := administratorAccountLinkWords(language, reset, accountLabel(administrator), origin)
	// The mail server answers in its own time; the account and its link are kept already.
	giveTurnsBack(event.Request)
	outcome, _ := sendConfiguredSMTP(settings, password, recipient, buildAuthEmail(settings, recipient, subject, body+"\r\n\r\n"+origin+deviceCodePagePath+code))
	return outcome == smtpDeliveryAccepted
}

// administratorAccountLinkWords are the link mail's subject and the lines
// above the link.
func administratorAccountLinkWords(language string, reset bool, by, origin string) (string, string) {
	switch {
	case language == accountLanguageKo && reset:
		return "리펜 새 비밀번호 정하기", by + "님이 " + origin + " 리펜 계정의 비밀번호를 재설정했습니다. " +
			"아래 링크를 7일 안에 열어 새 비밀번호를 정하세요. 링크는 한 번만 열 수 있습니다."
	case language == accountLanguageKo:
		return "리펜 계정이 만들어졌습니다", by + "님이 " + origin + "에 리펜 계정을 만들어 드렸습니다. " +
			"아래 링크를 7일 안에 열어 비밀번호를 정하세요. 그 뒤로는 어느 브라우저에서든 이 이메일과 그 비밀번호로 로그인합니다. " +
			"링크는 한 번만 열 수 있습니다."
	case reset:
		return "Choose a new Leafen password", by + " reset the password of your Leafen account at " + origin + ". " +
			"Open the link below within 7 days to choose a new one. The link opens once."
	}
	return "Your Leafen account is ready", by + " made you a Leafen account at " + origin + ". " +
		"Open the link below within 7 days to choose your password; after that you log in with this email and that " +
		"password in any browser. The link opens once."
}
