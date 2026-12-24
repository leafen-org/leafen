package appframe

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// Hold puts a frame's policy on the answer with one of its files, and beside
// it the addresses the frame's browser may reach at all, for whatever it would
// do there: the server the file came from and those the policy itself names —
// the server's other addresses, and the outside ones its administrator
// opened. The policy says what each may be reached for, the list that there
// are no others, so an app nobody opened an address for has its own server
// alone. What a page makes in itself, frames and workers among them, is held
// to its list too. webrtc is whether the app keeps its peer connections.
func Hold(header http.Header, policy string, webrtc bool) {
	header.Set("Content-Security-Policy", policy)
	header.Set("Connection-Allowlist", reach(policy, webrtc))
	// And the older header some browsers go by.
	header.Set("X-DNS-Prefetch-Control", "off")
}

// policyAddress is an address a policy names: its scheme, and its host, which
// may start with "*.", with its port.
var policyAddress = regexp.MustCompile(`^(http|ws)(s?)://((?:\*\.)?[A-Za-z0-9._-]+(?::[0-9]{1,5})?)(?:/|$)`)

// reach writes the list from the policy, so that the two never name
// different addresses. An address stands in it by its host alone, a socket's
// as the http one it is asked for at. Where an allowed address answers with
// another, the policy, which each step is held to, says whether to go on.
func reach(policy string, webrtc bool) string {
	allowed := []string{"response-origin"}
	for _, directive := range strings.FieldsFunc(policy, func(char rune) bool { return char == ';' || char == ',' }) {
		words := strings.Fields(directive)
		if len(words) == 0 || !strings.HasSuffix(words[0], "-src") {
			continue
		}
		for _, source := range words[1:] {
			parts := policyAddress.FindStringSubmatch(source)
			if parts == nil {
				continue
			}
			if address := `"http` + parts[2] + "://" + parts[3] + `"`; !slices.Contains(allowed, address) {
				allowed = append(allowed, address)
			}
		}
	}
	list := "(" + strings.Join(allowed, " ") + ");redirects=allow"
	if webrtc {
		list += ";webrtc=allow"
	}
	return list
}
