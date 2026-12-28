package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
)

// The webhooks people give an app to send to: an address another service made
// for a channel or a flow of theirs, which the app's maker can't know. Its
// manifest asks for the lists alone (network.hooks); an address is entered in
// a window Leafen draws over the app's screen, by a person signed in there,
// and the app hears its ID, the name they gave it and its host.
//
// That is what keeps an app from sending what it knows where it likes: it has
// no function that takes an address, so none is ever its own doing, and it
// can't show the person's back to anyone, the address being its own secret.
// It is kept sealed as a credential is, and Leafen says no more of it than its
// host: not in a record, a refusal or a window, its own person's either.
//
// Who may give one: anyone who uses the app, or the server's administrators
// alone where one said so (hook_policy). It stands by whoever gave it, as an
// invite link does by its maker: once they may use the app no more, nothing is
// sent there. What is said of it is in the window of what the app does, to
// everyone who uses the app, and in Server admin › Apps.

const (
	// hooksDoor is the part by its name (doors.go), and reachesHooks its name
	// among what a guest's run may call (guestAction.Reaches).
	hooksDoor    = "network.hooks"
	reachesHooks = "hooks"
	// maxHookLists is how many lists a manifest asks for, hooksHeld how many
	// addresses one holds where it gives no number and mostHooksHeld at most.
	maxHookLists  = 10
	hooksHeld     = 20
	mostHooksHeld = 100
	hookNameRunes = 60
	// hookRefused says the other service has no such webhook any more (404, 410).
	hookRefused = "refused"
)

// Why nothing is sent to an address now, beside hookRefused, as the windows are told it.
const (
	hookLeft    = "left"    // whoever gave it uses the app no more
	hookUnread  = "unread"  // it was sealed under another server's key
	hookResting = "resting" // it failed too often, and is left alone a while
)

// hookList is a list of addresses an app asks its people for.
type hookList struct {
	Key  string            `json:"key"`
	Name map[string]string `json:"name"`
	Help map[string]string `json:"help,omitempty"`
	// Max is how many addresses it holds, hooksHeld where it isn't said.
	Max int `json:"max,omitzero"`
}

func (list hookList) holds() int {
	if list.Max == 0 {
		return hooksHeld
	}
	return list.Max
}

func (manifest Manifest) checkHookLists() error {
	lists := partOf(manifest.Network).Hooks
	if len(lists) > maxHookLists {
		return fmt.Errorf("network.hooks may ask for at most %d lists", maxHookLists)
	}
	for index, list := range lists {
		if !seatKeyPattern.MatchString(list.Key) || slices.ContainsFunc(lists[:index], func(other hookList) bool { return other.Key == list.Key }) {
			return fmt.Errorf("network.hooks key %q is invalid or repeated", list.Key)
		}
		if err := checkNames("network.hooks "+list.Key, list.Name); err != nil {
			return err
		}
		if list.Max < 0 || list.Max > mostHooksHeld {
			return fmt.Errorf("network.hooks %q max must be 1–%d", list.Key, mostHooksHeld)
		}
	}
	return nil
}

// hookList is one of the app's lists, false for one it doesn't ask for.
func (manifest Manifest) hookList(key string) (hookList, bool) {
	lists := partOf(manifest.Network).Hooks
	at := slices.IndexFunc(lists, func(list hookList) bool { return list.Key == key })
	if at < 0 {
		return hookList{}, false
	}
	return lists[at], true
}

// hookAddress is an address as it is kept.
type hookAddress struct {
	ID, Key, By, Name, Host, Sealed string
	Added, Greeted, Used            string
	Failures                        int
	Stopped, Rests                  string
}

const hookColumns = `id, key, user_id, name, host, sealed, added_at, greeted_at, used_at, failures, stopped, rests_until`

func (hook *hookAddress) fields() []any {
	return []any{&hook.ID, &hook.Key, &hook.By, &hook.Name, &hook.Host, &hook.Sealed, &hook.Added, &hook.Greeted, &hook.Used, &hook.Failures, &hook.Stopped, &hook.Rests}
}

var errHookNotFound = errors.New("the app has no such webhook")

// hookNamed is one of an app's addresses by its ID, errHookNotFound for none.
func (service *Service) hookNamed(ctx context.Context, appID, id string) (hookAddress, error) {
	hook := hookAddress{}
	err := service.records().QueryRowContext(ctx, `SELECT `+hookColumns+` FROM hook_addresses WHERE app_id = ? AND id = ?`, appID, id).Scan(hook.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return hook, errHookNotFound
	}
	return hook, err
}

// hooksKept are an app's addresses, the first given first.
func (service *Service) hooksKept(ctx context.Context, appID string) ([]hookAddress, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT `+hookColumns+` FROM hook_addresses WHERE app_id = ? ORDER BY rowid`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	kept := []hookAddress{}
	for rows.Next() {
		hook := hookAddress{}
		if err := rows.Scan(hook.fields()...); err != nil {
			return nil, err
		}
		kept = append(kept, hook)
	}
	return kept, rows.Err()
}

// opened is the address itself, false for one this server's key doesn't open.
func (service *Service) opened(hook hookAddress) (string, bool) {
	if service.checks.Unseal == nil {
		return "", false
	}
	address, err := service.checks.Unseal(hook.Sealed)
	return address, err == nil && address != ""
}

// rests is how long nothing is sent to an address yet, nothing for one that isn't left alone.
func (hook hookAddress) rests(now time.Time) time.Duration {
	until, err := time.Parse(time.RFC3339, hook.Rests)
	if err != nil {
		return 0
	}
	return max(until.Sub(now), 0)
}

// administratorsAlone says the app takes addresses from the server's administrators alone.
func (service *Service) administratorsAlone(ctx context.Context, appID string) (bool, error) {
	alone := false
	err := service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM hook_policy WHERE app_id = ? AND administrators = 1)`, appID).Scan(&alone)
	return alone, err
}

// hookAddressView is an address as a window shows it: to whoever uses the app, and to its administrator.
type hookAddressView struct {
	ID string `json:"id"`
	// List is what the app calls the list it is in, "" for one this version asks for no more.
	List string `json:"list,omitempty"`
	Name string `json:"name"`
	Host string `json:"host"`
	// By is who gave it by the name they go by now, and Mine says it is the one who asks.
	By   string `json:"by,omitempty"`
	Mine bool   `json:"mine,omitempty"`
	// Added is when they did, Greeted when Leafen said there whose it is, and Used when something was last taken there.
	Added   string `json:"added"`
	Greeted string `json:"greeted,omitempty"`
	Used    string `json:"used,omitempty"`
	// Stopped is why nothing is sent there now, "" while it is, and Until till when for one that rests.
	Stopped string `json:"stopped,omitempty"`
	Until   string `json:"until,omitempty"`
}

// hooksViewed are an app's addresses as they are shown to a person.
func (service *Service) hooksViewed(ctx context.Context, app *installed, userID, language string) ([]hookAddressView, error) {
	kept, err := service.hooksKept(ctx, app.manifest.ID)
	if err != nil || len(kept) == 0 {
		return []hookAddressView{}, err
	}
	people := []string{}
	for _, hook := range kept {
		people = append(people, hook.By)
	}
	slices.Sort(people)
	people = slices.Compact(people)
	found, err := service.accountsNamed(ctx, people)
	if err != nil {
		return nil, err
	}
	stays := map[string]bool{}
	for _, person := range people {
		if stays[person], err = service.mayStay(ctx, app, person); err != nil {
			return nil, err
		}
	}
	views := []hookAddressView{}
	for _, hook := range kept {
		view := hookAddressView{ID: hook.ID, Name: hook.Name, Host: hook.Host, Mine: hook.By == userID, Added: hook.Added, Greeted: hook.Greeted, Used: hook.Used, Stopped: hook.Stopped}
		if list, asked := app.whole.hookList(hook.Key); asked {
			view.List = oneLine(nameIn(list.Name, language))
		}
		if who, there := found[hook.By]; there {
			view.By = goesBy(who)
		}
		_, reads := service.opened(hook)
		switch {
		case view.Stopped != "":
		case !stays[hook.By]:
			view.Stopped = hookLeft
		case !reads:
			view.Stopped = hookUnread
		case hook.Failures >= hookFailures && hook.rests(appNow()) > 0:
			view.Stopped, view.Until = hookResting, hook.Rests
		}
		views = append(views, view)
	}
	return views, nil
}

// hooksOverview is what the administrator sees of an app's addresses, nil for
// an app that asks for none and has none of a version that did.
type hooksOverview struct {
	// Administrators says they alone give any.
	Administrators bool              `json:"administrators"`
	Lists          []string          `json:"lists"`
	Addresses      []hookAddressView `json:"addresses"`
}

func (service *Service) hooksOverviewed(ctx context.Context, app *installed, userID, language string) (*hooksOverview, error) {
	view := &hooksOverview{Lists: []string{}}
	for _, list := range partOf(app.whole.Network).Hooks {
		view.Lists = append(view.Lists, oneLine(nameIn(list.Name, language)))
	}
	hooks, err := service.hooksViewed(ctx, app, userID, language)
	if err != nil || len(view.Lists)+len(hooks) == 0 {
		return nil, err
	}
	view.Addresses = hooks
	view.Administrators, err = service.administratorsAlone(ctx, app.manifest.ID)
	return view, err
}

// keepHook keeps an address in one of an app's lists, by a new ID or in place
// of the one that has it, as long as the list holds no more than it may.
func (service *Service) keepHook(ctx context.Context, app *installed, list hookList, hook hookAddress, anew bool) (full bool, err error) {
	tx, err := service.records().BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if anew {
		held := 0
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM hook_addresses WHERE app_id = ? AND key = ?`, app.manifest.ID, list.Key).Scan(&held); err != nil {
			return false, err
		}
		if held >= list.holds() {
			return true, nil
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO hook_addresses (app_id, `+hookColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '', 0, '', '')`,
			app.manifest.ID, hook.ID, list.Key, hook.By, hook.Name, hook.Host, hook.Sealed, hook.Added, hook.Greeted)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE hook_addresses SET name = ?, host = ?, sealed = ?, added_at = ?, greeted_at = ?, used_at = ?, failures = ?, stopped = ?, rests_until = ?
			WHERE id = ? AND app_id = ? AND user_id = ?`, hook.Name, hook.Host, hook.Sealed, hook.Added, hook.Greeted, hook.Used, hook.Failures, hook.Stopped, hook.Rests,
			hook.ID, app.manifest.ID, hook.By)
	}
	if err != nil {
		return false, err
	}
	return false, tx.Commit()
}

// notedHook keeps the line of an address given, changed or taken back: by the
// name its person gave it and its host, never the address.
func (service *Service) notedHook(ctx context.Context, by string, app *installed, hook hookAddress, before, now bool) {
	service.notedGiven(ctx, by, account.AppHookAddress, app, []map[string]string{{"en": hook.Name}, {"en": hook.Host}}, before, now)
}

// asked is an address as the app is told of it: what to call it by, and its
// host, which says what kind of message is taken there.
func (hook hookAddress) asked() json.RawMessage {
	told, _ := json.Marshal(map[string]string{"id": hook.ID, "name": hook.Name, "host": hook.Host})
	return told
}
