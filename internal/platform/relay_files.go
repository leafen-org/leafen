package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/outbound"
)

// leafen_relay with a file: an answer that goes into a file of the app's as it
// comes (saveTo), and a file of the app's sent as a call's body (bodyFile), up
// to outbound.LargeBytes, neither passing through the worker. It is a call as
// any other but for that — the addresses, the switch that shuts them, the data
// rules, the record. A run that makes one may last a minute, whatever its own
// time, and the server carries one at a time: a small one has the memory and
// the way out for no more.

// relayFile is what a call to one address says of files.
type relayFile struct {
	SaveTo   *relaySaveTo `json:"saveTo"`
	BodyFile string       `json:"bodyFile"`
}

// relaySaveTo is where an answer goes: a file's name, and a folder of the app's
// place in a list of one, as the drive's parents.
type relaySaveTo struct {
	Name    string   `json:"name"`
	Parents []string `json:"parents"`
}

func (asked relayFile) any() bool { return asked.SaveTo != nil || asked.BodyFile != "" }

// relayOne is what a worker asks of one address.
type relayOne struct {
	outbound.Request
	relayFile
	// Port looks whether an address of a list takes connections, and asks nothing there (addresses.go).
	Port bool `json:"port"`
}

const (
	// carriesFor is how long a run that carries a file lasts at most.
	carriesFor = outbound.LargeTimeout
	// carriesWait is how long one waits for the one before it.
	carriesWait = 20 * time.Second
	// carriesLeft is what a call that takes too long leaves of its run, for
	// the action to say so: at the run's very end it would hear nothing.
	carriesLeft = 3 * time.Second
)

// sendWithFile makes a call that carries a file, and answers {"status",
// "headers", "url", "tookMs", "certificateUntil", "file"}, or the body where
// the answer went into none.
func (reach *reachOut) sendWithFile(ctx context.Context, asked relayOne) ([]byte, error) {
	service, run := reach.service, reach.run
	if err := service.doorOpen(ctx, run.app, "files"); err != nil {
		return nil, err
	}
	switch {
	case run.kind() == runOfGuest:
		return nil, saysNo(reasonGuests, "What someone with no account sets going carries none of the app's files outside, nor into them.")
	case asked.SaveTo != nil && reach.reads:
		return nil, saysNo(reasonChanges, "The manifest says this action only reads (reads): it keeps no file.")
	case asked.SaveTo != nil && (asked.SaveTo.Name == "" || len(asked.SaveTo.Parents) > 1):
		return nil, saysNo(reasonRequest, `saveTo takes {"name": "report.pdf", "parents": ["<a folder of the app's>"]}, the top of its place where no folder is given.`)
	case asked.SaveTo != nil && service.filesDiskLow():
		// Before the call: what it has the other side do would be done, and its answer lost.
		return nil, errDiskLow
	}
	ctx, done := appengine.Longer(ctx, carriesFor)
	defer done()
	if ends, has := ctx.Deadline(); has {
		var end context.CancelFunc
		ctx, end = context.WithDeadline(ctx, ends.Add(-carriesLeft))
		defer end()
	}
	select {
	case service.carries <- struct{}{}:
		defer func() { <-service.carries }()
	case <-time.After(carriesWait):
		return nil, saysNo(reasonBusy, "The server carries another app's file just now; try again in a moment.")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	files := run.driveRun(actor(run.app, "en").Name).files()
	large := &outbound.Large{}
	if asked.BodyFile != "" {
		file, body, err := service.bodyOf(ctx, files, asked.BodyFile)
		if err != nil {
			return nil, fileNo(err)
		}
		large.Body = body
		asked.Headers = typed(asked.Headers, file.Type)
	}
	kept := (*appfiles.File)(nil)
	if to := asked.SaveTo; to != nil {
		large.Into = func(kind string, size int64, body io.Reader) error {
			base, _, _ := mime.ParseMediaType(kind)
			if base == "application/octet-stream" {
				base = "" // the name says more
			}
			folder := ""
			if len(to.Parents) == 1 {
				folder = to.Parents[0]
			}
			made, err := service.drive.Files.PutAppFile(ctx, files, appfiles.Sent{Name: to.Name, Type: base, Size: size, Content: body}, folder)
			if err == nil {
				kept = &made
			}
			return err
		}
	}
	reach.call.Large = large
	response, err := reach.send(ctx, asked.Request)
	if err != nil {
		if no := *fileNo(err); no.Reason != reasonFailed {
			no.URL = response.URL
			return nil, &no
		}
		return nil, relayNo(err, response.URL)
	}
	if kept == nil {
		return json.Marshal(response)
	}
	answered := map[string]any{"status": response.Status, "headers": response.Headers, "url": response.URL, "tookMs": response.TookMS, "file": told(*kept)}
	if response.CertificateUntil != "" {
		answered["certificateUntil"] = response.CertificateUntil
	}
	if response.Secure != nil {
		answered["secure"] = *response.Secure
	}
	return json.Marshal(answered)
}

// bodyOf reads a file of the app's a call sends, whole: the data rules read it
// before any of it leaves.
func (service *Service) bodyOf(ctx context.Context, run appfiles.Run, id string) (appfiles.File, []byte, error) {
	file, content, err := service.drive.Files.OpenAppFile(ctx, run, id)
	if err != nil {
		return file, nil, err
	}
	defer content.Close()
	if file.Size > outbound.LargeBytes {
		return file, nil, appfiles.ErrSize
	}
	body := make([]byte, file.Size)
	if _, err := io.ReadFull(content, body); err != nil && !errors.Is(err, io.EOF) {
		return file, nil, err
	}
	return file, body, nil
}

// typed are a call's headers with the type of the file it sends, where they say none.
func typed(headers map[string]string, kind string) map[string]string {
	asked := callRequest{Header: headers}
	if kind == "" || asked.header("Content-Type") != "" {
		return headers
	}
	given := map[string]string{"Content-Type": kind}
	for name, value := range headers {
		given[name] = value
	}
	return given
}
