package store

import (
	"errors"
	"regexp"
	"strings"
)

// What another server says of itself is kept here only as it may be: an ID
// of the form IDs have — a person's, a conversation's, a canvas's and an
// organization's there —, a name no longer than ours are, and nothing that
// is another server's already.

var (
	// ErrWords is an ID or a name another server said that isn't one.
	ErrWords = errors.New("messenger: what another server said is no ID")
	// ErrAnothers is what another server said is its own and is kept here
	// as a third one's.
	ErrAnothers = errors.New("messenger: what a server said is its own is another's")
)

var (
	remoteID = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,30}$`)
	// Invitations are named by longer random words.
	remoteInvite = regexp.MustCompile(`^[A-Za-z0-9_-]{2,64}$`)
)

// RemoteIDOK says whether a word of another server's may be an ID.
func RemoteIDOK(id string) bool { return remoteID.MatchString(id) }

// RemoteInviteOK says whether one may be an invitation's.
func RemoteInviteOK(id string) bool { return remoteInvite.MatchString(id) }

// mostRemoteName is how long a name another server says may be.
const mostRemoteName = 80

// RemoteName is a name another server said, on one line and no longer than
// a name here.
func RemoteName(name string) string {
	runes := []rune(strings.Join(strings.Fields(name), " "))
	return string(runes[:min(len(runes), mostRemoteName)])
}
