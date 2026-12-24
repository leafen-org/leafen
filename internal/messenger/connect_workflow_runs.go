package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// How a run of another server's workflow stands for someone here is that
// server's to tell (workflow.run), and is kept here as their screens show
// it: what runObject says of a run (runWire), its form among it, and nothing
// else of what it sends, at most mostToldRun once written. Each person keeps the
// latest of each server's (store.MostRemoteRuns), and none that server
// hasn't told of for remoteRunKept.

const (
	// mostToldRun is the most a run told by another server is, written as
	// it is kept: a form of the most questions, each with its choices.
	mostToldRun = 128 << 10
	// remoteRunKept is how long a run of another server's is kept here
	// while that server tells nothing of it: as long as a run's line stays
	// in its workflow's log.
	remoteRunKept = runLife
)

// runStatuses are those a run may be in.
var runStatuses = map[string]bool{"running": true, "waiting": true, "completed": true, "failed": true, "canceled": true}

// tellOutsiders tells the servers of those of other organizations a run is
// with how it stands, as their screens are told here (workflow.run): sent
// in order with what else goes to each, until taken.
func (w *web) tellOutsiders(ctx context.Context, data *store.Store, object runWire, people ...int64) {
	told := map[int64]bool{}
	for _, pk := range people {
		if pk == 0 || told[pk] {
			continue
		}
		told[pk] = true
		// Each one's own server: one met through a third is told at theirs.
		server, theirs, err := data.HomeOf(ctx, pk)
		if err != nil {
			continue
		}
		w.outbox.put(serverTarget+server, map[string]any{"op": "workflow.run", "person": theirs, "event": map[string]any{"run": object}})
		w.federation.send(server)
	}
}

// forgetRemoteRuns lets go of the runs of other servers' workflows that
// their servers told nothing of for remoteRunKept.
func (w *web) forgetRemoteRuns(ctx context.Context) {
	if data := w.service.Data(); data != nil {
		_ = data.Write(ctx, func(writer *store.Writer) error { return writer.ForgetRemoteRuns(w.now().Add(-remoteRunKept)) })
	}
}

// takeWorkflowRun is how a run of a server's stands for someone here: kept,
// and told their screens. Only one they asked of that server is taken, and
// only as a run is: one of another shape, or larger, is refused.
func (w *web) takeWorkflowRun(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Person string `json:"person"`
		Event  struct {
			Run *runWire `json:"run"`
		} `json:"event"`
	}
	if err := json.Unmarshal(body, &told); err != nil || told.Event.Run == nil || !runStatuses[told.Event.Run.Status] ||
		told.Event.Run.Form != nil && len(told.Event.Run.Form.Questions) > workflowdoc.MostQuestions {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	run, server := told.Event.Run, "S"+strings.ToUpper(fingerprint(key))
	// Of what a run's record holds, what runObject says: no picture, whose
	// address its screens would read as this server's, nor its log's lines.
	run.Server, run.Image, run.How, run.User, run.Log = server, nil, nil, "", nil
	kept, err := json.Marshal(run)
	if err != nil {
		return nil, err
	}
	if len(kept) > mostToldRun {
		return nil, slackapi.Refuse("too_large")
	}
	pk, kind, err := data.UserPK(ctx, told.Person)
	if err != nil || kind == "remote" || kind == "bot" {
		return map[string]any{}, nil
	}
	known, err := data.RemoteRunByID(ctx, run.ID)
	switch {
	case errors.Is(err, store.ErrNotFound) && w.sentWords.was(wordOf(0, pk, "workflow", server), w.now()):
		err = data.Write(ctx, func(writer *store.Writer) error { return writer.NoteRemoteRun(run.ID, server, pk, w.now()) })
	case err == nil && (known.Server != server || known.User != pk):
		return map[string]any{}, nil
	}
	if err != nil {
		return map[string]any{}, nil
	}
	waiting := run.Status == "waiting" && run.Form != nil
	// One that ended is told, and let go of.
	if err := data.Write(ctx, func(writer *store.Writer) error {
		if run.Status != "running" && run.Status != "waiting" {
			return writer.ForgetRemoteRun(run.ID)
		}
		return writer.TellRemoteRun(run.ID, string(kept), waiting, w.now())
	}); err != nil {
		return nil, err
	}
	if accounts, err := data.AccountsOf(ctx, []int64{pk}); err == nil {
		to := []string{}
		for _, account := range accounts {
			to = append(to, account)
		}
		w.live.Send(to, runTold(*run))
	}
	return map[string]any{}, nil
}

// cancelElsewhere ends a run of another server's workflow whose form the
// caller closed, there, as closing one of this server's does: that server
// then tells how it stands.
func (w *web) cancelElsewhere(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
	if _, within := call.As.(caller); within {
		return nil, false, nil
	}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, true, err
	}
	id := arg(call, "run_id")
	if _, err := me.data.RunByID(ctx, id); !errors.Is(err, store.ErrNotFound) {
		return nil, false, nil
	}
	run, err := me.data.RemoteRunByID(ctx, id)
	if err != nil || run.User != me.user.PK {
		return nil, false, nil
	}
	known, err := me.data.RemoteServerByID(ctx, run.Server)
	if err != nil || !known.Connected() {
		return nil, true, slackapi.Refuse("remote_unreachable")
	}
	answer, err := w.askWorkflowKeeper(ctx, me, known, workflowsRunsCancelMethod, map[string]any{"run_id": id})
	w.settleRemoteRun(ctx, me, run, err)
	return answer, true, err
}
