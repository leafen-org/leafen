package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Sign-ins with an app password go into their person's sign-in log, beside
// their other ways in. Every one — at an app's endpoints, on a service's
// paths, where a service took an app's place — passes the two functions
// here: appPasswordSignedIn where the password signed its person in, which
// also notes its last use, and appPasswordRefused where it didn't, which
// also counts the miss; nothing else notes a use or counts a miss.
//
// A program that signs in with one — a WebDAV client: Finder, Windows
// Explorer, rclone — sends it with every request, dozens for one file, so a
// sign-in is written the first time a password signs in and then only when
// it comes from another address or another program (its User-Agent) than
// the last one written; a pair written for that password in the last
// appPasswordSignInRepeat isn't written again, so two programs taking turns
// with one password write a line each now and then, not one a request. A
// wrong password is written as it first comes and then no oftener: a program
// left with a password taken back goes on sending it all day, so the same
// address, name and program at the same door fail again without a line for
// the next appPasswordSignInRepeat, while another address, name, program or
// door has its own at once. Each is counted all the same: past ten in
// fifteen minutes from one place and name it waits and isn't checked. The
// name is the sender's to make up, a new one for every try, and no one has
// logged in yet, so the log also takes only so many lines from one place,
// whatever the names (appPasswordRefusalWritten); the tries past them are
// counted and refused all the same. It goes under the account the
// name given is — an address of theirs, or the password's ID for an account
// with none — as a wrong password at Leafen's sign-in does, and under no one
// where it names none.

const (
	// appPasswordRefusalsWritten is how many wrong app passwords from one
	// place the log takes in appPasswordFailureWindow.
	appPasswordRefusalsWritten = 10 * appPasswordFailuresPermitted

	// appPasswordSignInRepeat is how long the same sign-in, or the same
	// refusal, isn't written again after its line.
	appPasswordSignInRepeat       = 15 * time.Minute
	appPasswordSignInsRemembered  = 10000
	appPasswordSignInPairsKept    = 8
	appPasswordSignInPairSplitter = "\x00"
)

// appPasswordDoor is where an app password signs in: a service by its
// registered name, or an app by its install.
type appPasswordDoor struct {
	Service   string
	InstallID string
}

// appPasswordUse is an app password that signed its person in at a door,
// as it was read: when it was last noted used.
type appPasswordUse struct {
	Door       appPasswordDoor
	PasswordID string
	UserID     string
	LastUsedAt int64
}

// appPasswordSignedIn notes a password's use as it signs its person in: its
// last use once a minute at most, and a sign-in in its person's log when it
// comes from where none was written before. err is a write that failed: the
// sign-in isn't made without its record.
func appPasswordSignedIn(app core.App, request *http.Request, use appPasswordUse, now time.Time) error {
	table := appPasswordsTable
	if use.Door.Service != "" {
		table = serviceAppPasswordsTable
	}
	if now.Sub(time.UnixMilli(use.LastUsedAt)) >= appPasswordUsedEvery {
		_, _ = app.DB().Update(table, dbx.Params{"last_used_at": now.UnixMilli()}, dbx.HashExp{"id": use.PasswordID}).Execute()
	}
	metadata := appPasswordRequestMetadata(request)
	from := metadata.IP + appPasswordSignInPairSplitter + metadata.UserAgent
	if !appPasswordSignIns.begin(use.PasswordID, from, now) {
		return nil
	}
	err := app.RunInTransaction(func(txApp core.App) error {
		last := struct {
			IP        string `db:"ip"`
			UserAgent string `db:"user_agent"`
		}{}
		found, err := queryOne(txApp.DB().NewQuery(`SELECT [[ip]], [[user_agent]]
			FROM {{leafen_auth_audit_events}} INDEXED BY [[leafen_auth_audit_app_password_idx]]
			WHERE [[app_password_id]] = {:id} AND [[app_password_id]] != '' AND [[outcome]] = 'success'
			ORDER BY [[occurred_at]] DESC LIMIT 1`).Bind(dbx.Params{"id": use.PasswordID}), &last)
		if err != nil || found && last.IP+appPasswordSignInPairSplitter+last.UserAgent == from {
			return err
		}
		_, err = recordAuthAttemptInTransaction(txApp, authAuditAttempt{
			OwnerID: use.UserID, Method: authAuditMethodAppPassword, Phase: authAuditPhaseVerify, Outcome: authAuditOutcomeSuccess,
			Metadata: metadata, AppPasswordID: use.PasswordID, AppPasswordDoor: use.Door,
		})
		return err
	})
	appPasswordSignIns.end(use.PasswordID, from, now, err == nil)
	return err
}

// appPasswordRefused counts a wrong app password — a password no one has
// there, taken back, another person's, or one whose person may no longer
// act — for where it came from and the name it gave (appPasswordMisses), and
// writes it to the sign-in log, unless the same refusal was written lately or
// the log takes no more from there. A record that can't be written is logged:
// the refusal is answered all the same.
func appPasswordRefused(app core.App, request *http.Request, misses, username string, door appPasswordDoor, now time.Time) {
	appPasswordMisses.miss(misses, now)
	metadata := appPasswordRequestMetadata(request)
	same := appPasswordRefusalSame(misses, metadata.UserAgent, door)
	if first, _ := appPasswordRefusalsLately.admit(same, now); !first {
		return
	}
	if !appPasswordRefusalWritten(app, request, now) {
		appPasswordRefusalsLately.forget(same)
		return
	}
	email, isEmail := normalizeEmailIdentity(username)
	ownerID, err := appPasswordNamedAccount(app, username, email, isEmail)
	if err != nil {
		// Its account unread, the wrong password is still kept, under no one.
		app.Logger().Warn("leafen: a wrong app password's account went unread for the sign-in log", "error", err)
	}
	if _, err := recordAuthAttempt(app, authAuditAttempt{
		OwnerID: ownerID, TargetEmail: email, Method: authAuditMethodAppPassword, Phase: authAuditPhaseVerify,
		Outcome: authAuditOutcomeFailure, ReasonCode: errorCodeInvalidCredentials, ReasonStatus: http.StatusUnauthorized,
		Metadata: metadata, AppPasswordDoor: door,
	}); err != nil {
		appPasswordRefusalsLately.forget(same)
		app.Logger().Warn("leafen: a wrong app password went unrecorded in the sign-in log", "error", err)
	}
}

// appPasswordRefusalsLately are the wrong app passwords written in the last
// appPasswordSignInRepeat, by appPasswordRefusalSame.
var appPasswordRefusalsLately = newRequestWindowLimiter(1, appPasswordSignInRepeat)

// appPasswordRefusalSame is what makes two wrong app passwords the same: the
// address and name they are counted by (misses), the program and the door.
// The program is as long as its sender writes it, so what is kept is a digest.
func appPasswordRefusalSame(misses, program string, door appPasswordDoor) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{misses, program, door.Service, door.InstallID}, appPasswordSignInPairSplitter)))
	return string(digest[:])
}

// The lines of wrong app passwords written from one place — an address, an
// IPv6 one by its /64, as the request limits count one — and, behind a
// hidden address (requestAddressHidden) or past a container's gateway or a
// loopback (requestLimitShare), from all the people there; and
// the places whose lines past the count the server's log was told of.
var (
	appPasswordRefusalLines       = newRequestWindowLimiter(appPasswordRefusalsWritten, appPasswordFailureWindow)
	appPasswordRefusalLinesHidden = newRequestWindowLimiter(appPasswordRefusalsWritten*requestLimitHiddenShare, appPasswordFailureWindow)
	appPasswordRefusalsUnwritten  = newRequestWindowLimiter(1, appPasswordFailureWindow)
)

// appPasswordRefusalWritten is whether the sign-in log takes another wrong
// app password from where a request comes from. The first one it doesn't take
// is told to the server's log, once a window.
func appPasswordRefusalWritten(app core.App, request *http.Request, now time.Time) bool {
	lines, address, share := appPasswordRefusalLines, requestLimitAddress(requestClientAddress(request)), requestLimitShare(request)
	if requestAddressHidden(request) {
		lines, share = appPasswordRefusalLinesHidden, ""
	}
	written, _ := lines.admit(address, now)
	// Past a container's gateway or a loopback, with all the people named there too.
	if written && share != "" {
		if written, _ = appPasswordRefusalLinesHidden.admit(share, now); !written {
			lines.refund(address)
			lines, address = appPasswordRefusalLinesHidden, share
		}
	}
	if !written {
		if first, _ := appPasswordRefusalsUnwritten.admit(address, now); first {
			app.Logger().Warn("leafen: more wrong app passwords from one address than the sign-in log takes; the rest are refused without a line each",
				"address", address, "lines", lines.limit, "window", appPasswordFailureWindow.String())
		}
	}
	return written
}

// appPasswordNamedAccount is the account a wrong app password's name gives:
// the one with that address, or the one whose app password has that ID;
// "" for none. err is a read that failed.
func appPasswordNamedAccount(app core.App, username, email string, isEmail bool) (string, error) {
	if isEmail {
		account, err := findAccountByEmail(app, email)
		if err != nil {
			return "", refusedUnlessStorage(nil, err)
		}
		return account.Id, nil
	}
	if username == "" {
		return "", nil
	}
	holder := struct {
		UserID string `db:"user_id"`
	}{}
	_, err := queryOne(app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_app_passwords}} WHERE [[id]] = {:id}
		UNION ALL SELECT [[user_id]] FROM {{leafen_service_app_passwords}} WHERE [[id]] = {:id} LIMIT 1`).
		Bind(dbx.Params{"id": username}), &holder)
	return holder.UserID, err
}

// appPasswordRequestMetadata is where a request comes from and the program
// that sent it, as the sign-in log keeps them.
func appPasswordRequestMetadata(request *http.Request) browserSessionMetadata {
	return browserSessionMetadata{
		UserAgent: boundedAuthAuditMetadata(request.UserAgent(), maxAuthSessionUserAgentLength),
		IP:        boundedAuthAuditMetadata(requestClientAddress(request), maxAuthSessionIPLength),
	}
}

// appPasswordSignIns remembers, by password, the address and program its
// last sign-in in the log came from and those written lately, so the
// requests after it read nothing; a password it doesn't hold is read from
// the log. A pair being written isn't written twice by requests at once.
var appPasswordSignIns = &appPasswordSignInMemo{
	passwords: map[string]*appPasswordSignInsWritten{}, writing: map[string]bool{},
}

type appPasswordSignInMemo struct {
	mu        sync.Mutex
	passwords map[string]*appPasswordSignInsWritten
	writing   map[string]bool
}

type appPasswordSignInsWritten struct {
	last    string
	written map[string]time.Time
}

// begin is whether a sign-in from a pair may need writing: not the last one
// written for the password, nor one written for it lately, nor one being
// written now.
func (memo *appPasswordSignInMemo) begin(passwordID, from string, now time.Time) bool {
	memo.mu.Lock()
	defer memo.mu.Unlock()
	if known := memo.passwords[passwordID]; known != nil {
		if written, ok := known.written[from]; known.last == from || ok && now.Sub(written) < appPasswordSignInRepeat {
			return false
		}
	}
	if memo.writing[passwordID+appPasswordSignInPairSplitter+from] {
		return false
	}
	memo.writing[passwordID+appPasswordSignInPairSplitter+from] = true
	return true
}

// end notes a pair as the password's last, once the log holds it.
func (memo *appPasswordSignInMemo) end(passwordID, from string, now time.Time, kept bool) {
	memo.mu.Lock()
	defer memo.mu.Unlock()
	delete(memo.writing, passwordID+appPasswordSignInPairSplitter+from)
	if !kept {
		return
	}
	if len(memo.passwords) >= appPasswordSignInsRemembered {
		memo.passwords = map[string]*appPasswordSignInsWritten{}
	}
	known := memo.passwords[passwordID]
	if known == nil {
		known = &appPasswordSignInsWritten{written: map[string]time.Time{}}
		memo.passwords[passwordID] = known
	}
	known.last = from
	known.written[from] = now
	for len(known.written) > appPasswordSignInPairsKept {
		oldest := ""
		for pair, at := range known.written {
			if pair != from && (oldest == "" || at.Before(known.written[oldest])) {
				oldest = pair
			}
		}
		delete(known.written, oldest)
	}
}

// authAuditAppPasswords names, for an account's sign-in log rows by app
// password, the password as it is called now (none once taken back) and
// the service or app it signed in to, by row.
func authAuditAppPasswords(app core.App, ownerID string, rows []storedAuthAuditEvent) (map[string]*authAuditAppPasswordResponse, error) {
	named := map[string]*authAuditAppPasswordResponse{}
	ids, installs := []string{}, map[string]map[string]string{}
	for _, row := range rows {
		if row.Method != authAuditMethodAppPassword {
			continue
		}
		if row.AppPasswordID != "" {
			ids = append(ids, row.AppPasswordID)
		}
		if row.AppPasswordInstallID != "" {
			installs[row.AppPasswordInstallID] = nil
		}
	}
	names := map[string]string{}
	if len(ids) > 0 {
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		found := []struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}{}
		if err := queryAll(app.DB().NewQuery(`SELECT [[id]], [[name]] FROM {{leafen_app_passwords}}
				WHERE [[user_id]] = {:owner} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			UNION ALL SELECT [[id]], [[name]] FROM {{leafen_service_app_passwords}}
				WHERE [[user_id]] = {:owner} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
			Bind(dbx.Params{"owner": ownerID, "ids": string(encoded)}), &found); err != nil {
			return nil, err
		}
		for _, password := range found {
			names[password.ID] = password.Name
		}
	}
	for installID := range installs {
		installs[installID] = map[string]string{}
		install, err := loadAppInstall(app, installID)
		if errors.Is(err, errAppInstallNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		_, manifest, err := loadAppPackage(app, install.PackageHash)
		if errors.Is(err, errAppPackageNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		if len(manifest.Name) > 0 {
			installs[installID] = manifest.Name
		}
	}
	for _, row := range rows {
		if row.Method != authAuditMethodAppPassword {
			continue
		}
		entry := &authAuditAppPasswordResponse{ID: row.AppPasswordID, Name: names[row.AppPasswordID], Service: row.AppPasswordService,
			AppName: map[string]string{}}
		if row.AppPasswordService != "" {
			entry.AppName["en"] = row.AppPasswordService
			// Named on or off: the log keeps a service turned off since (service_switches.go).
			for _, service := range mountedServices {
				if service.Name == row.AppPasswordService {
					entry.AppName["en"] = serviceCalled(service)
					break
				}
			}
		} else if row.AppPasswordInstallID != "" {
			entry.AppName = installs[row.AppPasswordInstallID]
		}
		named[row.ID] = entry
	}
	return named, nil
}
