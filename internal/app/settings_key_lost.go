package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/datafiles"
)

// Starting the server anew without a settings key lost for good, on the
// server's own command line alone — no screen, API or agent tool does it:
//
//	leafen lost-settings-key                       says what is lost
//	leafen lost-settings-key --confirmation <id>   does it
//
// The server seals the secrets it keeps — outside services' tokens, apps'
// secrets, login settings — with the key in .secrets, and makes no new key
// while any of them needs the lost one, so a key only misplaced is never
// replaced unnoticed. Without --confirmation the command says where it looked
// for the key and how a backup brings it back, then names what only the lost
// key opens — what has to be connected or given again — never a value, and
// the line that goes on. With it, and the server stopped, it keeps a copy of
// the data as it is (a snapshot, as a reset's in its own folder of backups),
// lets go of what the key doesn't open in the documents and in each service
// (settings_key_forget.go, datafiles.Unopened), and makes a new key: pages,
// files, conversations and everything else stay as they are. A key there that
// opens everything, or nothing sealed that needs the lost one, leaves it all
// as it is and says so. A run stopped halfway is taken up again by the same
// line, its note in the copy's folder.

const (
	settingsKeyLostFolder = "settings-key"
	settingsKeyLostNote   = "start-anew.json"
)

func settingsKeyLostRoot(dataDir string) string {
	if absolute, err := filepath.Abs(dataDir); err == nil {
		dataDir = absolute
	}
	return filepath.Join(dataDir, core.LocalBackupsDirName, settingsKeyLostFolder)
}

// settingsKeyLostWork is a run confirmed, as its note keeps it.
type settingsKeyLostWork struct {
	Confirmation string `json:"confirmation"`
	StartedAt    int64  `json:"startedAt"`
	Snapshot     string `json:"snapshot,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
}

func lostSettingsKeyCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var confirmation string
	command := &cobra.Command{
		Use: "lost-settings-key",
		Short: "Start the server over without a settings key lost for good: says what only that key opens, " +
			"then, with --confirmation and the server stopped, keeps a copy, lets go of those and makes a new key",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(command *cobra.Command, _ []string) error {
			return runLostSettingsKey(command.Context(), pb, command, strings.TrimSpace(confirmation))
		},
	}
	command.Flags().StringVar(&confirmation, "confirmation", "", "the id the command gave as it said what is lost, to go on")
	return serverData(command)
}

func runLostSettingsKey(ctx context.Context, pb *pocketbase.PocketBase, command *cobra.Command, confirmation string) error {
	out := command.OutOrStdout()
	if err := holdServerDataLock(pb.DataDir()); err != nil {
		if errors.Is(err, errServerDataInUse) {
			return errors.New("the server is running on this data folder: stop it, then run this again; nothing was changed")
		}
		return err
	}
	if pending, err := waitingStartWork(pb.DataDir()); err != nil {
		return err
	} else if pending != nil {
		return fmt.Errorf("%s waits for the server's next start: %s, then stop it and run this again; nothing was changed",
			pending.named(), serverStartWords())
	}
	if err := settingsKeyServicesCurrent(ctx, pb.DataDir()); err != nil {
		return err
	}
	found, err := probeSettingsKey(pb.DataDir())
	if err != nil {
		return err
	}
	lost, err := settingsKeyUnopened(ctx, pb, found.opens, false)
	if err != nil {
		return err
	}
	work, err := readSettingsKeyLostWork(pb.DataDir())
	if err != nil {
		return err
	}
	if work == nil && len(lost) == 0 {
		said := "Nothing the server keeps needs the lost settings key: the server makes a new one itself as it next needs one. Nothing was changed."
		if found.key != "" {
			said = "The settings key at " + found.path + " opens every secret the server keeps: nothing is lost, and nothing was changed."
		}
		_, err := fmt.Fprintln(out, said)
		return err
	}
	id := settingsKeyConfirmation(found, lost)
	if work != nil {
		id = work.Confirmation
	}
	if confirmation == "" || confirmation != id {
		if confirmation != "" && work == nil {
			fmt.Fprintln(out, "What the key doesn't open is not what that --confirmation was given for: read it again below. Nothing was changed.")
		}
		return sayLostSettingsKey(out, pb, found, lost, work, id)
	}
	if work == nil {
		work = &settingsKeyLostWork{Confirmation: id, StartedAt: time.Now().UnixMilli()}
		if err := writeSettingsKeyLostWork(pb.DataDir(), *work); err != nil {
			return err
		}
	}
	return startAnewWithoutKey(ctx, pb, out, found, work)
}

// startAnewWithoutKey does what a run confirmed: the copy, unless one was
// kept already; the letting go, which finds only what is left of it after a
// stop; and the key.
func startAnewWithoutKey(ctx context.Context, pb *pocketbase.PocketBase, out interface{ Write([]byte) (int, error) },
	found settingsKeyFound, work *settingsKeyLostWork) error {
	root := settingsKeyLostRoot(pb.DataDir())
	if work.Snapshot == "" {
		fmt.Fprintln(out, "Keeping a copy of the data as it is …")
		outcome, err := writeScheduledBackupSnapshotWith(ctx, pb, newFolderBackupStore(root), 1, scheduledBackupSecret{}, time.Now())
		if err != nil {
			return commandStoppedSaid(ctx, fmt.Errorf("the copy of the data couldn't be kept: %w", err), "nothing was let go of")
		}
		work.Snapshot, work.SHA256 = outcome.Snapshot, outcome.ManifestSHA256
		if err := writeSettingsKeyLostWork(pb.DataDir(), *work); err != nil {
			return err
		}
	}
	lost, err := settingsKeyUnopened(ctx, pb, found.opens, true)
	if err != nil {
		return fmt.Errorf("letting go of what the key doesn't open stopped: %w; run the same line again to go on", err)
	}
	if found.key == "" {
		if err := setDamagedSettingsKeyAside(pb.DataDir(), root, found); err != nil {
			return err
		}
		if _, err := administratorSettingsSecret(pb); err != nil {
			return fmt.Errorf("the new settings key couldn't be made: %w; run the same line again to go on", err)
		}
	}
	made, err := probeSettingsKey(pb.DataDir())
	if err != nil || made.key == "" {
		return errors.Join(errors.New("the new settings key can't be read back; run the same line again to go on"), err)
	}
	if left, err := settingsKeyUnopened(ctx, pb, made.opens, false); err != nil || len(left) > 0 {
		return errors.Join(fmt.Errorf("%d secrets are still encrypted with a key the server doesn't have; run the same line again to go on", len(left)), err)
	}
	if err := os.Remove(filepath.Join(root, settingsKeyLostNote)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	snapshot := filepath.Join(root, scheduledBackupRootName, scheduledBackupSnapshotsName, work.Snapshot)
	fmt.Fprintf(out, "Kept a copy of the data as it was, in %s.\n", snapshot)
	fmt.Fprintf(out, "  If the lost key turns up, that copy opens with it: restore it into a new folder — %s — and put the key in that folder's .secrets.\n",
		settingsKeyProgram()+" --dir <new folder> restore --input "+typedDirWord(snapshot)+" --sha256 "+work.SHA256)
	if found.key == "" {
		fmt.Fprintf(out, "Made a new settings key, %s.\n", made.path)
	} else {
		fmt.Fprintf(out, "Kept the settings key at %s, which opens the rest.\n", made.path)
	}
	fmt.Fprintln(out, "Let go of what only the lost key opened; pages, files and conversations are as they were. To connect or give again:")
	sayLostThings(out, lost)
	_, err = fmt.Fprintf(out, "Start the server again: %s.\n", serverStartWords())
	return err
}

// settingsKeyServicesCurrent says whether each service's file that lets go
// of its secrets is at this program's step: one behind is brought up to it
// by a start of the server, which needs no key.
func settingsKeyServicesCurrent(ctx context.Context, dataDir string) error {
	for _, file := range datafiles.Services() {
		if file.Unopened == nil {
			continue
		}
		version, err := datafiles.VersionOf(ctx, file, filepath.Join(dataDir, file.Name))
		if err != nil {
			return fmt.Errorf("%s: %w", file.Name, err)
		}
		if version != 0 && version != file.Newest {
			return fmt.Errorf("%s is at step %d and this program's is %d: %s once with this program and stop it, then run this again; nothing was changed",
				file.Name, version, file.Newest, serverStartWords())
		}
	}
	return nil
}

// settingsKeyUnopened is what the key at hand doesn't open, in the
// documents and in every service's file, let go of with forget.
func settingsKeyUnopened(ctx context.Context, pb *pocketbase.PocketBase, opens func(string) bool, forget bool) ([]datafiles.Lost, error) {
	lost, err := documentsUnopened(pb, opens, forget)
	if err != nil {
		return nil, err
	}
	for _, file := range datafiles.Services() {
		theirs, err := datafiles.LetGoUnopened(ctx, pb.DataDir(), file, opens, forget)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file.Name, err)
		}
		lost = append(lost, theirs...)
	}
	return lost, nil
}

// settingsKeyConfirmation names what a run would let go of: given back, it
// goes on only while that is still so.
func settingsKeyConfirmation(found settingsKeyFound, lost []datafiles.Lost) string {
	lines := []string{found.state}
	for _, one := range lost {
		lines = append(lines, one.What+"\x1f"+one.Of)
	}
	slices.Sort(lines[1:])
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:5])
}

func readSettingsKeyLostWork(dataDir string) (*settingsKeyLostWork, error) {
	work := &settingsKeyLostWork{}
	err := readRestoreFile(filepath.Join(settingsKeyLostRoot(dataDir), settingsKeyLostNote), work)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || work.Confirmation == "" {
		return nil, errors.Join(errors.New("the note of a start-over that stopped halfway can't be read"), err)
	}
	return work, nil
}

func writeSettingsKeyLostWork(dataDir string, work settingsKeyLostWork) error {
	return writeRestoreFile(settingsKeyLostRoot(dataDir), settingsKeyLostNote, work)
}

// settingsKeyFound is the settings key as the data folder holds it, read as
// the server reads it but never made: "found", "missing", or "damaged".
type settingsKeyFound struct {
	path, state, key string
}

var (
	errSettingsKeyMissing = errors.New("missing")
	errSettingsKeyDamaged = errors.New("damaged")
)

// probeSettingsKey reads the key — the file, or one a stopped change of it
// left beside it, as the server would take it up — without making one.
func probeSettingsKey(dataDir string) (settingsKeyFound, error) {
	directory := filepath.Join(dataDir, administratorSecretDirectory)
	if absolute, err := filepath.Abs(directory); err == nil {
		directory = absolute
	}
	found := settingsKeyFound{path: filepath.Join(directory, administratorSecretFilename), state: "found"}
	key, err := loadOrCreateVersionedSecretFile(versionedSecretFileConfig{
		Directory: directory, Filename: administratorSecretFilename, RecoveryFilename: administratorSecretRecoveryFile,
		FormatVersion: administratorSecretFormatVersion, Mutex: &administratorSettingsSecretMutex,
		Failure:               func() error { return errSettingsKeyDamaged },
		BeforeCreate:          func() error { return errSettingsKeyMissing },
		RecoverInvalidCurrent: func() error { return errSettingsKeyDamaged },
	})
	switch {
	case err == nil:
		found.key = key
	case errors.Is(err, errSettingsKeyMissing):
		found.state = "missing"
	case errors.Is(err, errSettingsKeyDamaged):
		found.state = "damaged"
	default:
		return found, fmt.Errorf("the settings key at %s can't be read: %w", found.path, err)
	}
	return found, nil
}

// opens says whether the key found opens a secret it sealed.
func (found settingsKeyFound) opens(sealed string) bool {
	// Too short to hold a nonce and its tag is nothing the key sealed, and
	// Decrypt would take its nonce past its end.
	if raw, err := base64.StdEncoding.DecodeString(sealed); err != nil || len(raw) < 12+16 || found.key == "" {
		return false
	}
	_, err := security.Decrypt(sealed, found.key)
	return err == nil
}

// setDamagedSettingsKeyAside moves a key file that can't be read out of the
// new one's way, beside the copy, where it stays as it was.
func setDamagedSettingsKeyAside(dataDir, root string, found settingsKeyFound) error {
	if found.state != "damaged" {
		return nil
	}
	directory := filepath.Join(dataDir, administratorSecretDirectory)
	for _, name := range []string{administratorSecretFilename, administratorSecretFilename + ".pending", administratorSecretRecoveryFile} {
		path := filepath.Join(directory, name)
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		aside := filepath.Join(root, "damaged-"+time.Now().UTC().Format("20060102T150405Z")+"-"+name)
		if err := os.MkdirAll(root, 0o700); err != nil {
			return err
		}
		if err := os.Rename(path, aside); err != nil {
			return fmt.Errorf("the damaged settings key %s couldn't be set aside: %w", path, err)
		}
	}
	return syncDirectory(directory)
}
