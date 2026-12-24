package app

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// One pending address per authenticated user, the one asked for last; pending
// requests do not reserve somebody else's email, and how many addresses an
// account has codes sent to is bounded (accountEmailCodesMax). Mail delivery is
// claimed before SMTP and an uncertain effect is never blindly dispatched again.
type accountEmailChallenge struct {
	UserID       string `db:"user_id"`
	Email        string `db:"email"`
	Nonce        string `db:"nonce"`
	BaseRevision string `db:"base_revision"`
	CodeHash     string `db:"code_hash"`
	CodeCipher   string `db:"code_cipher"`
	Status       string `db:"status"`
	Attempts     int    `db:"attempts_remaining"`
	ExpiresAt    int64  `db:"expires_at"`
	UpdatedAt    int64  `db:"updated_at"`
	Code         string
	Dispatch     bool
	// The account's own address when the address was asked for, which gets a
	// code of its own: both codes are needed.
	CurrentEmail string
	CurrentCode  string
	// Confirms is what a code that confirms its person was sent for, "" for a
	// new address's (person_check_mail.go).
	Confirms string
}

// newAccountEmailChallenge is a challenge about to be mailed, with no code
// yet: it lasts ten minutes and takes five tries.
func newAccountEmailChallenge(userID, email, nonce, baseRevision string, now time.Time) accountEmailChallenge {
	return accountEmailChallenge{UserID: userID, Email: email, Nonce: nonce, BaseRevision: baseRevision, Status: authMessageSending,
		Attempts: 5, ExpiresAt: now.Add(10 * time.Minute).UnixMilli(), UpdatedAt: now.UnixMilli(), Dispatch: true}
}

// keepAccountEmailChallenge keeps it in place of any its account waited for.
func keepAccountEmailChallenge(app core.App, claim accountEmailChallenge) error {
	_, err := app.DB().NewQuery(`INSERT INTO {{leafen_account_email_challenges}} VALUES
		({:userId}, {:email}, {:nonce}, {:revision}, {:hash}, {:cipher}, 'sending', {:attempts}, {:expires}, {:now})
		ON CONFLICT ([[user_id]]) DO UPDATE SET [[email]] = excluded.[[email]], [[nonce]] = excluded.[[nonce]],
		[[base_revision]] = excluded.[[base_revision]], [[code_hash]] = excluded.[[code_hash]], [[code_cipher]] = excluded.[[code_cipher]],
		[[status]] = 'sending', [[attempts_remaining]] = excluded.[[attempts_remaining]], [[expires_at]] = excluded.[[expires_at]], [[updated_at]] = excluded.[[updated_at]]`).
		Bind(dbx.Params{"userId": claim.UserID, "email": claim.Email, "nonce": claim.Nonce, "revision": claim.BaseRevision, "hash": claim.CodeHash,
			"cipher": claim.CodeCipher, "attempts": claim.Attempts, "expires": claim.ExpiresAt, "now": claim.UpdatedAt}).Execute()
	return err
}

// The codes a challenge sent, kept encrypted in its code column; a challenge
// made before the current address took a code holds the one code as it is.
type accountEmailCodes struct {
	Code         string `json:"code"`
	Current      string `json:"current,omitempty"`
	CurrentEmail string `json:"currentEmail,omitempty"`
}

func (claim *accountEmailChallenge) openCodes(app core.App) error {
	plain, err := decryptAdministratorSetting(app, claim.CodeCipher)
	if err != nil {
		return err
	}
	codes := accountEmailCodes{Code: plain}
	if strings.HasPrefix(plain, "{") {
		if err := json.Unmarshal([]byte(plain), &codes); err != nil {
			return err
		}
	}
	claim.Code, claim.CurrentCode, claim.CurrentEmail = codes.Code, codes.Current, codes.CurrentEmail
	return nil
}

// A code of six letters ("dqYVcm"), read without regard to case.
const accountEmailCodeLetters = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"

func newAccountEmailCode() (string, error) {
	code := make([]byte, 6)
	for index := range code {
		pick, err := rand.Int(rand.Reader, big.NewInt(int64(len(accountEmailCodeLetters))))
		if err != nil {
			return "", err
		}
		code[index] = accountEmailCodeLetters[pick.Int64()]
	}
	return string(code), nil
}

// The codes one challenge checks: the new address's, and the current one's when it took one.
func accountEmailCodePair(code, current string) string {
	if strings.TrimSpace(current) == "" {
		return code
	}
	return strings.TrimSpace(code) + "\x00" + strings.TrimSpace(current)
}

func loadAccountEmailChallenge(app core.App, userID string) (accountEmailChallenge, error) {
	stored := accountEmailChallenge{}
	err := app.DB().NewQuery(`SELECT [[user_id]], [[email]], [[nonce]], [[base_revision]], [[code_hash]], [[code_cipher]],
		[[status]], [[attempts_remaining]], [[expires_at]], [[updated_at]] FROM {{leafen_account_email_challenges}}
		WHERE [[user_id]] = {:userId}`).Bind(dbx.Params{"userId": userID}).One(&stored)
	return stored, err
}

func accountEmailCodeHash(userID, email, nonce, code string) string {
	return hashAuthMFAValue(userID + "\x00" + email + "\x00" + nonce + "\x00" + strings.ToLower(strings.TrimSpace(code)))
}

func claimAccountEmailChallenge(app core.App, userID, email, revision string) (accountEmailChallenge, error) {
	claim := accountEmailChallenge{}
	err := app.RunInTransaction(func(txApp core.App) error {
		user, err := currentAccountEmailMutation(txApp, userID, revision)
		if err != nil {
			return err
		}
		// One the account holds unproven is proven in place (account_email_proof.go).
		held, err := heldUnproven(txApp, userID, email)
		if err != nil {
			return err
		}
		if !held {
			if err := requireAccountEmailAddition(txApp, user, email); err != nil {
				return err
			}
			state, err := accountEmailSnapshot(txApp, user)
			if err != nil {
				return err
			}
			if !state.CanAdd {
				return errAccountEmailLimit
			}
			// One another account holds unproven gets its code all the same: the
			// code proves it (account_email_proof.go).
			if holderID, proven, err := accountEmailHolder(txApp, email); err != nil {
				return err
			} else if holderID != "" && (proven || holderID == userID) {
				return errRegistrationAccountExists
			}
		}
		now := time.Now().UTC()
		stored, err := loadAccountEmailChallenge(txApp, userID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// Asked for again on the same settings, its tries not used up, one still
		// waiting stands with the codes it sent. For any other it gives way to a
		// new one, its codes no longer taken: the person canceled it and typed
		// another address, or it adds none any more.
		if err == nil && stored.Status != authMessageConsumed && stored.ExpiresAt > now.UnixMilli() &&
			stored.Email == email && stored.BaseRevision == revision && stored.Attempts > 0 {
			claim = stored
			// Which address took the second code, for the field that asks for it.
			if err := claim.openCodes(txApp); err != nil {
				return refusedUnlessStorage(errAccountEmailChallenge, err)
			}
			if stored.Status == authMessageSending && stored.UpdatedAt <= now.Add(-authMessageSendingUncertainAfter).UnixMilli() {
				_, err := txApp.DB().NewQuery(`UPDATE {{leafen_account_email_challenges}} SET [[status]] = 'uncertain', [[updated_at]] = {:now}
					WHERE [[user_id]] = {:userId} AND [[nonce]] = {:nonce} AND [[status]] = 'sending'`).
					Bind(dbx.Params{"now": now.UnixMilli(), "userId": userID, "nonce": stored.Nonce}).Execute()
				return err
			}
			if stored.Status != authMessageFailed {
				return nil
			}
			if accountEmailCodeHash(userID, email, stored.Nonce, accountEmailCodePair(claim.Code, claim.CurrentCode)) != stored.CodeHash {
				return errAccountEmailChallenge
			}
			_, err = txApp.DB().NewQuery(`UPDATE {{leafen_account_email_challenges}} SET [[status]] = 'sending', [[updated_at]] = {:now}
				WHERE [[user_id]] = {:userId} AND [[nonce]] = {:nonce} AND [[status]] = 'failed'`).
				Bind(dbx.Params{"now": now.UnixMilli(), "userId": userID, "nonce": stored.Nonce}).Execute()
			claim.Dispatch = err == nil
			return err
		}
		if err := admitAccountEmailCodes(app, userID, now); err != nil {
			return err
		}
		nonce, err := generateMFATicket()
		if err != nil {
			return err
		}
		code, err := newAccountEmailCode()
		if err != nil {
			return err
		}
		codes := accountEmailCodes{Code: code}
		// An account that has an address proves it there too; its first address
		// has only the new one's, and one it holds unproven only its own.
		if current := normalizePageShareEmail(user.Email()); current != "" && !held {
			if codes.Current, err = newAccountEmailCode(); err != nil {
				return err
			}
			codes.CurrentEmail = current
		}
		kept, err := json.Marshal(codes)
		if err != nil {
			return err
		}
		cipher, err := encryptAdministratorSetting(txApp, cipherEmailChallenge, string(kept))
		if err != nil {
			return err
		}
		claim = newAccountEmailChallenge(userID, email, nonce, revision, now)
		claim.Code, claim.CurrentCode, claim.CurrentEmail, claim.CodeCipher = code, codes.Current, codes.CurrentEmail, cipher
		claim.CodeHash = accountEmailCodeHash(userID, email, nonce, accountEmailCodePair(code, codes.Current))
		return keepAccountEmailChallenge(txApp, claim)
	})
	return claim, err
}

// confirmMailWords are the words of a code that confirms its person.
func confirmMailWords(claim accountEmailChallenge, language string) (subject, body string) {
	adds := claim.Confirms == passkeyAddAction
	if language == accountLanguageKo {
		what := "비밀번호를 설정"
		if adds {
			what = "패스키를 추가"
		}
		return "리펜 본인 확인 코드", "리펜 계정에 " + what + "하려는 사람이 있습니다. 본인이면 10분 안에 그 창에 다음 코드를 입력하세요:\r\n\r\n" + claim.Code +
			"\r\n\r\n본인이 아니면 이 코드를 누구에게도 알리지 말고, 리펜의 계정 설정에서 “모든 기기에서 로그아웃”을 누르세요."
	}
	what := "set a password on"
	if adds {
		what = "add a passkey to"
	}
	return "Your Leafen confirmation code", "Someone is about to " + what + " your Leafen account. If it’s you, enter this code there within 10 minutes:\r\n\r\n" + claim.Code +
		"\r\n\r\nIf it isn’t you, tell no one this code, and press “Log out of all devices” in your account settings in Leafen."
}

func deliverAccountEmailChallenge(event *core.RequestEvent, settings storedAdministratorSettings, claim accountEmailChallenge, language string) error {
	password, err := decryptAdministratorSetting(event.App, settings.SMTPPasswordCipher)
	outcome := smtpDeliverySettledFailure
	if err == nil {
		subject, body := "Verify your Leafen email", "Enter this code in your account’s email settings within 10 minutes:\r\n\r\n"+claim.Code
		if language == accountLanguageKo {
			subject, body = "리펜 이메일 확인", "10분 안에 계정의 이메일 관리에서 다음 코드를 입력해 주세요:\r\n\r\n"+claim.Code
		}
		if claim.Confirms != "" {
			subject, body = confirmMailWords(claim, language)
		}
		// The mail server answers in its own time; kept after it is whether it took the codes.
		giveTurnsBack(event.Request)
		outcome, err = sendConfiguredSMTP(settings, password, claim.Email, buildAuthEmail(settings, claim.Email, subject, body))
		// The account's own address gets its code too; the worse of the two deliveries stands.
		if outcome != smtpDeliverySettledFailure && claim.CurrentEmail != "" {
			subject, body = "Confirm adding an email to Leafen", claim.Email+" is being added to your Leafen account. Enter this code where it is being added, within 10 minutes:\r\n\r\n"+claim.CurrentCode
			if language == accountLanguageKo {
				subject, body = "리펜 이메일 추가 확인", "리펜 계정에 "+claim.Email+" 주소를 더하고 있습니다. 10분 안에 주소를 더하는 창에 다음 코드를 입력해 주세요:\r\n\r\n"+claim.CurrentCode
			}
			second, secondErr := sendConfiguredSMTP(settings, password, claim.CurrentEmail, buildAuthEmail(settings, claim.CurrentEmail, subject, body))
			if second == smtpDeliverySettledFailure || (second == smtpDeliveryUncertain && outcome == smtpDeliveryAccepted) {
				outcome = second
			}
			err = errors.Join(err, secondErr)
		}
	}
	status := authMessageFailed
	if outcome == smtpDeliveryAccepted {
		status = authMessageDelivered
	}
	if outcome == smtpDeliveryUncertain {
		status = authMessageUncertain
	}
	_, receiptErr := event.App.DB().NewQuery(`UPDATE {{leafen_account_email_challenges}} SET [[status]] = {:status}, [[updated_at]] = {:now}
		WHERE [[user_id]] = {:userId} AND [[nonce]] = {:nonce} AND [[status]] = 'sending'`).
		Bind(dbx.Params{"status": status, "now": time.Now().UTC().UnixMilli(), "userId": claim.UserID, "nonce": claim.Nonce}).Execute()
	if receiptErr != nil || outcome == smtpDeliveryUncertain {
		logAuthMailUnsent(event.App, authMessageVerification, "auth-message-receipt", errorCodeEmailDeliveryUncertain, errors.Join(err, receiptErr))
	}
	if outcome == smtpDeliverySettledFailure {
		return errors.Join(err, receiptErr)
	}
	return nil
}

// consumeAccountEmailChallenge takes a code; proved says the address was the
// account's already and the code only proved it (heldUnproven).
func consumeAccountEmailChallenge(app core.App, userID string, input accountEmailConfirmInput) (state accountEmailState, proved bool, err error) {
	var outcome error
	err = app.RunInTransaction(func(txApp core.App) error {
		stored, err := loadAccountEmailChallenge(txApp, userID)
		if err != nil {
			return err
		}
		email, valid := normalizeEmailIdentity(input.Email)
		if !valid || stored.Nonce != input.Nonce || stored.Email != email {
			return errAccountEmailChallenge
		}
		if stored.Status == authMessageConsumed {
			user, err := findAccountByEmail(txApp, email)
			if err != nil || user.Id != userID {
				return refusedUnlessStorage(errAccountEmailChallenge, err)
			}
			state, err = accountEmailSnapshot(txApp, user)
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if stored.ExpiresAt <= now || stored.Attempts <= 0 || stored.Status == authMessageFailed {
			return errAccountEmailChallenge
		}
		user, err := currentAccountEmailMutation(txApp, userID, stored.BaseRevision)
		if err != nil {
			return err
		}
		held, err := heldUnproven(txApp, userID, email)
		if err != nil {
			return err
		}
		if !held {
			if err := requireAccountEmailAddition(txApp, user, email); err != nil {
				return err
			}
		}
		entered := accountEmailCodePair(input.VerificationCode, input.CurrentVerificationCode)
		if subtle.ConstantTimeCompare([]byte(stored.CodeHash), []byte(accountEmailCodeHash(userID, email, input.Nonce, entered))) != 1 {
			_, err := txApp.DB().NewQuery(`UPDATE {{leafen_account_email_challenges}} SET [[attempts_remaining]] = [[attempts_remaining]] - 1
				WHERE [[user_id]] = {:userId} AND [[nonce]] = {:nonce} AND [[attempts_remaining]] > 0`).
				Bind(dbx.Params{"userId": userID, "nonce": input.Nonce}).Execute()
			outcome = errAccountEmailChallenge
			return err // commit the failed attempt; rolling back would permit unlimited guesses
		}
		// The code proved the address (account_email_proof.go).
		if err := freeProvenAddress(txApp, email, userID); err != nil {
			return err
		}
		if err := addVerifiedAccountEmail(txApp, user, email); err != nil {
			return err
		}
		if err := markAccountEmailProven(txApp, email); err != nil {
			return err
		}
		// One it held was told of when it was added.
		if proved = held; !held {
			if err := auditAccountEmailChange(txApp, user, email, "add"); err != nil {
				return err
			}
		}
		// A first address became the account's own.
		if user, err = txApp.FindRecordById("users", userID); err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_account_email_challenges}} SET [[status]] = 'consumed', [[code_cipher]] = '', [[updated_at]] = {:now}
			WHERE [[user_id]] = {:userId} AND [[nonce]] = {:nonce}`).Bind(dbx.Params{"now": now, "userId": userID, "nonce": input.Nonce}).Execute(); err != nil {
			return err
		}
		if err := accountEmailsChanged(txApp, user); err != nil {
			return err
		}
		state, err = accountEmailSnapshot(txApp, user)
		return err
	})
	if err != nil {
		return state, false, err
	}
	if outcome != nil {
		return state, false, outcome
	}
	return state, proved, nil
}
