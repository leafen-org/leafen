//go:build ios || android

package main

// noticeServersReached: a phone's window asks its servers itself, at the
// addresses its own list says.
func noticeServersReached(map[string]string, bool) {}
