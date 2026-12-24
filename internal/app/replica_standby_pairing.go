package app

import (
	"errors"
	"path/filepath"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Which standby a replica's place has now. Each joining is a pairing of its
// own, named by an ID made as it joins: the place names the one there is
// (standbyPairedName), and a primary letting its standby go names that one
// (standbyDismissName) and leaves the place naming none. A standby goes on
// only as the pairing named. One that was off meanwhile stops as it comes
// back, whoever was paired and let go after it, and the same server joined
// again goes on, whatever was said of it before. A server letting a standby go
// named the server alone once, so one let go never was a standby again: it
// joined, and stopped a moment later.
//
// A standby of an earlier version reads only the note that names the one let
// go, and a primary of one writes only that, without a pairing's ID; joining
// takes such a note of this server away. One that joined with an earlier
// version isn't named at the place, where an older pairing may be: what it goes
// by as it starts is its own beat there, which letting a standby go takes away
// and the next standby writes over (startingPairing). It is given an ID then.

const (
	standbyPairedName  = "standby-paired.json"
	standbyDismissName = "standby-dismissed.json"
	// standbyFollowedName, in the folder a standby follows into, is what was
	// followed there (standbyFollowed).
	standbyFollowedName = "followed.json"
)

// standbyPairing is one joining: the standby's mark, and the joining's ID, ""
// for one from before joinings had one. Earlier versions read it as names and
// strings alone.
type standbyPairing struct {
	Holder  string `json:"holder"`
	Pairing string `json:"pairing,omitempty"`
}

// beats is whether a beat is this pairing's; one without an ID may be a later
// joining's of the same server, and is none's.
func (pairing standbyPairing) beats(standby *replicaStandbyBeat) bool {
	return pairing.Pairing != "" && standby.Pairing == pairing.Pairing && standby.Holder == pairing.Holder
}

// standbyJoinTurn is had by a joining as it is written down: two at once would
// leave the place naming one and this server's mark the other.
var standbyJoinTurn sync.Mutex

// pairStandby has the place name a joining standby its one. One that was there
// stops as it reads it: of an earlier version, by the note of having been let
// go.
func pairStandby(store scheduledBackupStore, joining standbyPairing) error {
	letGo, there := standbyPairing{}, replicaStandbyBeat{}
	if present, err := readReplicaJSON(store, standbyDismissName, &letGo); err != nil {
		return err
	} else if present && letGo.Holder == joining.Holder {
		if err := store404(store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), standbyDismissName))); err != nil {
			return err
		}
	}
	if present, err := readReplicaJSON(store, replicaStandbyName, &there); err != nil {
		return err
	} else if present && there.Holder != joining.Holder {
		if err := writeReplicaJSON(store, standbyDismissName, standbyPairing{Holder: there.Holder, Pairing: there.Pairing}); err != nil {
			return err
		}
	}
	if err := forgetHandover(store); err != nil {
		return err
	}
	return writeReplicaJSON(store, standbyPairedName, joining)
}

// letStandbyGo has the place name no standby, and the one there was as let go;
// it answers which that was. Only the replica's owner may: one whose standby
// took over meanwhile finds itself moved. An error leaves the standby paired,
// as it wasn't told: it may take over, and its primary goes on reckoning with
// that.
func letStandbyGo(store scheduledBackupStore, primary string) (standbyPairing, error) {
	if err := ownsReplica(store, primary); err != nil {
		return standbyPairing{}, err
	}
	letGo, there := standbyPairing{}, replicaStandbyBeat{}
	present, err := readReplicaJSON(store, replicaStandbyName, &there)
	if err != nil {
		return letGo, err
	}
	// A beat this server wrote itself, from when it was the standby, isn't its
	// standby's.
	if present && there.Holder != primary {
		letGo = standbyPairing{Holder: there.Holder, Pairing: there.Pairing}
	} else if _, err := readReplicaJSON(store, standbyPairedName, &letGo); err != nil {
		// One that joined and hasn't beaten yet.
		return letGo, err
	}
	if letGo.Holder == "" {
		// There is none.
		return letGo, nil
	}
	if err := writeReplicaJSON(store, standbyDismissName, letGo); err != nil {
		return letGo, err
	}
	if err := writeReplicaJSON(store, standbyPairedName, standbyPairing{}); err != nil {
		return letGo, err
	}
	for _, name := range []string{replicaStandbyName, replicaLeaseName} {
		_ = store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), name))
	}
	_ = forgetHandover(store)
	return letGo, ownsReplica(store, primary)
}

// ownsReplica answers errReplicaMoved where another server owns the place's
// replica, and errReplicaMissing where none does.
func ownsReplica(store scheduledBackupStore, holder string) error {
	owner, err := readReplicaOwner(store)
	switch {
	case err != nil:
		return err
	case owner == nil:
		return errReplicaMissing
	case owner.Holder != holder:
		return errReplicaMoved{origin: owner.Origin}
	}
	return nil
}

// forgetHandover takes away a standby's asking for a handover and its answer:
// left behind, it would be the next pairing's.
func forgetHandover(store scheduledBackupStore) error {
	var err error
	for _, name := range []string{replicaHandoverName, replicaHandoverReadyName} {
		err = errors.Join(err, store404(store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), name))))
	}
	return err
}

// standbyTold is what a place says of its standbys: the pairing there is, and
// the one let go last.
type standbyTold struct {
	paired, letGo standbyPairing
	// pairs and lets are whether it says either at all.
	pairs, lets bool
}

func readStandbyTold(store scheduledBackupStore) (told standbyTold, err error) {
	if told.pairs, err = readReplicaJSON(store, standbyPairedName, &told.paired); err != nil {
		return told, err
	}
	told.lets, err = readReplicaJSON(store, standbyDismissName, &told.letGo)
	return told, err
}

// ends is whether it says that pairing is over. One without an ID was never
// named as the one there is.
func (told standbyTold) ends(pairing standbyPairing) bool {
	if pairing.Pairing != "" && told.pairs && told.paired != pairing {
		return true
	}
	return told.lets && told.letGo.Holder == pairing.Holder && (told.letGo.Pairing == "" || told.letGo.Pairing == pairing.Pairing)
}

// standbyGone answers errStandbyDismissed where pairing isn't the place's
// standby any more.
func standbyGone(store scheduledBackupStore, pairing standbyPairing) error {
	told, err := readStandbyTold(store)
	if err != nil || !told.ends(pairing) {
		return err
	}
	return dismissedUnlessOwner(store, pairing)
}

// dismissedUnlessOwner is errStandbyDismissed, unless the standby owns the
// replica: it took over already, whatever its primary wrote since.
func dismissedUnlessOwner(store scheduledBackupStore, pairing standbyPairing) error {
	owner, err := readReplicaOwner(store)
	if err != nil {
		return err
	}
	if owner != nil && owner.Holder == pairing.Holder {
		return nil
	}
	return errStandbyDismissed
}

// startingPairing is the pairing this server goes on as, as it starts to
// follow the place's replica, or errStandbyDismissed. One that beat there
// before finds its beat as it left it: another standby's there, or none, says
// that it was replaced or let go while it was off, also by servers of an
// earlier version, which name neither. A place with no beat that knows of no
// pairing either was begun anew. One without an ID that goes on is given one,
// what it followed going on as that.
func (runner *replicationRunner) startingPairing(store scheduledBackupStore, place string, holder replicaHolder) (standbyPairing, error) {
	mine := standbyPairing{Holder: holder.Holder, Pairing: holder.Pairing}
	told, err := readStandbyTold(store)
	if err != nil {
		return mine, err
	}
	over := told.ends(mine)
	if !over && (mine.Pairing == "" || readStandbyFollowed(standbyFolder(runner.app)).beatAs(mine, place)) {
		left := replicaStandbyBeat{}
		present, err := readReplicaJSON(store, replicaStandbyName, &left)
		if err != nil {
			return mine, err
		}
		if over = told.pairs || told.lets; present {
			over = left.Holder != mine.Holder || left.Pairing != mine.Pairing
		}
	}
	if over {
		return mine, dismissedUnlessOwner(store, mine)
	}
	if mine.Pairing != "" {
		return mine, nil
	}
	named := mine
	if named.Pairing, err = randomHex(16); err != nil {
		return mine, err
	}
	followed := standbyFollowed{Pairing: named.Pairing, Place: place, Beaten: true}
	if err := errors.Join(writeRestoreFile(standbyFolder(runner.app), standbyFollowedName, followed), pairStandby(store, named)); err != nil {
		return mine, err
	}
	_, err = updateReplicaHolder(runner.app.DataDir(), func(holder *replicaHolder) error {
		holder.Pairing = named.Pairing
		return nil
	})
	return named, err
}

// standbyBeatLookEvery is how often a following standby reads whose beat the
// place holds as its standby's.
const standbyBeatLookEvery = 10 * time.Second

// replacedByEarlier answers errStandbyDismissed where another server beats
// at the place as its standby naming no pairing: one of an earlier version
// that joined in this one's place, which writes no note of it, so this one
// would only have found it as it started again (startingPairing), following
// on meanwhile beside it (2026-12-16). One the place names as let go is none:
// it may beat once more before it reads that.
func (session *standbySession) replacedByEarlier(now time.Time) error {
	if now.Sub(session.lastBeatLook) < standbyBeatLookEvery {
		return nil
	}
	session.lastBeatLook = now
	there := replicaStandbyBeat{}
	present, err := readReplicaJSON(session.store, replicaStandbyName, &there)
	if err != nil || !present || there.Holder == session.holder || there.Pairing != "" {
		return err
	}
	told, err := readStandbyTold(session.store)
	if err != nil || (told.lets && told.letGo.Holder == there.Holder) {
		return err
	}
	return dismissedUnlessOwner(session.store, session.pairing)
}

// stillPaired is standbyGone for a takeover under way. What was asked of the
// primary goes with it.
func (session *standbySession) stillPaired() error {
	err := standbyGone(session.store, session.pairing)
	if errors.Is(err, errStandbyDismissed) {
		_ = forgetHandover(session.store)
	}
	return err
}

// joinedAnew is whether this server joined again since the session began: it
// then follows from the start, what it was asked before forgotten.
func (session *standbySession) joinedAnew(stored storedScheduledBackup) bool {
	if replicaPlace(stored) != session.place {
		return true
	}
	holder, err := loadReplicaHolder(session.runner.app.DataDir())
	// dropped read: unread, the session goes on as it is, and the next turn looks again
	return err == nil && holder.Pairing != session.pairing.Pairing
}

// stopBeingStandby ends this server's following for its primary having let it
// go, unless it joined anew meanwhile.
func (runner *replicationRunner) stopBeingStandby(stored storedScheduledBackup) {
	runner.app.Logger().Warn("standby: its primary let this server go, or another joined in its place; it follows no more")
	if err := runner.keepDismissedCopy(stored); err != nil {
		runner.app.Logger().Warn("standby: couldn't tell whether what it followed is newer than the replica", "error", err)
	}
	if _, err := runner.app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[standby_enabled]] = 0,
		[[revision]] = [[revision]] + 1 WHERE [[id]] = 'default' AND [[revision]] = {:revision}`).
		Bind(dbx.Params{"revision": stored.Revision}).Execute(); err != nil {
		runner.app.Logger().Warn("standby: couldn't keep that it was let go; it is tried again in a moment", "error", err)
	}
	forgetStandbyFollowing()
	runner.setStandby(standbyStatus{})
}

// standbyFollowed is the pairing, and its place, whose replica was followed.
type standbyFollowed struct {
	Pairing string `json:"pairing"`
	Place   string `json:"place"`
	// Beaten is that it beat there.
	Beaten bool `json:"beaten,omitempty"`
}

func readStandbyFollowed(folder string) standbyFollowed {
	followed := standbyFollowed{}
	if readRestoreFile(filepath.Join(folder, standbyFollowedName), &followed) != nil {
		return standbyFollowed{}
	}
	return followed
}

func (followed standbyFollowed) by(pairing standbyPairing, place string) bool {
	return followed.Pairing == pairing.Pairing && followed.Place == place
}

func (followed standbyFollowed) beatAs(pairing standbyPairing, place string) bool {
	return followed.Beaten && followed.by(pairing, place)
}

// keepFollowedBy has the folder a standby follows into hold only what this
// pairing followed: what an earlier one did goes first. One that took over
// with an earlier version, and has no ID, goes on with what is there.
func (session *standbySession) keepFollowedBy() error {
	if session.pairing.Pairing == "" || readStandbyFollowed(session.folder).by(session.pairing, session.place) {
		return nil
	}
	if err := dropStandbyFolder(session.runner.app); err != nil {
		return err
	}
	return writeRestoreFile(session.folder, standbyFollowedName, standbyFollowed{Pairing: session.pairing.Pairing, Place: session.place})
}

// noteBeaten keeps that this pairing beat at its place; not kept, the next beat
// tries again.
func (session *standbySession) noteBeaten() {
	if session.beaten || session.pairing.Pairing == "" {
		return
	}
	session.beaten = readStandbyFollowed(session.folder).beatAs(session.pairing, session.place) ||
		writeRestoreFile(session.folder, standbyFollowedName, standbyFollowed{Pairing: session.pairing.Pairing, Place: session.place, Beaten: true}) == nil
}
