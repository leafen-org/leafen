package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What someone here answers in a form of another server's workflow goes
// there as that server knows it: the files they put in it are uploaded
// there first, as theirs, the run's own to take (workflows.steps.upload);
// the people they name go by the IDs that server knows them by.

// answersThere makes a form's answers, as the caller gave them here, those
// the server keeping its run takes.
func (w *web) answersThere(ctx context.Context, me caller, known store.RemoteServer, run store.RemoteRun, args map[string]any) error {
	given := map[string]any{}
	if found, err := structured(&slackapi.Call{Args: args}, "answers", &given); err != nil || !found {
		return err
	}
	told := struct {
		Form struct {
			Questions []struct{ ID, Type string } `json:"questions"`
		} `json:"form"`
	}{}
	if json.Unmarshal([]byte(run.Run), &told) != nil {
		return nil
	}
	theirs, err := me.data.TheirIDs(ctx, known.ID)
	if err != nil {
		return err
	}
	as := func(id string) string { return cmpOr(theirs[id], id) }
	for _, question := range told.Form.Questions {
		value, there := given[question.ID]
		if !there || value == nil {
			continue
		}
		list, _ := value.([]any)
		switch question.Type {
		case "user":
			if id, ok := value.(string); ok {
				given[question.ID] = as(id)
			}
		case "users":
			for at, one := range list {
				if id, ok := one.(string); ok {
					list[at] = as(id)
				}
			}
		case "files":
			if len(list) > mostFiles {
				return slackapi.Refuse("too_many_files")
			}
			for at, one := range list {
				id, _ := one.(string)
				sent, err := w.uploadThere(ctx, me, known, run.ID, id)
				if err != nil {
					return err
				}
				list[at] = sent
			}
		}
	}
	raw, err := json.Marshal(given)
	if err != nil {
		return err
	}
	args["answers"] = string(raw)
	return nil
}

// uploadThere uploads a file the caller uploaded here to the server keeping
// a run that waits for their form, as theirs: its ID there.
func (w *web) uploadThere(ctx context.Context, me caller, known store.RemoteServer, run, id string) (string, error) {
	upload, err := me.data.Upload(ctx, id)
	if err != nil || upload.User != me.user.PK || upload.StoredKey == "" {
		return "", slackapi.Refuse("file_not_found")
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return "", slackapi.Refuse("service_unavailable")
	}
	answer, err := w.askWorkflowKeeper(ctx, me, known, "workflows.steps.upload", map[string]any{"run_id": run, "filename": upload.Filename,
		"length": strconv.FormatInt(upload.Length, 10)})
	if err != nil {
		return "", err
	}
	// Only a path on that server's own address.
	place := mcpArg(answer, "upload_url")
	if !strings.HasPrefix(place, "/") || strings.HasPrefix(place, "//") {
		return "", slackapi.Refuse("remote_unreachable")
	}
	bytes, err := area.Open(ctx, upload.StoredKey)
	if err != nil {
		return "", slackapi.Refuse("file_not_found")
	}
	defer bytes.Close()
	put, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(known.Address, strings.TrimSuffix(Prefix, "/"))+place, bytes)
	if err != nil {
		return "", slackapi.Refuse("remote_unreachable")
	}
	put.ContentLength = upload.Length
	answered, err := w.clientFor(ctx, me.data, known.Address).Do(put)
	if err != nil {
		return "", slackapi.Refuse("remote_unreachable")
	}
	answered.Body.Close()
	if answered.StatusCode != http.StatusOK {
		return "", slackapi.Refuse("remote_unreachable")
	}
	return mcpArg(answer, "file_id"), nil
}

// formUpload gives someone of another server, whose form a run here waits
// for, an address to upload a file of their answer to.
func (w *web) formUpload(ctx context.Context, me caller, args map[string]any) (map[string]any, error) {
	run, err := me.data.RunByID(ctx, mcpArg(args, "run_id"))
	if errors.Is(err, store.ErrNotFound) || err == nil && (run.Status != "waiting" || run.WaitingUser != me.user.PK) {
		return nil, slackapi.Refuse("already_answered")
	} else if err != nil {
		return nil, err
	}
	return w.filesGetUploadURL(ctx, &slackapi.Call{Args: map[string]any{"filename": mcpArg(args, "filename"), "length": mcpArg(args, "length")}, As: me, Authed: true})
}
