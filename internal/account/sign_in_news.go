package account

// SignInNews is what a service hears of somebody's login: that they logged in,
// were refused, or logged out on their own device. It says who, never from
// where: that is the server's own login records', read by Checks.SignIns under
// its rule.
type SignInNews string

const (
	SignedIn      SignInNews = "signed_in"
	SignInRefused SignInNews = "refused"
	SignedOut     SignInNews = "signed_out"
)
