package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// A service that keeps a person's name or address beside its people — the
// messenger's profiles — is told when the account's change, once saved,
// whatever changed them: the person's settings, their organization's managed
// users or SCIM, an administrator, a proven address put in place of another
// (Service.AccountChanged). It is told apart from the write, which never waits
// on it, and only so long as a service is asked anything; one that didn't hear
// takes the change up when the person next comes to it.

// registerServiceAccountChangeHooks tells the mounted services of every
// change of an account's name or address.
func registerServiceAccountChangeHooks(app core.App) {
	app.OnRecordAfterUpdateSuccess("users").Bind(&hook.Handler[*core.RecordEvent]{
		Id: "leafen-service-account-change",
		Func: func(event *core.RecordEvent) error {
			before := event.Record.Original()
			if before.GetString("name") != event.Record.GetString("name") || before.Email() != event.Record.Email() {
				tellServicesAccountChanged(event.App, event.Record.Id)
			}
			return event.Next()
		},
	})
}

// tellServicesAccountChanged tells each mounted service that listens that
// the account changed, each on its own, a defect or a wait in one holding
// back none other.
func tellServicesAccountChanged(app core.App, userID string) {
	// A service off now is told when it is on again (service_switch_waits.go).
	serviceAccountNews.RLock()
	on := servicesHearing(app)
	waitAccountChanged(app, userID)
	serviceAccountNews.RUnlock()
	for _, service := range on {
		if service.AccountChanged == nil {
			continue
		}
		go func() {
			_, err := answerInTime(context.Background(), func(ctx context.Context) (bool, error) {
				service.AccountChanged(ctx, userID)
				return true, nil
			})
			if err != nil {
				app.Logger().Warn("leafen: a service keeps an account's old name or address until its person comes again",
					"service", service.Name, "error", err)
			}
		}()
	}
}
