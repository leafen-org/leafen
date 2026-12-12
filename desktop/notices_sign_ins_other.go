//go:build !((darwin && !ios) || windows)

package main

// noticeSignInKept is a desktop's (notices_sign_ins_desktop.go): a phone's
// window hands its background refresh what to watch.
func noticeSignInKept(string, string) {}
