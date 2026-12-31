package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Leafen file that this server wrote comes back as it left, what runs by
// itself and what sends outside still on; one from anywhere else comes in with
// them shut (pages_bring_in_gate.go). Whose it is can't be told by what the
// file says — its server's name and its workspace's ID are anyone's to write —
// so this server seals what it writes, by a key no file holds, and knows its
// own by the seal. A file from before seals, and one a restored server without
// its old key wrote, has none it knows: it comes in shut.
//
// The seal says which server wrote the file, not who had it written.

const archiveSealPurpose = "leafen-archive-made-here-v1"

// archiveSeal is made of an archive this server wrote, over what its
// descriptor gives of every byte in it, by a key no file holds: the three
// streams' SHA-256, which whoever reads the archive counts again of the bytes
// themselves.
func archiveSeal(app core.App, descriptor workspaceExportArchiveDescriptor) (string, error) {
	secret, err := administratorSettingsSecret(app)
	if err != nil {
		return "", err
	}
	keyed := hmac.New(sha256.New, []byte(secret))
	_, _ = keyed.Write([]byte(archiveSealPurpose))
	seal := hmac.New(sha256.New, keyed.Sum(nil))
	_, _ = seal.Write([]byte(strconv.Itoa(descriptor.FormatVersion) + "\n" + descriptor.GeneratedAt + "\n" +
		descriptor.Streams["entities"].SHA256 + "\n" + descriptor.Streams["fileIndex"].SHA256 + "\n" +
		descriptor.Streams["fileData"].SHA256))
	return base64.RawURLEncoding.EncodeToString(seal.Sum(nil)), nil
}

// sealArchive gives an archive written whole its seal. A server that can't
// read its key writes the file without one: it comes back as another server's
// would, and is no less a copy of what is in it.
func sealArchive(app core.App, descriptor *workspaceExportArchiveDescriptor) {
	seal, err := archiveSeal(app, *descriptor)
	if err != nil {
		app.Logger().Warn("workspace archive written without this server's mark", "error", err)
		return
	}
	descriptor.MadeHere = seal
}

// archiveMadeHere says whether this server wrote an archive. Where its key
// can't be read it can't be told, and the archive is taken for another's.
func archiveMadeHere(app core.App, descriptor workspaceExportArchiveDescriptor) bool {
	if descriptor.MadeHere == "" {
		return false
	}
	seal, err := archiveSeal(app, descriptor)
	if err != nil {
		app.Logger().Warn("this server's mark on a workspace archive couldn't be read", "error", err)
		return false
	}
	return hmac.Equal([]byte(seal), []byte(descriptor.MadeHere))
}
