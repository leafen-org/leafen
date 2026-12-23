package outbound

import (
	"fmt"
	"slices"
	"strings"
)

// method is one HTTP method as apps use it, out of Leafen and into it: what
// Leafen goes by of each is said here, and nowhere else.
type method struct {
	name string
	// sent says an app may send it outside. COPY and MOVE aren't: where they
	// write is a second address, in a header (Destination), which no entry is
	// asked about. Nor is what locks, searches or says who may.
	sent bool
	// reads says it changes nothing where it goes, as its standard has it (RFC
	// 9110 9.2.1, "safe"; 4918 9.1; 3253 3.6): an action that only reads sends
	// these alone.
	reads bool
	// turns says a 301 or a 302 makes a GET of it, with no body, as has always
	// been done of a POST. Any other goes on as it is, its body with it.
	turns bool
}

// methods are HTTP's own and WebDAV's, CalDAV's and CardDAV's.
var methods = []method{
	{name: "GET", sent: true, reads: true},
	{name: "HEAD", sent: true, reads: true},
	{name: "POST", sent: true, turns: true},
	{name: "PUT", sent: true},
	{name: "PATCH", sent: true},
	{name: "DELETE", sent: true},
	{name: "OPTIONS", sent: true, reads: true},
	{name: "PROPFIND", sent: true, reads: true},
	{name: "PROPPATCH", sent: true},
	{name: "MKCOL", sent: true},
	{name: "COPY"},
	{name: "MOVE"},
	{name: "LOCK"},
	{name: "UNLOCK"},
	{name: "REPORT", sent: true, reads: true},
	{name: "MKCALENDAR", sent: true},
	{name: "SEARCH", reads: true},
	{name: "ACL"},
}

// EndpointMethods are the methods an endpoint may take: every one Leafen knows.
var EndpointMethods = named(func(method) bool { return true })

// ReadingMethods are the methods an app sends outside that change nothing there.
var ReadingMethods = named(func(each method) bool { return each.sent && each.reads })

// Reads says whether a method an app sends outside changes nothing there.
func Reads(name string) bool { return slices.Contains(ReadingMethods, strings.ToUpper(name)) }

// Sent is why an app doesn't send a method outside, nil for one it does.
func Sent(name string) error {
	if sent := named(func(each method) bool { return each.sent }); !slices.Contains(sent, strings.ToUpper(name)) {
		return fmt.Errorf("the method isn't one apps send outside: %s", strings.Join(sent, ", "))
	}
	return nil
}

func named(which func(method) bool) []string {
	names := []string{}
	for _, each := range methods {
		if which(each) {
			names = append(names, each.name)
		}
	}
	return names
}

// methodOf is a method by its name, in capitals; none is one Leafen doesn't know.
func methodOf(name string) method {
	if at := slices.IndexFunc(methods, func(each method) bool { return each.name == name }); at >= 0 {
		return methods[at]
	}
	return method{}
}
