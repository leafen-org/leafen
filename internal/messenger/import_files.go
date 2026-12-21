package messenger

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// The files of an import: each put where it was as a name, its bytes then
// fetched from where Slack keeps them.

// shareOld puts a message's file where it was, its bytes to be fetched; it
// says whether the file came now.
func shareOld(writer *store.Writer, org string, file slackexport.File, conversation int64, on store.Old, carry *carrier) (int64, bool, error) {
	if file.ID == "" || file.Mode == "tombstone" || file.Mode == "hidden_by_limit" {
		return 0, false, nil
	}
	address := file.Download
	if address == "" {
		address = file.Private
	}
	if parsed, err := url.Parse(address); err != nil || parsed.Scheme != "https" {
		address = ""
	}
	user := carry.users[file.User].PK
	if user == 0 {
		user = on.User
	}
	return writer.ShareOld(store.OldFile{ID: file.ID, Org: org, Name: file.Name, Title: file.Title, Mimetype: file.Mimetype, Filetype: file.Filetype, User: user, Size: file.Size,
		CreatedAt: file.Created, URL: address, Job: on.Job}, conversation, on.TS)
}

// oldFileWait is how long a file may take to come.
const oldFileWait = 10 * time.Minute

// files fetches the files from where Slack keeps them, by the addresses the
// export gives; one that won't come stays a name.
func (imports *importer) files(ctx context.Context, data *store.Store, one *store.Import, plan *importPlan) error {
	// What an earlier run fetched stays fetched, counted as it came; what it
	// couldn't is tried again.
	brought, err := data.Counted(ctx, one.ID, store.BroughtFiles, plan.Brought)
	if err != nil {
		return err
	}
	plan.Brought, plan.Left = brought, 0
	for after := int64(0); ; {
		files, pks, err := data.Elsewhere(ctx, one.Org, after, 50)
		if err != nil || len(files) == 0 {
			return err
		}
		for at, file := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			after = pks[at]
			if err := imports.fetch(ctx, data, one.ID, file, pks[at]); err != nil {
				plan.Left++
			} else {
				plan.Brought++
			}
		}
		if err := imports.web.keepImport(ctx, data, one, *plan); err != nil {
			return err
		}
	}
}

var errNotFetched = errors.New("messenger: the file didn't come")

// slackHost says whether an address is Slack's own: what is asked there
// carries the export's word for its files, for nobody else.
func slackHost(address *url.URL) bool {
	host := strings.ToLower(address.Hostname())
	return address.Scheme == "https" && (host == "slack.com" || strings.HasSuffix(host, ".slack.com") || strings.HasSuffix(host, ".slack-edge.com") || strings.HasSuffix(host, ".slack-files.com"))
}

func (imports *importer) fetch(ctx context.Context, data *store.Store, job string, file store.OldFile, pk int64) error {
	w := imports.web
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	address, err := url.Parse(file.URL)
	if err != nil || !slackHost(address) || area == nil {
		return errNotFetched
	}
	ctx, cancel := context.WithTimeout(ctx, oldFileWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return err
	}
	client := *w.appClient
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) > 5 || !slackHost(next.URL) {
			return errNotFetched
		}
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	// A page in place of the file is Slack asking for a sign-in.
	if response.StatusCode != http.StatusOK || strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") && !strings.HasSuffix(strings.ToLower(file.Name), ".html") {
		return errNotFetched
	}
	kept, err := os.CreateTemp("", "leafen-import-*")
	if err != nil {
		return err
	}
	defer os.Remove(kept.Name())
	defer kept.Close()
	size, err := io.Copy(kept, io.LimitReader(response.Body, maxFileSize+1))
	if err != nil {
		return err
	}
	if size > maxFileSize {
		return errNotFetched
	}
	if _, err := kept.Seek(0, io.SeekStart); err != nil {
		return err
	}
	stored, err := area.Put(ctx, kept, size)
	if err != nil {
		return err
	}
	return data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.StoreOld(pk, stored.Key, size); err != nil {
			return err
		}
		return writer.CountBrought(job, store.BroughtFiles, 1)
	})
}
