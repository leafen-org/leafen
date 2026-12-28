package outbound

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
)

// Where an answer came from: the address a call was sent on to last, which an
// app is told with the answer. A service often keeps what was asked for at
// another host than the one asked — a calendar's home, a file's store —, and
// what a call carries stays with the host it was meant for: told where it came
// to, the app asks there itself, by the entry of that address. It is always one
// the app may ask: every place a call is sent on to is held to its entries, or
// to what is read of the web, before it is gone to.

// answeredAt is an address as an app is told it answered.
func answeredAt(address *url.URL, masked map[string]string) string {
	at := *address
	at.Fragment, at.RawFragment = "", ""
	return toldAddress(at.Redacted(), masked)
}

// toldAddress hides the values Masker does in an address, or a part of one, as
// they are and as an address writes them: a service that puts what it was
// given into the address it sends a call on to escapes some of it.
func toldAddress(address string, masked map[string]string) string {
	values := []string{}
	for _, value := range masked {
		if len(value) >= 4 {
			values = append(values, value)
		}
	}
	// The longest first: one may hold another.
	slices.SortFunc(values, func(one, other string) int { return cmp.Compare(len(other), len(one)) })
	for _, value := range values {
		for _, spaced := range []bool{false, true} {
			address = hiddenIn(address, value, spaced)
		}
	}
	return address
}

// hiddenIn hides a value in an address whichever of its letters are escaped
// there; spaced says a plus stands for a space, as in a form's fields.
func hiddenIn(address, value string, spaced bool) string {
	plain, from := unescapedAddress(address, spaced)
	left, done := strings.Builder{}, 0
	for {
		at := strings.Index(plain[done:], value)
		if at < 0 {
			break
		}
		left.WriteString(address[from[done]:from[done+at]])
		left.WriteString("[secret]")
		done += at + len(value)
	}
	if done == 0 {
		return address
	}
	left.WriteString(address[from[done]:])
	return left.String()
}

// unescapedAddress is an address with its escapes undone, and where in it each
// byte of that began, its end last.
func unescapedAddress(address string, spaced bool) (plain string, from []int) {
	undone := make([]byte, 0, len(address))
	for at := 0; at < len(address); {
		from = append(from, at)
		letter, took := address[at], 1
		if letter == '%' && at+2 < len(address) {
			if whole, err := url.PathUnescape(address[at : at+3]); err == nil {
				letter, took = whole[0], 3
			}
		} else if letter == '+' && spaced {
			letter = ' '
		}
		undone = append(undone, letter)
		at += took
	}
	return string(undone), append(from, len(address))
}
