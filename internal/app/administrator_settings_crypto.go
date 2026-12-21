package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/datafiles"
)

// errSecretForgotten is a secret let go of as the server started anew
// without its lost settings key: it is given again, never opened.
var errSecretForgotten = errors.New("this secret was let go of when the server started over without its lost settings key: give it again")

const (
	administratorSecretDirectory     = ".secrets"
	administratorSecretFilename      = "administrator-settings.key"
	administratorSecretRecoveryFile  = "administrator-settings.key.v0-recovery"
	administratorSecretFormatVersion = 1
)

var administratorSettingsSecretMutex sync.Mutex

type administratorSecretEnvelope struct {
	Version int    `json:"version"`
	Key     string `json:"key"`
}

func administratorSettingsSecret(app core.App) (string, error) {
	directory := filepath.Join(app.DataDir(), administratorSecretDirectory)
	path := filepath.Join(directory, administratorSecretFilename)
	return loadOrCreateVersionedSecretFile(versionedSecretFileConfig{
		Directory:        directory,
		Filename:         administratorSecretFilename,
		RecoveryFilename: administratorSecretRecoveryFile,
		FormatVersion:    administratorSecretFormatVersion,
		Mutex:            &administratorSettingsSecretMutex,
		Failure: func() error {
			return errors.New(errorCodeAdministratorSecretFailed)
		},
		BeforeCreate: func() error {
			return requireNoAdministratorSecretCiphertext(app)
		},
		RecoverInvalidCurrent: func() error {
			return recoverUnpublishedAdministratorSecret(app, directory, path)
		},
	})
}

func parseAdministratorSettingsSecret(source []byte) (string, bool, error) {
	return parseVersionedSecretFile(source, administratorSecretFileFormat())
}

func upgradeLegacyAdministratorSettingsSecret(
	directory, path, pendingPath, recoveryPath string,
	legacySource []byte,
	key string,
) (string, error) {
	config := administratorSecretFileFormat()
	config.Directory = directory
	return upgradeLegacyVersionedSecretFile(
		config, path, pendingPath, recoveryPath, legacySource, key,
	)
}

func administratorSecretFileFormat() versionedSecretFileConfig {
	return versionedSecretFileConfig{
		FormatVersion: administratorSecretFormatVersion,
		Failure: func() error {
			return errors.New(errorCodeAdministratorSecretFailed)
		},
	}
}

func recoverUnpublishedAdministratorSecret(app core.App, directory, path string) error {
	if err := requireNoAdministratorSecretCiphertext(app); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return syncDirectory(directory)
}

func encryptAdministratorSetting(app core.App, purpose administratorCipherPurpose, value string) (string, error) {
	ciphers, err := encryptAdministratorSettings(app, purpose, []string{value})
	if err != nil {
		return "", err
	}
	return ciphers[0], nil
}

func encryptAdministratorSettings(app core.App, purpose administratorCipherPurpose, values []string) ([]string, error) {
	if _, registered := administratorCipherStorage[purpose]; !registered {
		return nil, errors.New(errorCodeAdministratorSecretFailed)
	}
	if len(values) == 0 {
		return nil, nil
	}
	key, err := administratorSettingsSecret(app)
	if err != nil {
		return nil, err
	}
	ciphers := make([]string, len(values))
	for index, value := range values {
		cipher, err := security.Encrypt([]byte(value), key)
		if err != nil {
			return nil, err
		}
		ciphers[index] = cipher
	}
	return ciphers, nil
}

func decryptAdministratorSetting(app core.App, cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	// No key opens a secret let go of with one lost for good
	// (settings_key_forget.go): whatever needs it has it given again.
	if strings.HasPrefix(cipher, datafiles.Forgotten) {
		return "", errSecretForgotten
	}
	key, err := administratorSettingsSecret(app)
	if err != nil {
		return "", err
	}
	plain, err := security.Decrypt(cipher, key)
	return string(plain), err
}
