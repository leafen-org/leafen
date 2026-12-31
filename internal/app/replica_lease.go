package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"sync"
	"time"
)

// The pair's beats at the replica's place: a primary
// with a standby raises the beat in "replica/lease.json" every few seconds,
// and the standby raises its own in "replica/standby.json". Neither compares
// clocks with the other: each watches the other's beat change by its own.
// A standby that sees the primary's beat stand still long enough takes the
// replica over; a primary that can't raise its beat for a shorter while stops
// taking changes first, so even two servers that can't see each other never
// both write. A primary without a standby raises its beat too, less often,
// so a restore from the replica elsewhere can tell the server that writes it
// still runs (replica_restore_watch.go). Each beat also says what is new, so
// neither asks the place for the rest (replica_quiet.go).

const (
	replicaLeaseName   = "lease.json"
	replicaStandbyName = "standby.json"
	// The primary raises its beat this often, and pauses once it couldn't
	// for this long; the standby takes over once the beat stood still for
	// longer than that, by its own clock.
	replicaBeatEvery = 2 * time.Second
	// A primary without a standby raises its beat this often: each beat is
	// one write to the place, which some places count.
	replicaAloneBeatEvery = 10 * time.Second
	replicaPauseAfter     = 10 * time.Second
	replicaTakeOverAfter  = 30 * time.Second
	// A standby whose beat stood still this long is shown as gone, and
	// administrators hear.
	replicaStandbyGoneAfter = 5 * time.Minute
	// A standby taking over from a primary that still answers asks first
	// (handover.json); the primary stops taking changes, sends what it has,
	// and says up to which transaction (handover-ready.json), so nothing is
	// lost. The standby waits this long for that answer, and a primary whose
	// asking standby never took over goes on after twice as long.
	replicaHandoverName      = "handover.json"
	replicaHandoverReadyName = "handover-ready.json"
	replicaHandoverWait      = 30 * time.Second
)

// replicaHandover is a standby asking a primary that answers to hand over;
// Nonce is this asking's, which the answer carries back, so an answer left
// from an earlier asking is never taken for this one's (2026-10-18).
type replicaHandover struct {
	Holder string `json:"holder"`
	Nonce  string `json:"nonce,omitempty"`
}

// replicaHandoverReady is the primary's answer: it takes no more changes,
// and the replica holds them all up to this transaction of the documents'
// database and, in Services, up to these of each service's file, by its
// name.
type replicaHandoverReady struct {
	Holder   string            `json:"holder"`
	TXID     uint64            `json:"txid"`
	Services map[string]uint64 `json:"services,omitempty"`
	Nonce    string            `json:"nonce,omitempty"`
}

// replicaLease is the primary's beat. Echo answers a joining standby's
// probe (replica_pair_check.go).
type replicaLease struct {
	Holder  string `json:"holder"`
	Beat    int64  `json:"beat"`
	Version string `json:"version"`
	Origin  string `json:"origin,omitempty"`
	// Reach is the primary's other addresses (replica_pair_reach.go).
	Reach []string `json:"reach,omitempty"`
	Echo  string   `json:"echo,omitempty"`
	// Refused answers a joining mark made with a connection code made again since.
	Refused string `json:"refused,omitempty"`
	// Waiting is the files not in the replica yet: what a standby taking
	// over now goes on without at first (replica_left_behind.go).
	Waiting replicaFilesLeft `json:"waiting,omitzero"`
	// Behind are the databases with a change that has waited for
	// replicaSendingSaid, each with the transaction it is: a standby taking
	// over now would lose it, so it waits (replica_standby_handover.go).
	Behind map[string]uint64 `json:"behind,omitempty"`
	// Tells is that Behind says all there is: a beat without it is of an earlier
	// version, which has none of what waits (replica_standby_untold.go).
	Tells bool `json:"tells,omitempty"`
	// Histories is the epoch the primary's data is in and those it goes on
	// from, for the server that takes over (data_goes_on.go).
	Histories []dataHistory `json:"histories,omitempty"`
	// Sent is up to which transaction each database is in the replica, Listed
	// the last piece of its file list, and Standby the standby this server
	// reckons with (replica_quiet.go).
	Sent    map[string]uint64 `json:"sent,omitempty"`
	Listed  string            `json:"listed,omitempty"`
	Standby standbyPairing    `json:"standby,omitzero"`
}

// replicaStandbyBeat is the standby's beat and how far it has followed.
type replicaStandbyBeat struct {
	Holder string `json:"holder"`
	// Pairing is the joining it follows by (replica_standby_pairing.go).
	Pairing string `json:"pairing,omitempty"`
	Beat    int64  `json:"beat"`
	Version string `json:"version"`
	Origin  string `json:"origin,omitempty"`
	// Reach is the standby's other addresses, where its primary asks it when
	// its public one is the primary's own (replica_pair_reach.go).
	Reach    []string `json:"reach,omitempty"`
	Followed uint64   `json:"followed"`
	PairedAt int64    `json:"pairedAt"`
	// Asks is that it asks to take over (handover.json), and Tells that a beat
	// without it doesn't: one of an earlier version never says.
	Asks  bool `json:"asks,omitempty"`
	Tells bool `json:"tells,omitempty"`
}

func readReplicaJSON(store scheduledBackupStore, name string, target any) (bool, error) {
	raw, err := scheduledBackupStoreReadAll(store, scheduledBackupStoreJoin(replicaRoot(), name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(raw, target)
}

func writeReplicaJSON(store scheduledBackupStore, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := store.MakeDir(replicaRoot()); err != nil {
		return err
	}
	return store.Replace(scheduledBackupStoreJoin(replicaRoot(), name), raw)
}

// sinceBoth is how long since then by the monotonic clock or the wall
// clock, whichever is longer. A paused virtual machine or a sleeping
// computer stops the first (Linux CLOCK_MONOTONIC, macOS
// mach_absolute_time), so a server waking from either would otherwise think
// hardly any time had passed and take changes while its standby had taken
// over (2026-10-18). A wall clock set forward only pauses the server until
// its next beat.
func sinceBoth(then, now time.Time) time.Duration {
	return max(now.Sub(then), now.Round(0).Sub(then.Round(0)))
}

// beatWatch tells, by this server's own clock, how long another server's
// beat has stood still.
type beatWatch struct {
	mu      sync.Mutex
	holder  string
	beat    int64
	changed time.Time
}

// see notes a beat read now, answering how long it has stood still.
func (watch *beatWatch) see(holder string, beat int64, now time.Time) time.Duration {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	if holder != watch.holder || beat != watch.beat || watch.changed.IsZero() {
		watch.holder, watch.beat, watch.changed = holder, beat, now
	}
	return now.Sub(watch.changed)
}

func (watch *beatWatch) still(now time.Time) time.Duration {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	if watch.changed.IsZero() {
		return 0
	}
	return now.Sub(watch.changed)
}

// primaryLease is a primary's side of the pair, kept by its replication
// runner across sessions: whether a standby is paired, its beat, and the
// primary's own, which starts from the time so it rises across restarts.
type primaryLease struct {
	mu       sync.Mutex
	beat     int64
	lastBeat time.Time
	wroteOK  time.Time
	// wrote is when the beat last went out at all, paired or not.
	wrote   time.Time
	standby *replicaStandbyBeat
	watch   beatWatch
	paused  bool
	// heard is when the standby last answered the primary's own direct
	// check (replica_pair_check.go): a primary that can't reach the place but
	// hears its standby goes on; paused, it waits for its beat.
	heard time.Time
	// letGo is the pairing this server let go last, whose beat written just as
	// it was isn't a standby's any more; letGoAt is when, until that settles
	// (replica_let_go_settle.go), and ownerReadAt when the replica's owner was
	// last read as this server's.
	letGo                standbyPairing
	letGoAt, ownerReadAt time.Time
	letGoPaused          bool
	// reached is the standby's address its last direct check was answered
	// at, asked first next time (replica_pair_reach.go).
	reached string
	// sent is what the last beat said is in the replica, and sentAt when it
	// first said each; probeReadAt is when a joining standby was last looked
	// for, with the connection code of then, and joiningAt when one last joined
	// or a code was made (replica_quiet.go).
	sent                   map[string]uint64
	sentAt                 map[string]time.Time
	joinToken              string
	probeReadAt, joiningAt time.Time
}

// beatIfDue raises the primary's beat when a standby is paired, and reads
// the standby's; owned says the replica was just found still this server's,
// without which no beat counts. It answers whether the primary should pause:
// paired, and unable to raise its beat for too long.
func (lease *primaryLease) beatIfDue(store scheduledBackupStore, holder string, says replicaBeatSays, now time.Time, owned bool) bool {
	lease.mu.Lock()
	due := owned && sinceBoth(lease.lastBeat, now) >= replicaBeatEvery
	lease.mu.Unlock()
	if due || owned && lease.saysAtOnce(says.sent, now) {
		standby := &replicaStandbyBeat{}
		present, err := readReplicaJSON(store, replicaStandbyName, standby)
		// A standby joining marks the place; the beat answers it, paired or
		// not yet, so the standby sees the place carry marks both ways in
		// time.
		probe, probed, probeErr := replicaPairProbe{}, false, error(nil)
		if lease.readsProbe(says.joinToken, now) {
			probed, probeErr = readReplicaJSON(store, replicaPairProbeName, &probe)
		}
		echo, refused := "", ""
		if probeErr == nil && probed && probe.Holder != holder {
			if replicaJoinProofValid(says.joinToken, probe) {
				echo = probe.Nonce
			} else {
				refused = probe.Nonce
			}
		}
		lease.mu.Lock()
		lease.lastBeat = now
		lease.says(says.sent, now)
		if echo != "" || refused != "" {
			lease.joiningAt = now
		}
		if err == nil {
			// A standby beat this server wrote itself, from when it was the
			// standby, isn't a standby's, nor is the last of one let go.
			if present && standby.Holder != holder && !lease.letGo.beats(standby) {
				lease.standby = standby
				lease.watch.see(standby.Holder, standby.Beat, now)
			} else {
				lease.standby = nil
			}
		}
		paired, reckoned := lease.standby != nil, standbyPairing{}
		if paired {
			reckoned = standbyPairing{Holder: lease.standby.Holder, Pairing: lease.standby.Pairing}
		}
		if lease.beat == 0 {
			lease.beat = now.UnixMilli()
		}
		lease.beat++
		beat := lease.beat
		alone := sinceBoth(lease.wrote, now) >= replicaAloneBeatEvery
		lease.mu.Unlock()
		if counts := paired || echo != "" || refused != ""; counts || alone {
			if err := writeReplicaJSON(store, replicaLeaseName, replicaLease{Holder: holder, Beat: beat,
				Version: ReleaseVersion(), Origin: configuredPublicOrigin(), Reach: says.reach, Echo: echo, Refused: refused, Waiting: says.waiting, Behind: says.behind, Tells: true,
				Histories: says.histories, Sent: says.sent, Listed: says.listed, Standby: reckoned}); err == nil {
				lease.mu.Lock()
				lease.wrote = now
				// Only a beat a standby or a joining one reads counts toward
				// the pause: a standby appearing has the whole while from then.
				if counts {
					lease.wroteOK = now
				}
				lease.mu.Unlock()
			}
		}
	}
	return lease.settle(now)
}

// settle answers whether the primary should pause now: paired, unable to
// raise its beat for too long, and not hearing its standby directly either;
// or, having let its standby go a moment ago, unable to read the owner
// (replica_let_go_settle.go).
func (lease *primaryLease) settle(now time.Time) bool {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.standby == nil {
		lease.paused = lease.letGoUnread(now)
		return lease.paused
	}
	if lease.wroteOK.IsZero() {
		lease.wroteOK = now
	}
	lease.paused = lease.cutOff(now)
	return lease.paused
}

// cutOff is a primary that couldn't raise its beat, nor hear its standby,
// for long enough that the standby may take over; one paused so stays till
// its beat goes out again, whatever it hears (replica_pair_check.go). The
// lease's lock is held.
func (lease *primaryLease) cutOff(now time.Time) bool {
	return sinceBoth(lease.wroteOK, now) >= replicaPauseAfter &&
		(lease.paused || lease.heard.IsZero() || sinceBoth(lease.heard, now) >= replicaPauseAfter)
}

// staleNow is, at a request, whether a paired primary is cut off already:
// its runner may not have run since it woke from a pause or a sleep.
func (lease *primaryLease) staleNow(now time.Time) bool {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.standby != nil && !lease.wroteOK.IsZero() && lease.cutOff(now)
}

// hear notes the standby answering the primary's own direct check.
func (lease *primaryLease) hear(now time.Time) {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	lease.heard = now
}

// beatLate is whether the beat hasn't gone out for a while: then the
// primary asks its standby directly.
func (lease *primaryLease) beatLate(now time.Time) bool {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.standby != nil && !lease.wroteOK.IsZero() && sinceBoth(lease.wroteOK, now) >= 2*replicaBeatEvery
}

// pausedWithout says, while no session runs, whether a primary that was
// paired must pause: it can't raise its beat, so a standby may take over.
func (lease *primaryLease) pausedWithout(paired bool, started, now time.Time) bool {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	last := lease.wroteOK
	if last.IsZero() {
		last = started
	}
	heard := lease.heard.IsZero() || sinceBoth(lease.heard, now) >= replicaPauseAfter
	lease.paused = paired && sinceBoth(last, now) >= replicaPauseAfter && (lease.paused || heard)
	return lease.paused
}

// forget lets go of the standby the place was told of (letStandbyGo).
func (lease *primaryLease) forget(letGo standbyPairing) {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	// One paused stays so until it reads the owner (replica_let_go_settle.go).
	lease.standby, lease.letGo, lease.letGoAt, lease.letGoPaused = nil, letGo, time.Now(), lease.paused
}

// pairedNow is whether a standby was seen at the last beat.
func (lease *primaryLease) pairedNow() bool {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.standby != nil
}

// snapshot is what the screen shows of the standby.
func (lease *primaryLease) snapshot(now time.Time) (*replicaStandbyBeat, time.Duration, bool) {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.standby == nil {
		return nil, 0, lease.paused
	}
	copied := *lease.standby
	return &copied, lease.watch.still(now), lease.paused
}
