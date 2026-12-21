package messenger

import (
	"context"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/store"
)

// An account's new name or address reaches the messenger as soon as the
// server saves it (Service.AccountChanged): its person's profile in each of
// their organizations takes it up — the name only where they kept the
// account's own, as a call of theirs does (people.go) — and the people of
// those organizations hear it at once (user_change), as Slack's clients hear
// a profile change: the sidebar, a message's header and a member list show
// the new name without being opened again. One the messenger didn't hear of
// is taken up at the person's next call, as before.

// AccountChanged takes up an account's name and address, and says so.
func (service *Service) AccountChanged(ctx context.Context, userID string) {
	service.mu.RLock()
	methods := service.web
	service.mu.RUnlock()
	if methods != nil {
		methods.accountChanged(ctx, userID)
	}
}

// SignInsEnded has the people's open connections to the messenger ask again
// at once whether they may stay, as one of their sign-ins ended
// (realtime/asked.go).
func (service *Service) SignInsEnded(userIDs []string) {
	service.mu.RLock()
	methods := service.web
	service.mu.RUnlock()
	if methods != nil {
		methods.live.Ask(userIDs)
	}
}

func (w *web) accountChanged(ctx context.Context, userID string) {
	data := w.service.Data()
	if data == nil || w.checks.Accounts == nil {
		return
	}
	user, err := data.UserOfAccount(ctx, userID)
	if err != nil {
		return
	}
	found, err := w.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err != nil || len(found) == 0 {
		return
	}
	now := found[0]
	workspaces, err := data.MemberOf(ctx, user.PK)
	if err != nil {
		return
	}
	told := map[string]bool{}
	for _, workspace := range workspaces {
		if told[workspace.Org] {
			continue
		}
		told[workspace.Org] = true
		if err := data.Write(ctx, func(writer *store.Writer) error {
			return writer.RealName(user.PK, workspace.Org, now.Name, now.Email, w.now())
		}); err != nil {
			return
		}
		_, _ = w.personChanged(ctx, caller{data: data, user: user, workspace: workspace, workspaces: workspaces}, user.PK)
	}
	w.people.forget(userID)
}
