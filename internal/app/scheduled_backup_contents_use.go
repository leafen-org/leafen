package app

import "sync"

// scheduledBackupContents keeps this server's pruning of the contents and
// the replica's adding to them from crossing: a content the replica puts in
// the place, or finds there, stays until its list names it, however long the
// rest of what it sends takes. Neither waits for the other: the replica goes
// on sending while a pruning goes through the place, and a pruning doesn't
// wait for a long file on its way.
var scheduledBackupContents = backupContentsUse{adding: map[string]int{}, named: map[string]bool{}}

type backupContentsUse struct {
	// prunes keeps this server's prunings one at a time.
	prunes sync.Mutex
	mu     sync.Mutex
	// adding counts, for each content by its name in the place, who adds it
	// now; named are those the replica's list took in since the pruning under
	// way read that list.
	adding  map[string]int
	named   map[string]bool
	pruning bool
	// kept are those of the files the replica lost (replica_files_lost.go).
	kept map[string]bool
}

// keep keeps contents from being pruned until others are kept instead.
func (use *backupContentsUse) keep(names map[string]bool) {
	use.mu.Lock()
	defer use.mu.Unlock()
	use.kept = names
}

// add keeps a content from being pruned, before it is looked for or copied.
func (use *backupContentsUse) add(name string) {
	use.mu.Lock()
	defer use.mu.Unlock()
	use.adding[name]++
}

// done lets a content go to the pruning's own judgment once the replica's
// list names it, or once it was given up.
func (use *backupContentsUse) done(name string, listed bool) {
	use.mu.Lock()
	defer use.mu.Unlock()
	if use.adding[name]--; use.adding[name] <= 0 {
		delete(use.adding, name)
	}
	if listed && use.pruning {
		use.named[name] = true
	}
}

// prune runs a pruning, which reads the replica's list in it and removes
// each content through the remove it is given.
func (use *backupContentsUse) prune(run func(remove func(name string, remove func() error) error) error) error {
	use.prunes.Lock()
	defer use.prunes.Unlock()
	use.setPruning(true)
	defer use.setPruning(false)
	return run(func(name string, remove func() error) error {
		use.mu.Lock()
		defer use.mu.Unlock()
		if use.adding[name] > 0 || use.named[name] || use.kept[name] {
			return nil
		}
		return remove()
	})
}

func (use *backupContentsUse) setPruning(pruning bool) {
	use.mu.Lock()
	defer use.mu.Unlock()
	use.pruning = pruning
	clear(use.named)
}
