package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// withMyTaskSourceMaking gives each picked source the person may add to what
// a task made in it shows once the server has it, so the page draws a task
// it makes on its device that way from the start (myTaskMadeHere.ts): what
// it is called while it has no title (databaseUntitledRowName) and its
// database's properties as the person reads them (myTaskSourceProperties),
// which the task's page shows with its head and body, and whether only they
// open its page (myTaskSourceOnlyReader), its row's lock. A task starts with no
// template (createMyTask). 2026-11-25: a task made in a source this device
// had not opened showed "새 작업" until a read after the server had made it,
// and its page's properties 60–100 ms after its body.
func withMyTaskSourceMaking(ctx context.Context, app core.App, readerID string, sources []databaseMyTaskSourceWire) error {
	for index := range sources {
		if !sources[index].CanEdit {
			continue
		}
		properties, err := myTaskSourceProperties(app, readerID, sources[index])
		if err != nil {
			return err
		}
		sources[index].Properties = properties
		if sources[index].OnlyReader, err = myTaskSourceOnlyReader(ctx, app, readerID, sources[index].PageID); err != nil {
			return err
		}
		if sources[index].UntitledName, err = databaseUntitledRowNameFor(ctx, app, readerID, sources[index].DataSourceID); err != nil {
			return err
		}
	}
	return nil
}
