package applisting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// An entry's older versions. A list has one entry an app, at its newest
// version. Where that needs a newer Leafen than some servers run (minLeafen),
// the entry names, in `older`, the newest version each of those still
// installs, so they are offered that one and told which Leafen the newest
// needs. A line of `older` is what the entry said of that version alone, as
// it was reviewed; the app's name, icon and maker are the entry's. Publish
// keeps them: the version an entry had goes into `older` as a new one takes
// its place, where a server too old for the new one still runs it. Those the
// list revokes aren't among them.

// OlderMost is how many older versions an entry has at most: the newest of them.
const OlderMost = 2

// versionFields are an entry's fields that say something of its version alone.
var versionFields = []string{"version", "minLeafen", "updated", "languages", "network", "reaches", "risk", "package", "keyFingerprint",
	"digest", "uses", "agent", "schedules", "devices", "screenshots", "license", "changes"}

// Change is what installing a version does to the one installed: "update", "reinstall" or "downgrade".
type Change func(installed, next string) string

// before says whether one version comes before another; two it can't order come before neither.
func (change Change) before(version, than string) bool {
	return version != "" && than != "" && change(version, than) == "update" && change(than, version) == "downgrade"
}

// lowerNeed says whether one version installs on a Leafen another doesn't, by
// the oldest each needs, "" for any. A prerelease of Leafen counts as its release.
func (change Change) lowerNeed(oldest, than string) bool {
	oldest, _, _ = strings.Cut(oldest, "-")
	than, _, _ = strings.Cut(than, "-")
	return than != "" && (oldest == "" || change.before(oldest, than))
}

// KeepOlder gives a new version's entry the older versions servers too old
// for it still install: of the version the entry at path has now and its own
// older ones, each that comes before the new one and needs an older Leafen
// than every version after it. It answers the versions kept, the newest first.
func KeepOlder(folder, path string, entry map[string]any, change Change) ([]string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now, err := readEntry(raw)
	if err != nil {
		return nil, fmt.Errorf("%s doesn't read, so the older versions it has can't be kept: %w", path, err)
	}
	revokes, err := readRevokes(folder)
	if err != nil {
		return nil, err
	}
	had := map[string]any{}
	for _, field := range versionFields {
		if value, given := now[field]; given {
			had[field] = value
		}
	}
	lines, kept := append([]map[string]any{had}, olderOf(now)...), []map[string]any{}
	versions, last := []string{}, entry
	for len(kept) < OlderMost {
		next := map[string]any(nil)
		for _, line := range lines {
			if !change.before(text(line, "version"), text(last, "version")) || !change.lowerNeed(text(line, "minLeafen"), text(last, "minLeafen")) ||
				revokes.revoked(line) {
				continue
			}
			if next == nil || change.before(text(next, "version"), text(line, "version")) {
				next = line
			}
		}
		if next == nil {
			break
		}
		kept, versions, last = append(kept, next), append(versions, text(next, "version")), next
	}
	if len(kept) > 0 {
		entry["older"] = kept
	}
	return versions, nil
}

// OlderSaid is publish's line of the older versions an entry keeps.
func OlderSaid(versions []string) string {
	return "the entry keeps " + strings.Join(versions, " and ") + " for servers whose Leafen is too old for this version"
}

// OlderWithoutRevoked is an entry without the older versions the catalog's
// folder revokes, and which those are: the entry as it is where there are none.
func OlderWithoutRevoked(folder string, raw []byte) ([]byte, []string, error) {
	entry, err := readEntry(raw)
	if err != nil {
		return nil, nil, err
	}
	revokes, err := readRevokes(folder)
	if err != nil {
		return nil, nil, err
	}
	kept, left := []map[string]any{}, []string{}
	for _, line := range olderOf(entry) {
		if revokes.revoked(line) {
			left = append(left, text(line, "version"))
			continue
		}
		kept = append(kept, line)
	}
	if len(left) == 0 {
		return raw, nil, nil
	}
	if entry["older"] = kept; len(kept) == 0 {
		delete(entry, "older")
	}
	raw, err = json.Marshal(entry)
	return raw, left, err
}

// OlderProblem is what is wrong with an entry's older versions as a list has
// them, "" for nothing: too many, or one no server would be given.
func OlderProblem(raw []byte, change Change) string {
	entry, err := readEntry(raw)
	if err != nil {
		return "isn't JSON"
	}
	lines, last := olderOf(entry), entry
	if len(lines) > OlderMost {
		return fmt.Sprintf("has %d older versions, over %d", len(lines), OlderMost)
	}
	for position, line := range lines {
		switch {
		case !change.before(text(line, "version"), text(last, "version")):
			return fmt.Sprintf("older[%d] (%s) doesn't come before %s", position, text(line, "version"), text(last, "version"))
		case !change.lowerNeed(text(line, "minLeafen"), text(last, "minLeafen")):
			return fmt.Sprintf("older[%d] (%s) installs on no Leafen that %s doesn't", position, text(line, "version"), text(last, "version"))
		}
		last = line
	}
	return ""
}

// readEntry reads an entry with its numbers as they are written.
func readEntry(raw []byte) (map[string]any, error) {
	entry, decoder := map[string]any{}, json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return entry, decoder.Decode(&entry)
}

func olderOf(entry map[string]any) []map[string]any {
	given, _ := entry["older"].([]any)
	lines := []map[string]any{}
	for _, each := range given {
		if line, reads := each.(map[string]any); reads {
			lines = append(lines, line)
		}
	}
	return lines
}

func text(line map[string]any, field string) string {
	value, _ := line[field].(string)
	return value
}

// folderRevokes is what a catalog's folder revokes: page plugins' packages by
// their packageHash (revoked.json), and the platform's keys and packages by
// their digests (platform-revoked.json).
type folderRevokes struct {
	packages, keys, digests map[string]bool
}

func (revokes folderRevokes) revoked(line map[string]any) bool {
	pack, _ := line["package"].(map[string]any)
	return revokes.packages[text(pack, "packageHash")] || revokes.keys[text(line, "keyFingerprint")] || revokes.digests[text(line, "digest")]
}

func readRevokes(folder string) (folderRevokes, error) {
	read := folderRevokes{map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for _, name := range []string{"revoked.json", "platform-revoked.json"} {
		raw, err := os.ReadFile(filepath.Join(folder, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return read, err
		}
		lines := []struct{ PackageHash, Key, Digest string }{}
		if err := json.Unmarshal(raw, &lines); err != nil {
			return read, fmt.Errorf("%s doesn't read: %w", name, err)
		}
		for _, line := range lines {
			if line.PackageHash != "" {
				read.packages[line.PackageHash] = true
			}
			if line.Key != "" {
				read.keys[line.Key] = true
			}
			if line.Digest != "" {
				read.digests[line.Digest] = true
			}
		}
	}
	return read, nil
}
