package app

import "net/http"

// endedSignInAtService says whether a request to a service's route came with
// a sign-in's token this server no longer reads as anyone's: it ran out, its
// account's password was changed, or the server's data is another's since. The
// documents' API refuses such a request itself, as one that needs a sign-in;
// a service would be handed it with nobody in it, and answers that in its own
// form or as anyone, so its screens couldn't tell that their person has to
// sign in again. It is refused before the service, as a sign-in ended from
// another device is (validateBrowserSession), and the shared layer its
// screens call through goes to the sign-in screen by that one answer
// (shared-web/src/signedInRequests.ts signInAnewOnceEnded). claims are the
// token's, unread by any key: they only name the kind of credential it is.
func endedSignInAtService(request *http.Request, claims map[string]any) bool {
	sessionID, _ := claims[authSessionClaim].(string)
	return sessionID != "" && serviceRoute(request.URL.Path)
}
