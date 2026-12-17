package app

import (
	"context"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A program that signs in only by a name and a password — Finder or rclone
// over WebDAV, a password manager's extension — signs in with an app password
// on a service's paths for them (service_app_passwords.go) or at an app's
// endpoints (app_platform_endpoints.go), after the request limits have counted
// its request. The limits read beforehand whose password it carries, so the
// program counts against its person, wherever it connects from: an office's
// people behind one address each keep their own count, rather than sharing
// one among all their file programs. The
// password is found by its hash alone, one indexed read of the same row its
// sign-in reads, and nothing is written: its time of last use and a wrong
// password's count stay with the sign-in. A password that is no one's counts
// by its address, as a request without one does, so wrong tries stay held to
// an address's count.
//
// A person's programs have a count of their own, apart from their signed-in
// screens', and a wide one. A file program asks far more than a person does:
// Finder sends some twenty requests for each small file it copies — looks the
// file up, locks it, writes it, unlocks it, and so for the file of its own it
// keeps beside each — so a folder of a hundred photos passed the screens'
// count and the copy stopped partway, and the person's own screens were
// refused for the rest of that minute. What an app calls in Leafen to answer
// a program at its endpoint counts there too, as the program asked for it
// (withRequestLimitProgram).

// requestLimitPrograms is how many requests a person's programs may make in
// a minute, each counted once: ten times what the Mac's own WebDAV client
// asked at its fastest when measured, some 500 a second, so that no copying
// reaches it and a program gone round in a loop does.
const requestLimitPrograms = 300_000

type requestLimitProgramKey struct{}

// withRequestLimitProgram has the calls into Leafen made with ctx count as
// those of this person's programs: an app answering one at its endpoint reads
// the folder and keeps the file by calls of its own, a dozen and more for a
// small file, and counted as the person's they filled the screens' count
// within a minute's copying — the program was turned away partway, and so
// were the person's screens.
func withRequestLimitProgram(ctx context.Context, userID string) context.Context {
	if userID == "" {
		return ctx
	}
	return context.WithValue(ctx, requestLimitProgramKey{}, userID)
}

// requestLimitProgramOf is the person whose programs ctx's calls count as,
// or "".
func requestLimitProgramOf(ctx context.Context) string {
	userID, _ := ctx.Value(requestLimitProgramKey{}).(string)
	return userID
}

// requestLimitProgramPerson is the person whose programs a request counts
// as: a call made for one, or a request signed in by their app password; ""
// for any other.
func requestLimitProgramPerson(event *core.RequestEvent) string {
	if userID := requestLimitProgramOf(event.Request.Context()); userID != "" {
		return userID
	}
	return requestLimitAppPasswordPerson(event)
}

// requestLimitAppPasswordPerson is the person whose app password a request
// carries where one signs a program in, "" where it carries none of anyone's.
func requestLimitAppPasswordPerson(event *core.RequestEvent) string {
	request := event.Request
	secret, table, where := requestLimitAppPassword(request)
	if secret == "" {
		return ""
	}
	params := dbx.Params{"hash": appPasswordHash(secret)}
	condition := "[[secret_hash]] = {:hash}"
	if where != "" {
		params["service"], condition = where, condition+" AND [[service]] = {:service}"
	}
	person := struct {
		UserID string `db:"user_id"`
	}{}
	// dropped read: unread, the request counts by its address, as before the password was read
	if found, err := queryOne(event.App.DB().NewQuery("SELECT [[user_id]] FROM {{"+table+"}} WHERE "+condition+" LIMIT 1").
		Bind(params), &person); err != nil || !found {
		return ""
	}
	return person.UserID
}

// requestLimitAppPassword is the app password a request carries where one
// signs a program in — Basic on a service's paths for them; Basic or a
// bearer at an app's endpoints — with the table it is kept in and, for a
// service's, the service it was made for.
func requestLimitAppPassword(request *http.Request) (secret, table, service string) {
	path := request.URL.Path
	_, password, basic := request.BasicAuth()
	if taking, found := serviceTakingAppPasswords(path); found {
		if !basic {
			return "", "", ""
		}
		return strings.TrimSpace(password), serviceAppPasswordsTable, taking.Name
	}
	if !strings.HasPrefix(path, appEndpointAddressPrefix) {
		return "", "", ""
	}
	if !basic {
		bearer, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
		if !found {
			return "", "", ""
		}
		password = bearer
	}
	return strings.TrimSpace(password), appPasswordsTable, ""
}
