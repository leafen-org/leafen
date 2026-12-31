package platform

import (
	"cmp"
	"context"
	"net/url"
	"slices"
)

// Where what an app sees as its person could go from this server, told to
// each person in one line as they let it (platform-web allow.ts): by the ways
// out open to it now, not all its version asks. What they let it holds while
// the app goes no further than that line said (out_consent.go).

// outTo is where what an app sees could go now.
type outTo struct {
	// Anyone is a way out that reaches anyone, the app's own or by another app
	// it works with; Unnamed one to a place the line names no more than as the
	// administrator's choice, or the guests they let in; and Places the ones
	// its manifest names, all of them.
	Anyone  bool     `json:"anyone,omitempty"`
	Unnamed bool     `json:"unnamed,omitempty"`
	Places  []string `json:"places,omitempty"`
	// Emails are where people's email addresses may go (network.emails), "" for
	// one named no more than as the administrator's choice. The app never sees
	// those, so they are told apart from what it does.
	Emails []string `json:"emails,omitempty"`
	// Others says the line counts where the other apps it works with could send
	// what it tells them, as it does wherever it is worked out now: one kept
	// before told only of those that reach anyone (fillToldOut).
	Others bool `json:"others,omitempty"`
}

// none says nothing the app sees goes out.
func (now outTo) none() bool { return !now.Anyone && !now.Unnamed && len(now.Places) == 0 }

// within says that one told what told says was told of all of it.
func (now outTo) within(told outTo) bool {
	if slices.ContainsFunc(now.Emails, func(place string) bool { return !slices.Contains(told.Emails, place) }) {
		return false
	}
	switch {
	case now.none(), told.Anyone:
		return true
	case now.Anyone:
		return false
	case told.Unnamed:
		// "Places your administrator allowed" is each of them, one the manifest names too.
		return true
	case now.Unnamed:
		return false
	}
	return !slices.ContainsFunc(now.Places, func(place string) bool { return !slices.Contains(told.Places, place) })
}

// outTold is the line a person is told.
type outTold struct {
	// To is "anyone" for an app with a way out that reaches anyone, itself or
	// by another app it works with, "some" for one that reaches places its
	// manifest or the administrator names, and "none" for one with no way out.
	To string `json:"to"`
	// Places are the first of those named, and More how many there are beside.
	Places []string `json:"places,omitempty"`
	More   int      `json:"more,omitempty"`
	// Stands are the services it changes things in, whose places people opened
	// to those outside show what it writes there (standsOpenAt): said beside the
	// line, and no further way out than it says.
	Stands []string `json:"stands,omitempty"`
	// Emails are where people's email addresses may go, "" for one the administrator chose.
	Emails []string `json:"emails,omitempty"`
}

// mostPlacesTold is how many places the line names.
const mostPlacesTold = 3

// line is how it is told to a person told of told before: the places new to them first.
func (now outTo) line(told outTo) outTold {
	switch {
	case now.none():
		return outTold{To: "none"}
	case now.Anyone:
		return outTold{To: "anyone", Emails: now.Emails}
	case now.Unnamed:
		return outTold{To: "some", Emails: now.Emails}
	}
	places := slices.Clone(now.Places)
	slices.SortStableFunc(places, func(one, other string) int {
		return cmp.Compare(slices.Index(told.Places, one), slices.Index(told.Places, other))
	})
	return outTold{To: "some", Places: places[:min(len(places), mostPlacesTold)], More: max(len(places)-mostPlacesTold, 0), Emails: now.Emails}
}

// beside says with the line where what the app writes is seen from outside all
// the same (standsOpenAt), but where it may go anywhere as it is.
func (line outTold) beside(manifest Manifest) outTold {
	if line.To != "anyone" {
		line.Stands = writesIn(manifest)
	}
	return line
}

// same says a screen showed this very line.
func (line outTold) same(shown outTold) bool {
	return line.To == shown.To && line.More == shown.More && slices.Equal(line.Places, shown.Places) && slices.Equal(line.Emails, shown.Emails)
}

// outTo is where what an app sees could go as things stand.
func (service *Service) outTo(ctx context.Context, app *installed) outTo {
	return service.looksOut(ctx).of(app)
}

// emailsGoTo are the hosts people's email addresses may go to, "" for one the
// administrator sets or on the private network, which isn't told to everyone.
func (manifest Manifest) emailsGoTo() []string {
	network, hosts := partOf(manifest.Network), []string{}
	for _, entry := range network.Relay {
		if !slices.Contains(network.Emails, entry.URL) {
			continue
		}
		host := ""
		if at, err := url.Parse(entry.URL); err == nil && !entry.PrivateNetwork && !atSetting(entry.URL) {
			host = at.Host
		}
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return hosts
}
