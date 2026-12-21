package app

import (
	"fmt"
	"io"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"

	"leafen.org/leafen/internal/datafiles"
)

// What lost-settings-key says before it goes on (settings_key_lost.go):
// where it looked for the key and how a backup brings it back, what only the
// lost key opens, by name, and the line that goes on.

// sayLostSettingsKey says it, or, for a run that stopped halfway, the line
// that finishes it.
func sayLostSettingsKey(out io.Writer, pb *pocketbase.PocketBase, found settingsKeyFound, lost []datafiles.Lost,
	work *settingsKeyLostWork, id string) error {
	line := leafenCommand("lost-settings-key --confirmation " + id)
	if work != nil {
		_, err := fmt.Fprintf(out, "Starting the server over without the lost settings key, confirmed %s, stopped halfway. With the server stopped, finish it:\n  %s\n",
			time.UnixMilli(work.StartedAt).Local().Format("2006-01-02 15:04"), line)
		return err
	}
	switch found.state {
	case "missing":
		fmt.Fprintf(out, "The server's settings key isn't in its place, %s, nor beside it.\n", found.path)
	case "damaged":
		fmt.Fprintf(out, "The server's settings key, %s, can't be read: the file is damaged.\n", found.path)
	default:
		fmt.Fprintf(out, "The server's settings key, %s, doesn't open what follows: it was encrypted with another key.\n", found.path)
	}
	fmt.Fprintln(out, "If the key is only misplaced, put it back there with the server stopped, and nothing is lost. A backup holds it beside the data:")
	fmt.Fprintf(out, "  - every backup file `%s backup` made, and the standby server's copy, where there is one;\n", settingsKeyProgram())
	if place := scheduledBackupPlaceWords(pb); place != "" {
		fmt.Fprintf(out, "  - the scheduled backups, %s;\n", place)
	}
	fmt.Fprintf(out, "  - to take it from one, restore it into a new folder — %s — and copy that folder's %s here.\n",
		settingsKeyProgram()+" --dir <new folder> restore --input <backup> --sha256 <its receipt>",
		administratorSecretDirectory+"/"+administratorSecretFilename)
	fmt.Fprintln(out, "Without it, these can't be opened; starting over lets go of them, to be connected or given again (no value is shown):")
	sayLostThings(out, lost)
	fmt.Fprintln(out, "Pages, files, conversations and everything else stay as they are.")
	_, err := fmt.Fprintf(out, "To start over without the key, with the server stopped — a copy of the data as it is now is kept first, in %s — run:\n  %s\n",
		settingsKeyLostRoot(pb.DataDir()), line)
	return err
}

// sayLostThings names what is lost, each kind once with what it belongs to
// and what brings it back.
func sayLostThings(out io.Writer, lost []datafiles.Lost) {
	type kind struct {
		again string
		of    []string
		count map[string]int
	}
	kinds, order := map[string]*kind{}, []string{}
	for _, one := range lost {
		if one.What == "" {
			continue
		}
		said, held := kinds[one.What]
		if !held {
			said = &kind{again: one.Again, count: map[string]int{}}
			kinds[one.What] = said
			order = append(order, one.What)
		}
		if said.count[one.Of] == 0 && one.Of != "" {
			said.of = append(said.of, one.Of)
		}
		said.count[one.Of]++
	}
	if len(order) == 0 {
		fmt.Fprintln(out, "  - nothing anyone gives again: only what the server makes again by itself, and logins under way, which start again.")
		return
	}
	const named = 8
	for _, what := range order {
		said := kinds[what]
		names := []string{}
		for index, of := range said.of {
			if index == named {
				names = append(names, fmt.Sprintf("and %d more", len(said.of)-named))
				break
			}
			if count := said.count[of]; count > 1 {
				of = fmt.Sprintf("%s (%d)", of, count)
			}
			names = append(names, of)
		}
		text := "  - " + what
		if unnamed := said.count[""]; len(names) == 0 && unnamed > 1 {
			text += fmt.Sprintf(" (%d)", unnamed)
		}
		if len(names) > 0 {
			text += ": " + strings.Join(names, ", ")
		}
		if said.again != "" {
			text += " — " + said.again
		}
		fmt.Fprintln(out, text+".")
	}
}

// settingsKeyProgram is this program as typed, without the data folder its
// line named: what it prints next names a new one.
func settingsKeyProgram() string {
	if typedDesktopProgram != "" {
		return typedDesktopProgram
	}
	return "leafen"
}

// scheduledBackupPlaceWords names where the scheduled backups go and when the
// last one was made; "" where there are none.
func scheduledBackupPlaceWords(pb *pocketbase.PocketBase) string {
	stored, err := loadScheduledBackup(pb)
	// dropped read: words only; unread, the scheduled backups go unnamed beside the others
	if err != nil || !stored.Enabled {
		return ""
	}
	place := stored.Folder
	switch stored.Target {
	case scheduledBackupTargetWebDAV:
		place = stored.WebDAVURL
	case scheduledBackupTargetS3:
		place = "s3://" + stored.S3Bucket + "/" + strings.TrimPrefix(stored.S3Prefix, "/")
	}
	if stored.LastSuccessAt == 0 {
		return "to " + place + ", none made yet"
	}
	return "to " + place + ", the last made " + time.UnixMilli(stored.LastSuccessAt).Local().Format("2006-01-02 15:04")
}
