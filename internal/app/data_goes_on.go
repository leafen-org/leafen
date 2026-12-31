package app

import (
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The data a standby takes over is in a new epoch, as a restored backup's is
// (data_epoch.go), but it isn't another history: it goes on from the primary's,
// seconds behind it at most. A device that reaches the server at the address
// the primary had keeps changes made while no server answered, which nothing on
// this one undoes. Asked about them as after a restore, everybody was told at
// once that they go away, where a server only started again takes them in by
// itself (2026-12-30). So the server says which epochs its data goes on from,
// and the device, its copies from one of them, goes on with this one without
// asking and sends what it kept. The server still takes no change naming the
// epoch before: the device first sends again what the primary answered as
// taken and may not have passed on (LacksSince), each change taken once by its
// receipt, so that what was made on top of it finds it there.
//
// A standby that took over with more than that missing — its place out of reach
// for long while the primary went on, or a primary that didn't say — says
// nothing of it, and the device asks its person, as after a restore.

// dataGoesOnHeader tells a request naming one of those epochs so: the moment
// from which this data may lack changes the primary took, in milliseconds, 0
// for none.
const dataGoesOnHeader = "X-Leafen-Data-Goes-On"

const (
	dataGoesOnStoreKey = "leafenDataGoesOn"
	// dataGoesOnWithin is how long a primary may have been silent as its standby
	// took over: a device keeps what was answered in its last minutes to send
	// it again (web/src/lib/answeredLately.ts).
	dataGoesOnWithin = 5 * time.Minute
	// dataGoesOnMost is how many takeovers a device may have been away for.
	dataGoesOnMost = 16
)

// dataHistory is an epoch the data goes on from, and dataGoesOnHeader's moment
// for a device whose copies are from it.
type dataHistory struct {
	Epoch      string `json:"epoch"`
	LacksSince int64  `json:"lacksSince,omitzero"`
}

// dataGoesOn is the epochs the data goes on from, the latest first.
type dataGoesOn struct {
	From []dataHistory `json:"from"`
	// LacksSince is the takeover's own moment, which each epoch then carries.
	LacksSince int64 `json:"lacksSince,omitzero"`
}

func (goesOn *dataGoesOn) of(epoch string) (dataHistory, bool) {
	if goesOn != nil {
		for _, history := range goesOn.From {
			if history.Epoch == epoch {
				return history, true
			}
		}
	}
	return dataHistory{}, false
}

// from is what is kept of it once the data that came, in the epoch current,
// takes its own. A device from before an earlier takeover lacks from that one on.
func (goesOn *dataGoesOn) from(current string) *dataGoesOn {
	if goesOn == nil {
		return nil
	}
	kept := &dataGoesOn{From: []dataHistory{{Epoch: current, LacksSince: goesOn.LacksSince}}}
	for _, history := range goesOn.From {
		if _, known := kept.of(history.Epoch); known || len(history.Epoch) != len(current) || len(kept.From) == dataGoesOnMost {
			continue
		}
		if history.LacksSince == 0 || goesOn.LacksSince != 0 && goesOn.LacksSince < history.LacksSince {
			history.LacksSince = goesOn.LacksSince
		}
		kept.From = append(kept.From, history)
	}
	return kept
}

// goesOnFrom is how the data this standby takes over goes on from the
// primary's: whole, where the primary handed over (ready), else since the last
// change that came, as long as the primary said that none waited and hadn't
// been silent (still) for long.
func (session *standbySession) goesOnFrom(ready replicaHandoverReady, asOf []replicaReach, still time.Duration) *dataGoesOn {
	goesOn := &dataGoesOn{From: session.primary.Histories}
	if ready.TXID != 0 {
		return goesOn
	}
	if _, behind := session.primary.Behind[dataDatabaseFile]; !session.primary.Tells || behind || still > dataGoesOnWithin {
		return nil
	}
	// One the replica doesn't say the moment of lacks from the start.
	goesOn.LacksSince = 1
	if at := slices.IndexFunc(asOf, func(reach replicaReach) bool { return reach.name == dataDatabaseFile }); at >= 0 && !asOf[at].at.IsZero() {
		goesOn.LacksSince = asOf[at].at.UnixMilli()
	}
	return goesOn
}

// loadDataGoesOn keeps it at hand for the requests.
func loadDataGoesOn(app core.App, epoch string) {
	kept := dataMoment{}
	// dropped read: data with no note, or one that doesn't read, goes on from none
	if readDataMomentOf(app.DataDir(), epoch, &kept) && kept.GoesOn != nil && len(kept.GoesOn.From) > 0 {
		app.Store().Set(dataGoesOnStoreKey, kept.GoesOn)
		return
	}
	app.Store().Remove(dataGoesOnStoreKey)
}

func currentDataGoesOn(app core.App) *dataGoesOn {
	goesOn, _ := app.Store().Get(dataGoesOnStoreKey).(*dataGoesOn)
	return goesOn
}

// dataHistories is the epoch the data is in and those it goes on from, as a
// primary names them to its standby.
func dataHistories(app core.App) []dataHistory {
	current := currentDataEpoch(app)
	if current == "" {
		return nil
	}
	histories := []dataHistory{{Epoch: current}}
	if goesOn := currentDataGoesOn(app); goesOn != nil {
		histories = append(histories, goesOn.From...)
	}
	return histories
}

// nameDataEpoch has the answer to a request naming another epoch name the
// server's, and say whether its data goes on from that one.
func nameDataEpoch(event *core.RequestEvent, current, named string) {
	header := event.Response.Header()
	header.Set(dataEpochHeader, current)
	if history, goesOn := currentDataGoesOn(event.App).of(named); goesOn {
		header.Set(dataGoesOnHeader, strconv.FormatInt(history.LacksSince, 10))
	}
}
