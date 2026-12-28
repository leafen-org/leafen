package app

import (
	"context"
	"encoding/json"
	"net/url"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// serviceStillUsed is account.Checks.StillUsed: the services an account uses
// and may open, the pages' by the rule their line of the server's services
// counts people by, and where a page is shared with it; the others' each by
// its own word (Service.Uses). Whoever asks is told of the services alone,
// and the server's administrator where the account is deactivated for all of
// them (administrator_account_state.go), which no administrator does to the
// server's owner.
func serviceStillUsed(ctx context.Context, app core.App, by account.Identity, userID string) (account.StillUsed, error) {
	still := account.StillUsed{}
	if by.App.ID != "" || userID == "" || userID == by.UserID {
		return still, nil
	}
	may, err := accountMayAct(app, userID)
	if err != nil || !may {
		return still, err
	}
	pages, err := accountUsesPages(app, userID)
	if err != nil {
		return still, err
	}
	if pages {
		still.Services = append(still.Services, account.UsedService{Name: account.AppPages, Called: pagesNameFor(ctx, app, by.UserID)})
	}
	for _, service := range servicesOn() {
		if service.Uses == nil || !serviceAnswers(ctx, service) {
			continue
		}
		uses, err := answerInTime(ctx, func(ctx context.Context) (bool, error) { return service.Uses(ctx, userID) })
		if err != nil {
			logDurableJobDiagnostic(app, errorCodeAdministratorReadFailed, newDiagnosticReference(), "", "service_accounts.uses", service.Name, err)
			continue
		}
		if uses {
			still.Services = append(still.Services, account.UsedService{Name: service.Name, Called: serviceNameFor(ctx, app, service.Name, by.UserID)})
		}
	}
	if len(still.Services) == 0 {
		return still, nil
	}
	if still.Administers, err = isAdministrator(app, by.UserID); err != nil || !still.Administers {
		return still, err
	}
	owner, err := serverOwner(app)
	if err != nil {
		return still, err
	}
	if userID != owner {
		still.Account = "/server/users?" + url.Values{"account": {userID}}.Encode()
	}
	return still, nil
}

// accountUsesPages says whether an account is one of the pages' people
// (pagePersonLinkedSQL) or a guest a page is shared with (guestSharesSQL).
func accountUsesPages(app core.App, userID string) (bool, error) {
	accounts, err := json.Marshal([]string{userID})
	if err != nil {
		return false, err
	}
	var uses bool
	err = app.DB().NewQuery(guestSharesSQL(administratorAccountSharesSQL) + `
		SELECT ` + pagePersonLinkedSQL("{:user}", "''", "''") + ` OR EXISTS (SELECT 1 FROM [[guest_share]] WHERE [[guest_share]].[[account_id]] = {:user})`).
		Bind(dbx.Params{"accounts": string(accounts), "user": userID}).Row(&uses)
	return uses, err
}
