package app

import (
	"crypto/subtle"
	"regexp"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// The proofs that a person showed again it is them (reauth.go), kept in
// memory until they are taken or their five minutes end: one for each sign-in
// and action, a newer one in place of the one before. A server that starts
// again holds none, and its people are asked once more.

const (
	reauthProofLifetime  = 5 * time.Minute
	reauthProofPrefix    = "lrp_"
	reauthProofLength    = 40
	reauthProofsStoreKey = "leafen.reauthProofs"
	// reauthProofsOfSignIn is how many actions one sign-in may hold proofs
	// for at once; the one that ends first gives way to the next.
	reauthProofsOfSignIn = 16
)

// reauthNow is the time proofs are made and taken at.
var reauthNow = time.Now

// reauthActionPattern is the form of an action's name (account.Checks.TakeReauth).
var reauthActionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:_/-]{0,159}$`)

// reauthProofFor is what a proof is for: one action from one sign-in.
type reauthProofFor struct{ sessionID, action string }

type reauthProof struct {
	userID, hash string
	ends         time.Time
}

type reauthProofs struct {
	mu   sync.Mutex
	kept map[reauthProofFor]reauthProof
	// spent are the passkey prompts already answered, by their ticket, until
	// they would have ended: each answer proves it once.
	spent map[string]time.Time
}

func reauthProofsOf(app core.App) *reauthProofs {
	return app.Store().GetOrSet(reauthProofsStoreKey, func() any {
		return &reauthProofs{kept: map[reauthProofFor]reauthProof{}, spent: map[string]time.Time{}}
	}).(*reauthProofs)
}

// sweep lets go of what ended; the lock is held.
func (proofs *reauthProofs) sweep(now time.Time) {
	for key, proof := range proofs.kept {
		if !now.Before(proof.ends) {
			delete(proofs.kept, key)
		}
	}
	for ticket, ends := range proofs.spent {
		if !now.Before(ends) {
			delete(proofs.spent, ticket)
		}
	}
}

// give makes the proof of a person for an action from their sign-in.
func (proofs *reauthProofs) give(userID string, key reauthProofFor, now time.Time) (string, time.Time) {
	value, ends := reauthProofPrefix+security.RandomString(reauthProofLength), now.Add(reauthProofLifetime)
	proofs.mu.Lock()
	defer proofs.mu.Unlock()
	proofs.sweep(now)
	held, first := 0, reauthProofFor{}
	for other, proof := range proofs.kept {
		if other.sessionID != key.sessionID || other == key {
			continue
		}
		if held++; first.sessionID == "" || proof.ends.Before(proofs.kept[first].ends) {
			first = other
		}
	}
	if held >= reauthProofsOfSignIn {
		delete(proofs.kept, first)
	}
	proofs.kept[key] = reauthProof{userID: userID, hash: hashAuthMFAValue(value), ends: ends}
	return value, ends
}

// take says whether value is the proof of this person for this action from
// this sign-in, still good, and lets it go: it is good once.
func (proofs *reauthProofs) take(userID string, key reauthProofFor, value string, now time.Time) bool {
	proofs.mu.Lock()
	defer proofs.mu.Unlock()
	proof, found := proofs.kept[key]
	if !found || value == "" || proof.userID != userID || !now.Before(proof.ends) ||
		subtle.ConstantTimeCompare([]byte(proof.hash), []byte(hashAuthMFAValue(value))) != 1 {
		return false
	}
	delete(proofs.kept, key)
	return true
}

// spend notes a passkey prompt answered, false where it was before.
func (proofs *reauthProofs) spend(ticket string, ends, now time.Time) bool {
	proofs.mu.Lock()
	defer proofs.mu.Unlock()
	proofs.sweep(now)
	if _, answered := proofs.spent[ticket]; answered {
		return false
	}
	proofs.spent[ticket] = ends
	return true
}
