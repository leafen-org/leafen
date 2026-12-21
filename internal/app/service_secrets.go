package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/datafiles"
)

// A service that keeps secrets in a file of its own seals them with the key
// the documents' are (administrator_settings_crypto.go): through its checks
// as it answers requests (account.Checks.Seal), or here as its file opens,
// before there are any.

// sealingServer is the server whose files open, set before the first does.
var sealingServer atomic.Pointer[core.App]

// SealForService seals a secret a service keeps in its own file.
func SealForService(value string) (string, error) {
	return withServerKey(func(app core.App) (string, error) {
		return encryptAdministratorSetting(app, cipherServiceSecret, value)
	})
}

// UnsealForService opens one.
func UnsealForService(sealed string) (string, error) {
	return withServerKey(func(app core.App) (string, error) { return decryptAdministratorSetting(app, sealed) })
}

// RoomForService says whether the data folder's disk can spare a service so
// many bytes for a while and still keep the floor it keeps for the databases
// (data_disk_floor.go); where the disk can't be read, it can't.
func RoomForService(bytes int64) bool {
	app := sealingServer.Load()
	if app == nil || bytes < 0 {
		return false
	}
	reading, known := new(dataDiskWatch).read(*app)
	return known && reading.free >= reading.floor+uint64(bytes)
}

// withServerKey says, of what failed, which key it was and what brings it
// back: the administrator reads it in the server's log.
func withServerKey(use func(app core.App) (string, error)) (string, error) {
	app := sealingServer.Load()
	if app == nil {
		return "", errors.New("the server's data folder isn't open yet")
	}
	value, err := use(*app)
	if errors.Is(err, errSecretForgotten) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("the key %s is missing, can't be read, or isn't the one this was encrypted with; put back the one the server's data or backup had and start the server again: %w",
			filepath.Join((*app).DataDir(), administratorSecretDirectory, administratorSecretFilename), err)
	}
	return value, nil
}

// requireNoServiceSecret refuses a new key while a service's file holds a
// secret only the lost one opens.
func requireNoServiceSecret(app core.App) error {
	for _, file := range datafiles.Services() {
		holds, err := datafiles.HoldsSealed(context.Background(), app.DataDir(), file)
		if err != nil {
			return fmt.Errorf("looking for %s's encrypted secrets: %w", file.Service, err)
		}
		if holds {
			return errors.New(errorCodeAdministratorSecretFailed)
		}
	}
	return nil
}
