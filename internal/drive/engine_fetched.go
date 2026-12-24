package drive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/drive/guarded"
	"leafen.org/leafen/internal/keptzstd"
	"leafen.org/leafen/internal/servedfiles"
	"leafen.org/leafen/internal/webscreens"
)

// The files an editors' package draws with and doesn't carry, as its
// ui/fetched-fonts.json lists them — the Japanese and Chinese faces with
// serifs, too large to come with every server (the user's choice,
// 2026-12-14). The server reads each from its maker the first time a page
// asks for it at its path among the package's files, keeps it with the
// drive's data when its size and SHA-256 are the list's (other bytes are
// thrown away), and serves it from then on as the package's own: a page
// never asks anywhere but the server. A server that can't reach the maker
// answers that it has none, and tries again only after a while; the page
// then draws with the plain faces the package carries.

// fetchedList is where a package lists the files it draws with and doesn't carry.
const fetchedList = "ui/fetched-fonts.json"

// fetchedFile is one of them: its path under ui/, where its maker publishes
// it, its size and SHA-256, and the languages whose files want it — by their
// codes or the starts of them ("ja", "zh-hant"), which a server set up in one
// reads ahead (ReadFontsAhead).
type fetchedFile struct {
	Path      string   `json:"path"`
	URL       string   `json:"url"`
	Size      int64    `json:"size"`
	SHA256    string   `json:"sha256"`
	Languages []string `json:"languages"`
}

const (
	// fetchedMost bounds a file read from its maker, and fetchedWait how long reading it may take.
	fetchedMost = 64 << 20
	fetchedWait = 3 * time.Minute
	// unreachedFor is how long a file the maker didn't give is answered as none before it is asked for again.
	unreachedFor = 10 * time.Minute
)

var (
	hexDigest        = regexp.MustCompile(`^[0-9a-f]{64}$`)
	errFetchedAbsent = errors.New("drive: the file isn't kept and couldn't be read from its maker")
)

// fetched is what the server keeps of those files: the folder they are kept
// in, set as the drive's file opens, the files being read and those that
// couldn't be lately.
type fetched struct {
	mu      sync.Mutex
	folder  string
	reading map[string]chan struct{}
	failed  map[string]time.Time
}

// keepIn says where the files are kept: a folder beside the drive's file.
func (kept *fetched) keepIn(folder string) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	kept.folder = folder
}

// fetchedFiles are the files a package lists that it doesn't carry, those whose listing is whole.
func fetchedFiles(pkg enginePackage) []fetchedFile {
	listed, err := fs.ReadFile(pkg.Files, fetchedList)
	if err != nil {
		return nil
	}
	var list struct {
		Files []fetchedFile `json:"files"`
	}
	if json.Unmarshal(listed, &list) != nil {
		return nil
	}
	files := list.Files[:0]
	for _, file := range list.Files {
		if strings.HasPrefix(file.URL, "https://") && hexDigest.MatchString(file.SHA256) && file.Size > 0 && file.Size <= fetchedMost {
			files = append(files, file)
		}
	}
	return files
}

// fetchedIn is the file a package lists at name (ui/…), when it lists one there.
func fetchedIn(pkg enginePackage, name string) (fetchedFile, bool) {
	at := strings.TrimPrefix(name, "ui/")
	for _, file := range fetchedFiles(pkg) {
		if file.Path == at {
			return file, true
		}
	}
	return fetchedFile{}, false
}

// wantedIn says whether a language's files want a font listed for these languages: its code is one of them or
// starts with one and a hyphen ("zh-hant-tw" by "zh-hant").
func wantedIn(language string, languages []string) bool {
	language = strings.ToLower(language)
	// Chinese said no further is written in simplified characters.
	if language == "zh" {
		language = "zh-hans"
	}
	for _, one := range languages {
		one = strings.ToLower(one)
		if language == one || strings.HasPrefix(language, one+"-") {
			return true
		}
	}
	return false
}

// ReadFontsAhead has the server read from their makers, apart from any
// request, the fonts the editors' package doesn't carry that files in a
// language want: as a server is set up in that language, so that the first
// such file opened has them at once. Nothing is read twice; a server that
// can't reach them reads none and says nothing.
func (service *Service) ReadFontsAhead(language string) {
	pkg, err := engines["office"]()
	if devEngine != nil {
		pkg, err = *devEngine, nil
	}
	if err != nil {
		return
	}
	for _, file := range fetchedFiles(pkg) {
		if !wantedIn(language, file.Languages) {
			continue
		}
		guarded.Go("reading an engine's file ahead", func() {
			ctx, cancel := context.WithTimeout(context.Background(), fetchedWait)
			defer cancel()
			_, _ = service.fetched.file(ctx, service.config.Outside, file)
		})
	}
}

// serveFetched answers a file of a package's that it lists and doesn't carry, or that there is none.
func (service *Service) serveFetched(response http.ResponseWriter, request *http.Request, pkg enginePackage, name string) {
	file, listed := fetchedIn(pkg, name)
	if !listed {
		http.NotFound(response, request)
		return
	}
	at, err := service.fetched.file(request.Context(), service.config.Outside, file)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	opened, err := os.Open(at)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer opened.Close()
	response.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	webscreens.AnswerEveryOrigin(response.Header())
	keptzstd.SayUnpacked(response.Header(), file.Size)
	// Out of an address that opens by itself, as every stored file's bytes go: its type by its name's ending.
	if servedfiles.ServeByAddress(response, request, servedfiles.File{Name: filepath.Base(file.Path)}, false, opened) != nil {
		http.NotFound(response, request)
	}
}

// file is where a listed file is kept, read from its maker first where it
// isn't: one reading at a time for each, the request waiting for it or
// leaving it to go on without it.
func (kept *fetched) file(ctx context.Context, outside *http.Client, file fetchedFile) (string, error) {
	kept.mu.Lock()
	if kept.folder == "" || outside == nil {
		kept.mu.Unlock()
		return "", errFetchedAbsent
	}
	at := filepath.Join(kept.folder, file.SHA256)
	if info, err := os.Stat(at); err == nil && info.Size() == file.Size {
		kept.mu.Unlock()
		return at, nil
	}
	if when, failed := kept.failed[file.SHA256]; failed && time.Since(when) < unreachedFor {
		kept.mu.Unlock()
		return "", errFetchedAbsent
	}
	done, reading := kept.reading[file.SHA256]
	if !reading {
		if kept.reading == nil {
			kept.reading, kept.failed = map[string]chan struct{}{}, map[string]time.Time{}
		}
		done = make(chan struct{})
		kept.reading[file.SHA256] = done
		go kept.read(outside, file, kept.folder, done)
	}
	kept.mu.Unlock()
	select {
	case <-done:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if info, err := os.Stat(at); err == nil && info.Size() == file.Size {
		return at, nil
	}
	return "", errFetchedAbsent
}

// read reads a file from its maker into the folder, apart from any one
// request, so that a page closed meanwhile doesn't leave it half read.
func (kept *fetched) read(outside *http.Client, file fetchedFile, folder string, done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchedWait)
	defer cancel()
	// A panic in the reading is its failure: the file is tried again later and whoever waits is let go.
	err := guarded.Error("reading an engine's file", func() error { return readFetched(ctx, outside, file, folder) })
	kept.mu.Lock()
	delete(kept.reading, file.SHA256)
	if err != nil {
		kept.failed[file.SHA256] = time.Now()
	} else {
		delete(kept.failed, file.SHA256)
	}
	kept.mu.Unlock()
	close(done)
}

// readFetched reads one file from its maker and keeps it under its SHA-256, only when its bytes are the list's.
func readFetched(ctx context.Context, outside *http.Client, file fetchedFile, folder string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, nil)
	if err != nil {
		return err
	}
	// The same client, so the same rule of what the server reaches and the same switch, without its limit for a
	// notice's answer: a font of megabytes takes longer, bounded by fetchedWait.
	patient := *outside
	patient.Timeout = 0
	answer, err := patient.Do(request)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("drive: %s answered %d", file.URL, answer.StatusCode)
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(folder, ".reading-*")
	if err != nil {
		return err
	}
	kept := false
	defer func() {
		if !kept {
			_ = temp.Close()
			_ = os.Remove(temp.Name())
		}
	}()
	digest := sha256.New()
	read, err := io.Copy(io.MultiWriter(temp, digest), io.LimitReader(answer.Body, file.Size+1))
	if err != nil {
		return err
	}
	if read != file.Size || hex.EncodeToString(digest.Sum(nil)) != file.SHA256 {
		return fmt.Errorf("drive: %s isn't the file the package lists", file.URL)
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), filepath.Join(folder, file.SHA256)); err != nil {
		return err
	}
	kept = true
	return nil
}
