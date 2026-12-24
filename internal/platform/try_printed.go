package platform

import (
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/appengine"
)

// What an app's worker prints — println, and what Go says of a panic — is
// shown to whoever makes the app, under the run that printed it. It is only
// where apps are tried: it may hold what people wrote, so on any other server
// it goes nowhere, its log included (appengine.Call.Printed).

const (
	// mostPrinted is how much of what one run printed is kept, its latest.
	mostPrinted = 16 << 10
	// mostPrintedKept is how much of all the runs' is kept, the latest.
	mostPrintedKept = 16 << 20
	// printedRest is how long a run that goes on prints before that is kept as one.
	printedRest = time.Second
)

// printed is what a run prints.
type printed struct {
	mu   sync.Mutex
	text []byte
	cut  bool
	// waits says a run that goes on has printed since it was last kept, and says keeps it.
	waits bool
	says  func()
}

func (printed *printed) hears(said []byte) {
	printed.mu.Lock()
	defer printed.mu.Unlock()
	if printed.text = append(printed.text, said...); len(printed.text) > mostPrinted {
		printed.text, printed.cut = append([]byte(nil), printed.text[len(printed.text)-mostPrinted:]...), true
	}
	if printed.says != nil && !printed.waits {
		printed.waits = true
		time.AfterFunc(printedRest, printed.says)
	}
}

// taken is what was printed since it was last taken, as text.
func (printed *printed) taken() string {
	printed.mu.Lock()
	defer printed.mu.Unlock()
	text, cut := printed.text, printed.cut
	printed.text, printed.cut, printed.waits = nil, false, false
	for len(text) > 0 && cut && !utf8.RuneStart(text[0]) {
		text = text[1:]
	}
	said := strings.TrimRight(strings.ToValidUTF8(string(text), "\uFFFD"), "\r\n\t ")
	if cut {
		said = "…" + said
	}
	return said
}

// hears has what a run's worker prints kept: with the run as it ends or, for
// one that goes on beside the server, as it prints.
func (service *Service) hears(run performance, call *appengine.Call, kept triedRun) *printed {
	heard := &printed{}
	if run.long != nil {
		heard.says = func() {
			if said := heard.taken(); said != "" {
				kept.At, kept.Printed, kept.On = stamp(appNow()), said, true
				service.tries.keep(kept)
			}
		}
	}
	call.Printed = heard.hears
	return heard
}

// forgetPrinted lets go of what the earlier runs printed, to half of what is kept.
func (tries *tries) forgetPrinted() {
	tries.printed = 0
	for at := len(tries.runs) - 1; at >= 0; at-- {
		if tries.printed += len(tries.runs[at].Printed); tries.printed > mostPrintedKept/2 {
			tries.printed -= len(tries.runs[at].Printed)
			tries.runs[at].Printed = ""
		}
	}
}
