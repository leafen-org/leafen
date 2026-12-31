package app

import (
	"encoding/json"
	"sync"
)

// A look through a backup place opens each of its backups by the same few key
// records. What a secret opens of them is worked out once for the whole look,
// not for each backup: a password takes 600,000 rounds a record, so a place
// with thirty backups took three seconds to say a password was wrong. And one
// secret is worked out at a time: on a new server's first screen, before
// anyone has signed in, a dozen tried at once held everything else for as long
// as they took.

// openedBackupRecords is what one look's secret opened, by the record.
type openedBackupRecords struct {
	mu   sync.Mutex
	what map[string]openedBackupRecord
}

type openedBackupRecord struct {
	key    *scheduledBackupKey
	master []byte
}

// backupSecretsTried has the secrets of looks worked out one at a time.
var backupSecretsTried sync.Mutex

// forOneLook is the secret for a look through a place.
func (secret scheduledBackupSecret) forOneLook() scheduledBackupSecret {
	if secret.look == nil {
		secret.look = &openedBackupRecords{what: map[string]openedBackupRecord{}}
	}
	return secret
}

// open answers what the look's secret opens of a record, worked out by with
// the first time.
func (look *openedBackupRecords) open(record scheduledBackupKeyRecord, with func() (*scheduledBackupKey, []byte)) (*scheduledBackupKey, []byte) {
	name, err := json.Marshal(record)
	if err != nil {
		return with()
	}
	look.mu.Lock()
	defer look.mu.Unlock()
	one, met := look.what[string(name)]
	if !met {
		backupSecretsTried.Lock()
		one.key, one.master = with()
		backupSecretsTried.Unlock()
		look.what[string(name)] = one
	}
	return one.key, one.master
}
