package messenger

import (
	"context"
	"encoding/json"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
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
	imports.web.goOnTakingBack(imports.web.service.Data())
	imports.goOn()
}

// run brings one import in.
func (imports *importer) run(ctx context.Context, data *store.Store, one store.Import) {
	w, plan := imports.web, importPlan{}
	err := json.Unmarshal([]byte(one.Progress), &plan)
	if err == nil {
		err = imports.bring(ctx, data, &one, &plan)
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

// tellAll has the workspace's screens read its channels and people anew.
func (imports *importer) tellAll(data *store.Store, one store.Import) {
	ctx := context.Background()
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	for _, workspace := range workspaces {
		if workspace.Org == one.Org {
			imports.web.sendToWorkspace(ctx, caller{data: data, workspace: workspace}, realtime.Event{"type": "workspace_changed"})
		}
	}
}
