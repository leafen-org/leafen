package app

type authProviderClaims struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	// EmailDenied: the provider says the email isn't verified.
	EmailDenied bool
	Name        string
	// ObjectID is a directory's own id for the person ("oid"), which
	// Microsoft's tokens give beside a subject of the client's.
	ObjectID string
	// Raw is everything the token said, with what userinfo added to it.
	Raw map[string]any
	// Userinfo is why the provider's userinfo, which the login needed,
	// couldn't be used; nil when it was, or wasn't needed.
	Userinfo *authProviderUserinfoFailure
	// SecondFactor: the provider vouched this sign-in used more than one factor.
	SecondFactor bool
}
