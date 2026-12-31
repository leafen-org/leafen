package app

import (
	"context"
	"time"
)

// handOverIfAsked answers a standby that asks to take over while this
// server still answers: no more changes, everything sent, and up to which
// transaction the replica holds them, of the documents' database and of
// each service's file. A large change still in the databases' logs may take
// longer than the standby waits: the beat says that it is on its way
// (replica_standby_handover.go), and an asking given up or made again meanwhile
// gets no answer, which would keep this server from taking changes.
func (session *replicationSession) handOverIfAsked(ctx context.Context, now time.Time) error {
	standby, _, _ := session.runner.lease.snapshot(now)
	if session.handingOver.IsZero() && (!standby.asked() || now.Sub(session.askedAt) < replicaBeatEvery) {
		return nil
	}
	session.askedAt = now
	asked := replicaHandover{}
	present, err := readReplicaJSON(session.store, replicaHandoverName, &asked)
	if err != nil {
		return err
	}
	switch {
	case session.handedOver && now.Sub(session.handingOver) <= 2*replicaHandoverWait && (!present || asked.Nonce == session.handoverNonce):
		// Handed over: the standby takes the replica; this server waits for
		// its owner read to say so, taking nothing meanwhile.
		session.handoverPaused.Store(true)
		return nil
	case !present || standby == nil || asked.Holder != standby.Holder:
		session.handingOver, session.handedOver = time.Time{}, false
		session.handoverPaused.Store(false)
		return nil
	}
	if session.handingOver.IsZero() || asked.Nonce != session.handoverNonce {
		session.handingOver, session.handoverNonce, session.handedOver, session.takenAt = now, asked.Nonce, false, time.Time{}
		session.runner.app.Logger().Warn("replica: the standby asks to take over; taking no more changes")
	}
	if now.Sub(session.handingOver) > 2*replicaHandoverWait {
		// The standby that asked never took over: go on, and leave no
		// answer behind for a later asking.
		session.handingOver, session.handedOver = time.Time{}, false
		session.handoverPaused.Store(false)
		_ = session.store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), replicaHandoverName))
		_ = session.store.RemoveAll(scheduledBackupStoreJoin(replicaRoot(), replicaHandoverReadyName))
		return nil
	}
	// Every place that takes changes hears of the pause now, not as this turn ends.
	session.handoverPaused.Store(true)
	session.runner.notePause(session)
	// What was let through a moment before finishes first, and all the server
	// took goes into its databases (takenStored); then the databases' last
	// changes and the files go out at once, and only once every file of then is
	// there is the answer ready, but built-in apps', which the standby puts back
	// itself: until then each turn looks again.
	if now.Before(session.handingOver.Add(time.Second)) || !session.takenStored(ctx, now) {
		return ctx.Err()
	}
	if sent, err := session.sendLastChanges(ctx); err != nil || !sent {
		return err
	}
	if session.files.sending.state(now).handedAt.Before(session.takenAt) {
		session.files.sending.lookSoon()
		return nil
	}
	if session.behind() {
		return nil
	}
	position, err := session.database.Pos()
	if err != nil {
		return err
	}
	services, err := session.servicePositions()
	if err != nil {
		return err
	}
	still := replicaHandover{}
	if present, err := readReplicaJSON(session.store, replicaHandoverName, &still); err != nil || !present || still.Nonce != asked.Nonce {
		return err
	}
	if err := writeReplicaJSON(session.store, replicaHandoverReadyName, replicaHandoverReady{Holder: session.holder, TXID: uint64(position.TXID),
		Services: services, Nonce: asked.Nonce}); err != nil {
		return err
	}
	// The standby has its time to take over from the answer on.
	session.handingOver, session.handedOver = time.Now(), true
	return nil
}

// sendLastChanges has the databases' last changes go, and answers whether they
// have: one that takes longer than they all do goes on by itself, and the turn
// ends, so what this server says of itself meanwhile stays true and the asking
// is read again.
func (session *replicationSession) sendLastChanges(ctx context.Context) (bool, error) {
	going, end := context.WithTimeout(ctx, replicaSendingSaid)
	defer end()
	for _, database := range session.databases() {
		if err := database.Sync(going); going.Err() != nil {
			return false, ctx.Err()
		} else if err != nil {
			return false, err
		}
	}
	for session.behind() {
		if !waited(going, 100*time.Millisecond) {
			return false, ctx.Err()
		}
	}
	return true, nil
}
