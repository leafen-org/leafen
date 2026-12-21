//go:build linux && !android

package main

// systemShowsAppNotices: a Linux desktop doesn't say whether the person
// turned an app's notifications off.
func systemShowsAppNotices() bool { return true }

// noticesAllowedAfterNo: a Linux desktop asks no one.
func noticesAllowedAfterNo() bool { return false }
