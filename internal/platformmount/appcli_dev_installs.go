//go:build !leafen_noapps

package platformmount

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leafen.org/leafen/internal/platform"
)

// The app's folder taken in by the server `leafen app dev` started, each time
// its files change, and what `leafen app try` says where the last change
// wasn't: what it answers is then the version's before it, which whoever asks
// from another terminal can't know.

// devInstall is how the app stands on the server.
type devInstall struct {
	// Files are the app's files as they were last taken in (folderAsItIs).
	Files string `json:"files,omitempty"`
	// Installed is the version that answers, "" for none yet, and InstalledAt when it was installed.
	Installed   string `json:"installed,omitempty"`
	InstalledAt string `json:"installedAt,omitempty"`
	// NotInstalled is why the files as they were last taken in weren't installed, "" where they were.
	NotInstalled string `json:"notInstalled,omitempty"`
}

// devTried is what `leafen app try` keeps between two of its commands, in a file of its own beside the server's.
type devTried struct {
	// Visits are those with no account, by the name it calls each: their session, which the app gave them.
	Visits map[string]string `json:"visits,omitempty"`
	// Seen is the last run it said.
	Seen int `json:"seen,omitempty"`
}

const (
	devStateFile = "dev.json"
	devTriedFile = "tried.json"
)

// takesIn installs the app's folder as it is now, and keeps how that went.
func (state *devState) takesIn(program Program, files string, stdout, stderr io.Writer) {
	said := &bytes.Buffer{}
	err := state.install(program, stderr, said)
	// What ran until now ran on the version before.
	state.saysNew(stdout)
	state.Files, state.NotInstalled = files, ""
	if err == nil {
		fmt.Fprintf(stdout, "installed — open %s/a/%s/\n\n", state.Address, state.Slug)
	} else {
		state.NotInstalled = strings.TrimSpace(said.String() + "\n" + err.Error())
		fmt.Fprintf(stdout, "not installed: %v\n", err)
		if state.Installed != "" {
			fmt.Fprintf(stdout, "the version installed at %s goes on\n", when(state.InstalledAt))
		}
		fmt.Fprintln(stdout)
	}
	if err := state.keep(); err != nil {
		fmt.Fprintf(stderr, "`%s` doesn't hear of it: %v\n", program.Command("app try"), err)
	}
}

// install packs the app's folder and installs it, with all it asks for open.
// said has what the compiler said of a worker that doesn't build.
func (state *devState) install(program Program, stderr io.Writer, said *bytes.Buffer) error {
	work, err := os.MkdirTemp("", "leafen-app-dev-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	packed := filepath.Join(work, "app.zip")
	if err := buildApp(program, state.App, packed, io.Discard, io.MultiWriter(stderr, said)); err != nil {
		return err
	}
	said.Reset()
	pack, err := os.ReadFile(packed)
	if err != nil {
		return err
	}
	manifest, err := platform.CheckBuiltPackage(pack)
	if err != nil {
		return err
	}
	path := "/a/_platform/api/apps?trust=unsigned"
	if manifest.Guests != nil {
		if path += "&guests=on"; manifest.Guests.ByAddress {
			path = strings.TrimSuffix(path, "on") + "address"
		}
	}
	lets, err := state.letsAll(pack)
	if err != nil {
		return err
	}
	if err := state.call(devMaker, http.MethodPost, path+lets, pack, nil); err != nil {
		return err
	}
	state.Slug, state.Installed, state.InstalledAt = manifest.Slug, manifest.Version, time.Now().UTC().Format(time.RFC3339)
	return nil
}

// letsAll ticks every box the app's review has, as its maker tries it with all
// it asks for. One of its details closed since has no box, and stays closed.
func (state *devState) letsAll(pack []byte) (string, error) {
	review := struct {
		Boxes []struct {
			Door string `json:"door"`
		} `json:"boxes"`
	}{}
	if err := state.call(devMaker, http.MethodPost, "/a/_platform/api/apps/check", pack, &review); err != nil {
		return "", err
	}
	lets := ""
	for _, box := range review.Boxes {
		lets += "&let=" + url.QueryEscape(box.Door)
	}
	return lets, nil
}

const (
	// takenInWait is how long `leafen app try` waits for a change of the
	// app's files to be taken in: a worker's first build takes long.
	takenInWait = 3 * time.Minute
	// takenInQuiet is how long it waits before it says so.
	takenInQuiet = 3 * time.Second
)

// takenIn waits for the app's files as they are to be taken in, and says where
// they weren't installed: nothing answers then, or the version before them.
func (state *devState) takenIn(stderr io.Writer) error {
	for began, said := time.Now(), false; state.Files != folderAsItIs(state.App); {
		if time.Since(began) > takenInWait || state.call("", http.MethodGet, tryRoute[:len(tryRoute)-len("api")]+"clock", nil, nil) != nil {
			if state.Installed != "" {
				fmt.Fprintf(stderr, "The last change of the app's files isn't installed yet. What follows is %s's, installed at %s.\n\n", state.Installed, when(state.InstalledAt))
			}
			return nil
		}
		if !said && time.Since(began) > takenInQuiet {
			said = true
			fmt.Fprintln(stderr, "Waiting for the last change of the app's files to be installed.")
		}
		time.Sleep(200 * time.Millisecond)
		if err := state.read(); err != nil {
			return err
		}
	}
	switch {
	case state.Installed == "":
		return fmt.Errorf("the app isn't installed yet, so nothing of it answers:\n%s", state.NotInstalled)
	case state.NotInstalled != "":
		fmt.Fprintf(stderr, "The last change of the app's files isn't installed:\n    %s\nWhat follows is from before it: %s as it was installed at %s.\n\n",
			strings.ReplaceAll(state.NotInstalled, "\n", "\n    "), state.Installed, when(state.InstalledAt))
	}
	return nil
}

func (state *devState) read() error {
	kept := devState{folder: state.folder, tried: state.tried, printed: state.printed}
	if err := state.reads(devStateFile, &kept); err != nil {
		return err
	}
	*state = kept
	return nil
}

func (state *devState) readTried() error {
	if err := state.reads(devTriedFile, &state.tried); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (state *devState) keepTried() error { return state.writes(devTriedFile, state.tried) }

// reads reads one of the files in the server's folder: again where the other command was writing it.
func (state *devState) reads(name string, into any) error {
	for tries := 1; ; tries++ {
		raw, err := os.ReadFile(filepath.Join(state.folder, name))
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, into); err == nil || tries == 10 {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (state *devState) writes(name string, kept any) error {
	raw, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(state.folder, name), raw, 0o600)
}

// folderAsItIs sums up the files a package is made of, to tell when one changed.
func folderAsItIs(folder string) string {
	lines := strings.Builder{}
	_ = filepath.WalkDir(folder, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		relative, _ := filepath.Rel(folder, file)
		top, _, _ := strings.Cut(filepath.ToSlash(relative), "/")
		built := top == "workers" && exists(filepath.Join(folder, "worker", "go.mod"))
		if relative != "." && (strings.HasPrefix(entry.Name(), ".") || built || entry.IsDir() && relative == top && !strings.Contains(" data ui worker workers tables site run ", " "+top+" ")) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := entry.Info(); err == nil && !entry.IsDir() && (relative != top || top == platform.ManifestName) {
			fmt.Fprintf(&lines, "%s %d %d\n", relative, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	sum := sha256.Sum256([]byte(lines.String()))
	return hex.EncodeToString(sum[:])
}
