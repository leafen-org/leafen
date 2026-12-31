package app

import (
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// socketSignIn is the sign-in a screen's socket came with — the workspace's
// change socket, and the one that says the server is open — and goes on by:
// a browser's or a device's, or a connection's key. Its token is read once,
// as the socket opens, by the read every request's is (activeBrowserSessionID);
// after that the sign-in itself is asked about, as the token a device opened
// the socket with is renewed in its time (auth_session_token_rotation.go)
// while the socket stays open.
type socketSignIn struct {
	user      *core.Record
	sessionID string
	key       string
	// workspaces a key reaches; a person's own sign-in reaches theirs.
	workspaces []string
	// follows is the workspace a key's socket hears the changes of.
	follows []string
}

// socketSignInOf is the sign-in a token names, errAuthSessionInvalid for one
// that ended or none, or the failed read's error.
func (a *ygoRoomAuthorization) socketSignInOf(token string) (socketSignIn, error) {
	if strings.HasPrefix(token, userKeyPrefix) {
		key, found, err := findUserKey(a.app, token)
		if err != nil || !found {
			return socketSignIn{}, refusedUnlessStorage(errAuthSessionInvalid, err)
		}
		user, err := a.app.FindRecordById("users", key.OwnerID)
		if err != nil {
			return socketSignIn{}, refusedUnlessStorage(errAuthSessionInvalid, err)
		}
		return socketSignIn{user: user, key: token, workspaces: key.WorkspaceIDs}, nil
	}
	user, err := a.app.FindAuthRecordByToken(token, core.TokenTypeAuth)
	if err != nil || user.Collection().Name != "users" {
		return socketSignIn{}, refusedUnlessStorage(errAuthSessionInvalid, err)
	}
	sessionID, err := activeBrowserSessionID(a.app, token, user.Id)
	return socketSignIn{user: user, sessionID: sessionID}, err
}

// reaches says whether the sign-in may follow a workspace of its person's.
func (signIn socketSignIn) reaches(workspaceID string) bool {
	return signIn.key == "" || slices.Contains(signIn.workspaces, workspaceID)
}

// socketSignInEnded says whether an open socket's sign-in ended since. One
// that couldn't be read hasn't: the socket asks again later.
func (a *ygoRoomAuthorization) socketSignInEnded(signIn socketSignIn) bool {
	if signIn.key != "" {
		key, found, err := findUserKey(a.app, signIn.key)
		if err != nil || !found || key.OwnerID != signIn.user.Id || !key.takesAPI() {
			return err == nil
		}
		// The workspace it follows, by its organization now.
		denial, err := userKeyPolicyDenial(a.app, key, userKeyScopeRead, signIn.follows)
		// dropped read: unread, it hasn't ended; the socket asks again later
		return err == nil && denial != ""
	}
	return errors.Is(openAuthSession(a.app, signIn.sessionID, signIn.user.Id), errAuthSessionInvalid)
}
