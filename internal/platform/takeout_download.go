package platform

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/servedfiles"
)

// Downloading an app's data taken out, a part at a time, at an address given
// to its person alone.

const takeoutDownloads = ownPrefix + "takeout/"

// takeoutSeal is the proof an address of a part is one this server gave.
func (all *takeouts) takeoutSeal(id string, part int, until int64) string {
	mac := hmac.New(sha256.New, all.key)
	fmt.Fprintf(mac, "takeout|%s|%d|%d", id, part, until)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// addressTakeout gives a bundle's person an address one of its parts downloads
// from for ten minutes, which a browser opens with no sign-in of its own, so
// that the zip goes straight to the person's disk:
// POST …/api/admin/takeout/part {"app", "part"}, parts from 1.
func (service *Service) addressTakeout(response http.ResponseWriter, request *http.Request) {
	asked := struct {
		Part int `json:"part"`
	}{}
	identity, taken, ok := service.askedTakeout(response, request, &asked)
	if !ok {
		return
	}
	all := service.takeouts
	all.mu.Lock()
	held := all.of(taken.id, identity.UserID)
	there := held != nil && held.State == takeoutReady && asked.Part >= 1 && asked.Part <= len(held.Parts)
	id := ""
	if there {
		id = held.ID
	}
	all.mu.Unlock()
	if !there {
		refuse(response, http.StatusNotFound, "takeout_gone", "There is no such bundle any more; take the data out again.")
		return
	}
	until := time.Now().Add(takeoutAddress)
	answer(response, map[string]any{"url": takeoutDownloads + strings.Join([]string{id, strconv.Itoa(asked.Part), strconv.FormatInt(until.Unix(), 10),
		all.takeoutSeal(id, asked.Part, until.Unix())}, "."), "expires": stamp(until)})
}

// downloadTakeout answers a part at an address given to its person, who is
// asked again whether they still may.
func (service *Service) downloadTakeout(response http.ResponseWriter, request *http.Request) {
	all, fields := service.takeouts, strings.Split(request.PathValue("key"), ".")
	lapsed := func() {
		refuse(response, http.StatusForbidden, "takeout_gone", "This download address has ended; ask for a new one.")
	}
	if len(fields) != 4 {
		lapsed()
		return
	}
	part, unread := strconv.Atoi(fields[1])
	until, err := strconv.ParseInt(fields[2], 10, 64)
	if errors.Join(unread, err) != nil || time.Now().Unix() > until || !hmac.Equal([]byte(all.takeoutSeal(fields[0], part, until)), []byte(fields[3])) {
		lapsed()
		return
	}
	all.mu.Lock()
	held, there := all.held[fields[0]]
	there = there && held.State == takeoutReady && part >= 1 && part <= len(held.Parts)
	kept, folder := takeout{}, ""
	if there {
		kept, folder = held.takeout, held.folder
	}
	all.mu.Unlock()
	if !there {
		lapsed()
		return
	}
	if may, err := service.mayTakeOut(request.Context(), kept.AppID, kept.UserID); err != nil || !may {
		refuse(response, http.StatusForbidden, "not_administrator", "Only whoever manages the app takes its data out.")
		return
	}
	file, err := os.Open(filepath.Join(folder, takeoutPartFile(part)))
	if err != nil {
		lapsed()
		return
	}
	defer file.Close()
	// A download of gigabytes isn't waited for as the server stops: the browser goes on with it from where it was.
	service.under.count.Add(-1)
	defer service.under.count.Add(1)
	if from := request.Header.Get("Range"); request.Method == http.MethodGet && (from == "" || strings.HasPrefix(from, "bytes=0-")) {
		service.noteTakeout(request.Context(), kept, didFetch, part)
		service.auditTakeout(request.Context(), kept, part)
	}
	response.Header().Set("Cache-Control", "private, no-store")
	read := &readToEnd{file: file, size: kept.Parts[part-1].Bytes}
	if servedfiles.ServeByAddress(response, request, servedfiles.File{Name: takeoutName(kept, part), Type: "application/zip", Modified: kept.Moment}, true, read) != nil {
		lapsed()
		return
	}
	if read.ended && request.Method == http.MethodGet && request.Context().Err() == nil {
		service.takenWhole(held, part)
	}
}

// takenWhole notes that a part was downloaded to its end; once all were, the
// bundle goes soon.
func (service *Service) takenWhole(held *heldTakeout, part int) {
	service.takeouts.mu.Lock()
	defer service.takeouts.mu.Unlock()
	if service.takeouts.held[held.ID] != held || held.Parts[part-1].Taken {
		return
	}
	held.Parts[part-1].Taken = true
	if !slices.ContainsFunc(held.Parts, func(each takeoutPart) bool { return !each.Taken }) {
		if soon := time.Now().UTC().Add(takeoutUsed); soon.Before(held.Ends) {
			held.Ends = soon
			service.letGoAt(held, held.Ends)
		}
	}
	// dropped write: a start in between has it stay its whole day
	_ = held.write()
}

// readToEnd notes that a file was read to its end.
type readToEnd struct {
	file     io.ReadSeeker
	at, size int64
	ended    bool
}

func (read *readToEnd) Read(into []byte) (int, error) {
	count, err := read.file.Read(into)
	read.at += int64(count)
	read.ended = read.ended || count > 0 && read.at >= read.size
	return count, err
}

func (read *readToEnd) Seek(offset int64, from int) (int64, error) {
	at, err := read.file.Seek(offset, from)
	read.at = at
	return at, err
}

// takeoutPartFile is a part's name in its bundle's folder, and takeoutName the
// one it is saved under.
func takeoutPartFile(part int) string { return strconv.Itoa(part) + ".zip" }

func takeoutName(kept takeout, part int) string {
	name := kept.Slug + "-data-" + kept.Moment.UTC().Format("20060102T150405Z")
	if len(kept.Parts) > 1 {
		name += fmt.Sprintf("-%03d", part)
	}
	return name + ".zip"
}
