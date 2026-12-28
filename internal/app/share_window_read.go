package app

import (
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// shareWindowRead is what a share window — a page's or a database's — reads
// on: the people who have it, after the last one listed (Permission), or the
// people and groups to invite, after the last one offered (Principal) or
// those whose name or address holds what was typed (Words). One list at a
// time; the zero value reads the window from its start. A page's window that
// holds all its people reads, after its own change of one, that one's lines
// alone (Of, "user:<id>" or "email:<address>"): read again whole, a page
// shared with thousands read every window of them for each one invited.
type shareWindowRead struct {
	Permission, Principal, Words string
	Of                           shareLinesOf
	// Server are the server's people Words finds for the reader
	// (serverPeopleFound); nil while nothing is typed.
	Server *[]ServerPerson
}

// shareLinesOf names a person or an address whose own lines of a page's
// share window are read alone; the zero value names none.
type shareLinesOf struct{ Type, ID string }

// ofInvitees tells a read of the people to invite alone.
func (read shareWindowRead) ofInvitees() bool { return read.Principal != "" || read.Words != "" }

func askedShareWindowRead(event *core.RequestEvent) (shareWindowRead, error) {
	query := event.Request.URL.Query()
	read := shareWindowRead{
		Permission: strings.TrimSpace(query.Get("permissionCursor")),
		Principal:  strings.TrimSpace(query.Get("principalCursor")),
		Words:      strings.TrimSpace(query.Get("principalQuery")),
	}
	of := strings.TrimSpace(query.Get("permissionsOf"))
	lists := 0
	for _, asked := range []string{read.Permission, read.Principal, read.Words, of} {
		if asked != "" {
			lists++
		}
	}
	if lists > 1 {
		return read, publicMutationRefused("permissionCursor, principalCursor, principalQuery and permissionsOf go one at a time")
	}
	if of != "" {
		kind, id, _ := strings.Cut(of, ":")
		if id = strings.TrimSpace(id); kind == publicMutationPrincipalEmail {
			id = normalizePageShareEmail(id)
		}
		if (kind != publicMutationPrincipalUser && kind != publicMutationPrincipalEmail) || id == "" {
			return read, publicMutationRefused("permissionsOf is user:<account> or email:<address>")
		}
		read.Of = shareLinesOf{Type: kind, ID: id}
	}
	if utf8.RuneCountInString(read.Words) > organizationPeopleQueryRunes {
		return read, publicMutationRefused("principalQuery is a name or an address, or a part of one")
	}
	if read.Words != "" {
		found, err := serverPeopleFound(event, read.Words)
		if err != nil {
			return read, err
		}
		read.Server = &found
	}
	return read, nil
}
