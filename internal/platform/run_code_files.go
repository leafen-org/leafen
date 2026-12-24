package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"

	"leafen.org/leafen/internal/coderun"
)

// A module leafen_run runs is one of the package's, which the administrator
// installed, or one of the app's files: a plugin someone put in the app since.
// Whoever manages the app brings one of those in, by running it first from the
// app's own screen; from then on any run of the app may. What was brought in
// is told by its bytes, not by its file: a file changed since is another module.

// codeModule is a module as a run asks for it.
type codeModule struct {
	name string
	open func() ([]byte, error)
	// ran is told that the module ran, nil where nothing hears of it.
	ran func()
}

// settingCodeSeen starts the name of what keeps an app's modules brought in,
// by their digests, and codeSeenMost is how many of them, the latest.
const (
	settingCodeSeen = "code.seen/"
	codeSeenMost    = 500
)

// codeFiles are the digests of the apps' files as they were last read, by the
// app, the file and its revision, so that one isn't read whole at every run.
type codeFiles struct {
	mu      sync.Mutex
	digests map[string]string
	// seeing is held while an app's modules brought in are written.
	seeing sync.Mutex
}

func (files *codeFiles) digest(of string) string {
	files.mu.Lock()
	defer files.mu.Unlock()
	return files.digests[of]
}

func (files *codeFiles) keep(of, digest string) {
	files.mu.Lock()
	defer files.mu.Unlock()
	if files.digests == nil || len(files.digests) >= 1000 {
		files.digests = map[string]string{}
	}
	files.digests[of] = digest
}

// packageModule is one of the package's own.
func (service *Service) packageModule(ctx context.Context, app *installed, name string) codeModule {
	return codeModule{name: app.digest + ":" + name, open: func() ([]byte, error) {
		wasm, found, err := service.file(ctx, app.manifest.Slug, name)
		if err == nil && !found {
			err = saysNo(reasonRequest, "The package has no %s.", name)
		}
		return wasm, err
	}}
}

// fileModule is one of the app's files, which a run may ask for once it was brought in.
func (service *Service) fileModule(ctx context.Context, run performance, id string) (codeModule, error) {
	if err := service.doorOpen(ctx, run.app, "files"); err != nil {
		return codeModule{}, err
	}
	if !fileID.MatchString(id) {
		return codeModule{}, saysNo(reasonRequest, "module.file is the ID of one of the app's files.")
	}
	about, err := service.codeFile(ctx, run.app, id, "?fields=headRevisionId,trashed")
	if err != nil {
		return codeModule{}, err
	}
	file := struct {
		Revision string `json:"headRevisionId"`
		Trashed  bool   `json:"trashed"`
	}{}
	if json.Unmarshal(about, &file) != nil || file.Trashed {
		return codeModule{}, saysNo(reasonGone, "The app has no such file.")
	}
	at := run.app.manifest.ID + "\x00" + id + "\x00" + file.Revision
	digest, wasm := "", []byte(nil)
	if file.Revision != "" {
		digest = service.codeFiles.digest(at)
	}
	read := func() (string, error) {
		if wasm, err = service.codeFile(ctx, run.app, id, "?alt=media"); err != nil {
			return "", err
		}
		sum := sha256.Sum256(wasm)
		return hex.EncodeToString(sum[:]), nil
	}
	if digest == "" {
		if digest, err = read(); err != nil {
			return codeModule{}, err
		}
		service.codeFiles.keep(at, digest)
	}
	seen, err := service.codeSeen(ctx, run.app.manifest.ID)
	if err != nil {
		return codeModule{}, err
	}
	module := codeModule{name: "file:" + digest, open: func() ([]byte, error) {
		if wasm == nil {
			// The file may have been changed since it was looked at.
			if now, err := read(); err != nil {
				return nil, err
			} else if now != digest {
				return nil, saysNo(reasonBusy, "The file was changed just now. Try again.")
			}
		}
		return wasm, nil
	}}
	if slices.Contains(seen, digest) {
		return module, nil
	}
	if !service.bringsCode(ctx, run) {
		return codeModule{}, saysNo(reasonNotApproved, "Whoever manages the app runs this module first, from the app's screen.")
	}
	module.ran = func() { service.codeBrought(context.WithoutCancel(ctx), run, digest) }
	return module, nil
}

// bringsCode says whether a run may bring in a module: one whoever manages the
// app set going themselves, at its screen.
func (service *Service) bringsCode(ctx context.Context, run performance) bool {
	if run.by != byPerson || run.kind() != runOfPerson {
		return false
	}
	manages, err := service.ManagesApp(ctx, actorID(run.app.manifest.ID), run.person.UserID)
	return err == nil && manages
}

// codeSeen are the digests of an app's modules brought in, the latest last.
func (service *Service) codeSeen(ctx context.Context, appID string) ([]string, error) {
	seen := []string{}
	kept, err := service.platformSetting(ctx, settingCodeSeen+appID)
	if err != nil || kept == "" {
		return seen, err
	}
	return seen, json.Unmarshal([]byte(kept), &seen)
}

// codeBrought keeps that a module was brought in.
func (service *Service) codeBrought(ctx context.Context, run performance, digest string) {
	service.codeFiles.seeing.Lock()
	defer service.codeFiles.seeing.Unlock()
	seen, err := service.codeSeen(ctx, run.app.manifest.ID)
	if err != nil || slices.Contains(seen, digest) {
		return
	}
	seen = append(seen, digest)
	kept, _ := json.Marshal(seen[max(len(seen)-codeSeenMost, 0):])
	// dropped write: whoever manages the app brings it in again at their next run
	_ = service.setPlatformSetting(ctx, settingCodeSeen+run.app.manifest.ID, string(kept), run.person.UserID)
}

// forgetCode lets go of what was brought in to an app, as it is removed, and as its data and files go.
func (service *Service) forgetCode(ctx context.Context, appID string) error {
	return service.setPlatformSetting(ctx, settingCodeSeen+appID, "", "")
}

// codeFile reads something of one of the app's files from the drive, as the
// app itself, whoever's run asks: none of it is told to the run.
func (service *Service) codeFile(ctx context.Context, app *installed, id, query string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/drive/v3/files/"+id+query, nil)
	if err != nil {
		return nil, err
	}
	request.URL.Scheme, request.URL.Host, request.RemoteAddr = "", "", "127.0.0.1:0"
	came := &codeAnswer{header: http.Header{}}
	if !guarded("reading a module of an app's files", func() {
		service.drive.Serve(came, request, DriveRun{AppID: actorID(app.manifest.ID), AppName: actor(app, "en").Name})
	}) {
		return nil, errors.New("the drive stopped on a defect")
	}
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case came.tooLarge:
		return nil, saysNo(reasonSize, "A module is at most %d MB.", coderun.MaxModule>>20)
	case came.status != http.StatusOK:
		return nil, saysNo(reasonGone, "The app has no such file.")
	}
	return came.body.Bytes(), nil
}

// codeAnswer is what the drive answered, as large as a module may be.
type codeAnswer struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	tooLarge bool
}

func (answer *codeAnswer) Header() http.Header { return answer.header }

func (answer *codeAnswer) WriteHeader(status int) {
	if answer.status == 0 {
		answer.status = status
	}
}

func (answer *codeAnswer) Write(part []byte) (int, error) {
	answer.WriteHeader(http.StatusOK)
	if answer.tooLarge = answer.tooLarge || answer.body.Len()+len(part) > coderun.MaxModule; answer.tooLarge {
		return 0, errors.New("larger than a module may be")
	}
	return answer.body.Write(part)
}
