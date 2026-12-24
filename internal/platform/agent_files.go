package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/approoms"
)

// Files between a person's agent and an app. An agent gives an action a file
// (a "format": "leafen-file" in its input) by the ID of one in its person's
// drive, or by the file_upload_id of one it sent up, and the worker is given
// what a screen's upload gives: the ID of a file of the app's, which waits in
// its place for this action to put it in a folder. An action that waits for its
// person's yes runs with the file its question was asked of. And where an
// action answers a file with its pass, the agent is given the address that
// opens it in the pass's place, as it has no screen to show it on.

// agentFilesHeader names, on a request one of the platform's tools makes, the
// files its agent sent up and named in it (agentGives): a program that sends
// the same header itself knows no such name.
const agentFilesHeader = "X-Leafen-App-Files"

// uploadReference is how an agent names a file it sent up: its file_upload_id,
// alone or after file-upload://. A file of the drive's has a longer ID.
var uploadReference = regexp.MustCompile(`^(?:file-upload://[A-Za-z0-9_-]{1,64}|[A-Za-z0-9_-]{15})$`)

const (
	// agentGivesFor is how long the uploads a tool's call names wait for its request.
	agentGivesFor = 5 * time.Minute
	// agentGivesMost is how many calls' files, and asked questions' ones, are kept in mind at once.
	agentGivesMost = 1000
)

// agentGives is what agents give the apps' actions, on its way.
type agentGives struct {
	mu sync.Mutex
	// sent are the uploads each call of a tool names, by the name its request says.
	sent map[string]sentByAgent
	// asked are the files copied for an action whose person is asked first, by the action and what was given.
	asked map[string]askedFile
}

type sentByAgent struct {
	files map[string]agenttools.Upload
	until time.Time
}

type askedFile struct {
	id    string
	until time.Time
}

// names keeps the uploads one call names, "" for none.
func (gives *agentGives) names(files map[string]agenttools.Upload) string {
	if len(files) == 0 {
		return ""
	}
	gives.mu.Lock()
	defer gives.mu.Unlock()
	now := appNow()
	for name, each := range gives.sent {
		if now.After(each.until) || len(gives.sent) >= agentGivesMost {
			delete(gives.sent, name)
		}
	}
	if gives.sent == nil {
		gives.sent = map[string]sentByAgent{}
	}
	name := hookID() + hookID()
	gives.sent[name] = sentByAgent{files: files, until: now.Add(agentGivesFor)}
	return name
}

func (gives *agentGives) of(request *http.Request) map[string]agenttools.Upload {
	gives.mu.Lock()
	defer gives.mu.Unlock()
	return gives.sent[request.Header.Get(agentFilesHeader)].files
}

// keeps remembers the file a question was asked of, and given is that file
// once more: taken out as the action runs, for the next to have one of its own.
func (gives *agentGives) keeps(key, id string) {
	gives.mu.Lock()
	defer gives.mu.Unlock()
	now := appNow()
	for old, each := range gives.asked {
		if now.After(each.until) || len(gives.asked) >= agentGivesMost {
			delete(gives.asked, old)
		}
	}
	if gives.asked == nil {
		gives.asked = map[string]askedFile{}
	}
	gives.asked[key] = askedFile{id: id, until: now.Add(filePassLasts)}
}

func (gives *agentGives) given(key string, runs bool) string {
	gives.mu.Lock()
	defer gives.mu.Unlock()
	kept := gives.asked[key]
	if runs {
		delete(gives.asked, key)
	}
	if appNow().After(kept.until) {
		return ""
	}
	return kept.id
}

// giving is one request of an agent's, as its files are read.
type giving struct {
	app      *installed
	identity account.Identity
	action   string
	sent     map[string]agenttools.Upload
	// asks says this is the question before the action, not the action.
	asks bool
}

func (service *Service) givingOf(request *http.Request, app *installed, identity account.Identity, action string, asks bool) giving {
	return giving{app: app, identity: identity, action: action, sent: service.agentGives.of(request), asks: asks}
}

// fileGiven is the app's file for one an agent names.
func (service *Service) fileGiven(ctx context.Context, by giving, meant string) (string, error) {
	meant = strings.TrimSpace(meant)
	if err := service.doorOpen(ctx, by.app, "files"); err != nil {
		no := fileNo(err)
		return "", unmeant{code: no.Reason, said: "This app takes no file here now: " + no.Message}
	}
	if by.identity.Grade == account.GradeRead {
		return "", unmeant{code: reasonChanges, said: "This key only reads, and giving an app a file keeps a copy of it there."}
	}
	run := appfiles.Run{AppID: actorID(by.app.manifest.ID), AppName: actor(by.app, "en").Name, Person: by.identity.UserID}
	key := strings.Join([]string{by.app.manifest.ID, by.identity.UserID, by.identity.ConnectionID, by.action, meant}, "\x00")
	if id := service.agentGives.given(key, !by.asks); id != "" {
		if there, err := service.drive.Files.AppFiles(ctx, run, []string{id}); err == nil && len(there) == 1 {
			return id, nil
		}
	}
	file, err := appfiles.File{}, error(nil)
	if upload, sent := by.sent[meant]; sent {
		content, opened := upload.Open()
		if opened != nil {
			return "", opened
		}
		defer content.Close()
		name, named := fileNameSaid(upload.Name)
		if !named {
			name = "file"
		}
		file, err = service.drive.Files.SendAppFile(ctx, run, appfiles.Sent{Name: name, Type: upload.Type, Size: upload.Size, Content: content})
	} else {
		file, err = service.drive.Files.CopyIntoApp(ctx, run, by.identity, meant)
	}
	switch {
	case errors.Is(err, appfiles.ErrGone), errors.Is(err, appfiles.ErrAsked):
		return "", unmeant{code: "file_not_found", said: "No file goes by " + quotedShort(meant) + ". Give the ID of a file in your person's drive, " +
			"or send the file up with notion-create-file-upload and give its file_upload_id through " + Name + "-run-app."}
	case errors.Is(err, appfiles.ErrKept):
		return "", unmeant{code: "file_kept", said: "The file " + quotedShort(meant) + " may not be copied: its owner or the organization keeps it from that."}
	case err != nil:
		no := fileNo(err)
		return "", unmeant{code: no.Reason, said: no.Message}
	}
	if by.asks {
		service.agentGives.keeps(key, file.ID)
	}
	return file.ID, nil
}

// uploadsNamed are the files sent up that a tool's call names in its input
// where the action takes one, read as the call's connection may.
func (service *Service) uploadsNamed(ctx context.Context, slug, action string, input json.RawMessage) (map[string]agenttools.Upload, error) {
	app, held := service.app(slug)
	if !held {
		return nil, nil
	}
	given, _ := app.manifest.agentAction(action)
	shape, sent := valueShape{}, any(nil)
	if json.Unmarshal(given.Input, &shape) != nil || !shape.takes(fileFormat) || json.Unmarshal(input, &sent) != nil {
		return nil, nil
	}
	files := map[string]agenttools.Upload{}
	for _, each := range wordsIn(sent) {
		reference := strings.TrimSpace(each)
		if !uploadReference.MatchString(reference) {
			continue
		}
		upload, err := agenttools.UploadIn(ctx, reference)
		switch {
		case err == nil:
			files[reference] = upload
		case strings.HasPrefix(reference, "file-upload://"):
			return nil, err
		}
		// Any other word as long as an upload's ID is what it says; where a file was meant, none goes by it (fileGiven).
	}
	return files, nil
}

// wordsIn are the texts a JSON value holds, put in one list as they are met:
// a list made at each level of a deep value would be copied at every one.
func wordsIn(value any) []string {
	found := []string{}
	var gather func(any)
	gather = func(value any) {
		switch held := value.(type) {
		case string:
			found = append(found, held)
		case []any:
			for _, each := range held {
				gather(each)
			}
		case map[string]any:
			for _, each := range held {
				gather(each)
			}
		}
	}
	gather(value)
	return found
}

// forAgent is an action's answer as an agent is given it: each file with a
// pass of this run's has the address that opens it in the pass's place.
func (service *Service) forAgent(request *http.Request, app *installed, identity account.Identity, output json.RawMessage) json.RawMessage {
	if app.manifest.Files == nil || !bytes.Contains(output, []byte(`"`+filePassMark)) {
		return output
	}
	origin, err := service.origin(request)
	if err != nil {
		return output
	}
	reads, value := json.NewDecoder(bytes.NewReader(output)), any(nil)
	// A number stays as it was written.
	reads.UseNumber()
	if reads.Decode(&value) != nil {
		return output
	}
	var walk func(any)
	walk = func(value any) {
		switch held := value.(type) {
		case []any:
			for _, each := range held {
				walk(each)
			}
		case map[string]any:
			file, _ := held["file"].(string)
			pass, _ := held["pass"].(string)
			if passed, opened := service.passOpened(pass); opened && passed.app == app.manifest.ID && passed.file == file && passed.who == (approoms.Sender{Person: identity.UserID}) {
				name, _ := held["name"].(string)
				if name == "" {
					name = "file"
				}
				delete(held, "pass")
				held["url"], held["until"] = origin+passedAddress(filePass{Pass: pass, Name: name}), passed.until.UTC().Format(time.RFC3339)
			}
			for _, each := range held {
				walk(each)
			}
		}
	}
	walk(value)
	written, err := json.Marshal(value)
	if err != nil {
		return output
	}
	return written
}
