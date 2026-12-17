package v3

import (
	"context"

	"leafen.org/leafen/internal/account"
)

// Renamed keeps a member's name as their account has it now (join keeps it
// at each of their calls); an account the drive never saw is left alone.
func (api *API) Renamed(ctx context.Context, userID string) {
	if api.checks.Accounts == nil {
		return
	}
	found, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err != nil || len(found) == 0 || found[0].Name == "" {
		return
	}
	_, _ = api.store.DB().ExecContext(ctx, `UPDATE members SET display_name = ? WHERE user_id = ? AND display_name != ?`, found[0].Name, userID, found[0].Name)
}
