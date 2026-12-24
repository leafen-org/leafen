package messenger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
)

// Imports run one after another, apart from what people do, and go on as
// the server starts again.

// goOn runs the imports that are to be, one after another.
func (imports *importer) goOn() {
	imports.mu.Lock()
	if imports.going != "" {
		imports.mu.Unlock()
		return
	}
	imports.going = "-"
	imports.mu.Unlock()
	defer func() {
		imports.mu.Lock()
		imports.going, imports.stop = "", nil
		imports.mu.Unlock()
	}()
	for {
		data := imports.web.service.Data()
		if data == nil {
			return
		}
		list, err := data.ImportsRunning(imports.web.loops.ctx())
		if err != nil || len(list) == 0 {
			return
		}
		ctx, stop := context.WithCancel(imports.web.loops.ctx())
		imports.mu.Lock()
		imports.going, imports.stop = list[0].ID, stop
		imports.mu.Unlock()
		imports.run(ctx, data, list[0])
		stop()
	}
}

// resume goes on with what was being brought in as the server ended, once
// the messenger's file is there.
func (imports *importer) resume() {
	for imports.web.service.Data() == nil {
		time.Sleep(2 * time.Second)
	}
	data := imports.web.service.Data()
	guard.Go("workspace exports gone on with", func() { imports.web.goOnExporting(data) })
	imports.web.goOnTakingBack(data)
	imports.goOn()
}

// run brings one import in.
func (imports *importer) run(ctx context.Context, data *store.Store, one store.Import) {
	w, plan := imports.web, importPlan{}
	err := json.Unmarshal([]byte(one.Progress), &plan)
	if err == nil {
		err = imports.begun(ctx, one, func() error { return imports.bring(ctx, data, &one, &plan) })
	}
	if ctx.Err() != nil {
		// Stopped by an administrator while the server goes on: noted so
		// here, its progress as it stands, before anything looks for what is
		// to run, so it isn't taken up again; it may be started again. The
		// server ending leaves it running, to go on as it starts again.
		if w.loops.ctx().Err() == nil {
			one.Status, one.FinishedAt = "canceled", w.now().Unix()
			_ = w.keepImport(context.WithoutCancel(ctx), data, &one, plan)
		}
		return
	}
	one.Status, one.FinishedAt = "completed", w.now().Unix()
	if err != nil {
		one.Status, plan.Error = "failed", err.Error()
	}
	_ = w.keepImport(context.WithoutCancel(ctx), data, &one, plan)
	if err == nil {
		w.dropImport(ctx, data, one)
	}
	imports.tellAll(data, one)
}

// begun brings an import in as work the server may end in (web.begun): an
// export's list of files is held whole. Named with how far the import had
// come, one that gets on between two ends isn't counted as stuck. One held
// fails, and may be started again.
func (imports *importer) begun(ctx context.Context, one store.Import, bring func() error) error {
	come := sha256.Sum256([]byte(one.Progress))
	return imports.web.begun("import", one.ID+"-"+hex.EncodeToString(come[:8]), imports.web.exportSize(ctx, one.StoredKey), bring)
}

// exportSize is how large an export kept in the server's files is, 0 where
// it can't be opened, as bringing it in then says.
func (w *web) exportSize(ctx context.Context, key string) int64 {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return 0
	}
	kept, err := area.Open(ctx, key)
	if err != nil {
		return 0
	}
	defer kept.Close()
	return kept.Size()
}

// tellAll has the workspace's screens read its channels and people anew.
func (imports *importer) tellAll(data *store.Store, one store.Import) {
	ctx := context.Background()
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	for _, workspace := range workspaces {
		if workspace.Org == one.Org {
			imports.web.sendToWorkspace(ctx, caller{data: data, workspace: workspace}, workspaceChanged(workspaceChangedEventWire{}))
		}
	}
}
