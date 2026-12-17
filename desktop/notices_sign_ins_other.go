//go:build !((darwin && !ios) || windows)

package main

// phoneSignInKept is where a phone build hears what the app keeps for each
// server: its own files set it before the window opens, and it is called
// each time the credential broker keeps, reads or drops a profile's sign-in
// — secret "" when none is kept, as after signing out — so the phone can
// make that account's device key and subscribe it to push, or drop them. It
// runs under the broker's lock, so it hands anything slow to a goroutine of
// its own and doesn't call the broker back. nil on any other build: nothing
// listens.
var phoneSignInKept func(profile, secret string)

// noticeSignInKept tells the phone build's hook, when it set one, what the
// app keeps for a profile now (credentials.go); a desktop's menu bar is told
// in notices_sign_ins_desktop.go instead.
func noticeSignInKept(profile, secret string) {
	if hook := phoneSignInKept; hook != nil {
		hook(profile, secret)
	}
}
