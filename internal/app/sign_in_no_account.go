package app

import (
	"hash/maphash"
	"strconv"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A password tried at an address no account has is refused as a wrong one
// is, and takes as long: it is checked against a password no one has, and
// counted by the address as an account's are (person_check_count.go), so the
// sixth try in a row waits there too. Otherwise the time, or the wait that
// never came, told which addresses have an account.
//
// The addresses are the sender's to make up, so what they count is kept in
// memory in noAccountSlots places at most, each address having one of them by
// a hash made anew at every start. Two that share a place share a count,
// which keeps no one out: neither has an account. An account's own tries are
// never counted here, nor read from here once an address gets one. A place is
// let go after the quiet quarter hour that starts an account's count over.

const (
	noAccountSlots          = 1 << 16
	noAccountCheckNamespace = "person-check-no-account"
	noAccountCountsStoreKey = "leafen.noAccountCounts"
)

type noAccountCounts struct {
	seed  maphash.Seed
	mu    sync.Mutex
	slots map[uint16]storedPasswordBackoff
	swept time.Time
	// password is one no one has, hashed as an account's is when first asked.
	hashing  sync.Once
	password preparedPassword
}

func noAccountCountsOf(app core.App) *noAccountCounts {
	return app.Store().GetOrSet(noAccountCountsStoreKey, func() any {
		return &noAccountCounts{seed: maphash.MakeSeed(), slots: map[uint16]storedPasswordBackoff{}}
	}).(*noAccountCounts)
}

func (counts *noAccountCounts) slot(address string) uint16 {
	return uint16(maphash.String(counts.seed, address) % noAccountSlots)
}

// left is how long a place waits now.
func (counts *noAccountCounts) left(slot uint16, now time.Time) time.Duration {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	return counts.slots[slot].left(now)
}

// fail counts a wrong password at a place, and lets go of the quiet ones
// once a quarter hour.
func (counts *noAccountCounts) fail(slot uint16, now time.Time) {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	if now.Sub(counts.swept) >= passwordBackoffWindow {
		for kept, stored := range counts.slots {
			if stored.quiet(now) {
				delete(counts.slots, kept)
			}
		}
		counts.swept = now
	}
	counts.slots[slot] = counts.slots[slot].failed(now)
}

// countedNoAccountCheck is countedCheck for an address no account has: one
// of its tries at a time, none while it waits, and each counted. check goes
// on to the sign-in, which finds an account made meanwhile.
func countedNoAccountCheck(app core.App, address string, check func() error) error {
	counts := noAccountCountsOf(app)
	slot := counts.slot(address)
	defer acquireProductOperationLock(noAccountCheckNamespace, strconv.Itoa(int(slot)))()
	if left := counts.left(slot, time.Now()); left > 0 {
		return personCheckWait{left: left}
	}
	err := check()
	if personCheckWrong(err) {
		counts.fail(slot, time.Now())
	}
	return err
}

// checkNoAccountPassword takes the time checking an account's password takes.
func checkNoAccountPassword(app core.App, plain string) {
	counts := noAccountCountsOf(app)
	counts.hashing.Do(func() { counts.password = preparePassword(app, "users", security.RandomString(48)) })
	if password, ok := counts.password.value.(*core.PasswordFieldValue); ok {
		password.Validate(plain)
	}
}
