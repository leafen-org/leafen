package platform

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/outbound"
)

// What people with no account do in an app beside being in its rooms (the
// manifest's guests.actions and guests.files): the actions named, and no
// other. One with byAddress is open to whoever has the app's address or an
// invite link to a room; one without, to those who came by a link the app made
// them (leafen_guest_link).

const (
	maxGuestActions = 50
	// guestActionsPerMinute is how often one visit runs an action in a minute
	// where the manifest gives no number, and mostGuestActionsPerMinute the most it may give.
	guestActionsPerMinute     = 60
	mostGuestActionsPerMinute = 600
	// maxSameSeconds is how long the same question is given the same answer at most.
	maxSameSeconds = 300
	// maxGuestFileMB is how large a file they put in may be at most.
	maxGuestFileMB = 1024
)

// guestAction is an action people with no account may run.
type guestAction struct {
	Action string `json:"action"`
	// ByAddress opens it to those with no link of their own.
	ByAddress bool `json:"byAddress,omitzero"`
	// Name says what it does, by language, for the administrator who lets them in.
	Name map[string]string `json:"name"`
	// PerMinute is how often one visit runs it in a minute.
	PerMinute int `json:"perMinute,omitzero"`
	// Same is for how many seconds the same input is given the same answer, in
	// an action that only reads; such a run isn't told which guest asked.
	Same int `json:"same,omitzero"`
	// Reaches are those of network.relay its runs may call, and "hooks" the
	// webhooks people gave the app (hook_send.go).
	Reaches []string `json:"reaches,omitempty"`
}

// guestFiles is what people with no account may put in the app's files.
type guestFiles struct {
	// Megabytes is how large one is at most, and Total how much of the
	// app's place theirs take together, such as "2GB".
	Megabytes int    `json:"megabytes"`
	Total     string `json:"total"`
}

var totalPattern = regexp.MustCompile(`^([1-9][0-9]{0,4})(MB|GB)$`)

// totalBytes is a size as the manifest writes it, 0 for one it doesn't.
func totalBytes(size string) int64 {
	parts := totalPattern.FindStringSubmatch(size)
	if parts == nil {
		return 0
	}
	number, _ := strconv.ParseInt(parts[1], 10, 64)
	if parts[2] == "GB" {
		return number << 30
	}
	return number << 20
}

func (manifest Manifest) checkGuestActions() error {
	guests := partOf(manifest.Guests)
	if len(guests.Actions) > maxGuestActions {
		return fmt.Errorf("guests.actions may name at most %d", maxGuestActions)
	}
	for index, each := range guests.Actions {
		where := "guests.actions " + each.Action
		if !slices.Contains(manifest.Actions, each.Action) || slices.ContainsFunc(guests.Actions[:index], func(other guestAction) bool { return other.Action == each.Action }) {
			return fmt.Errorf("guests.actions %q must be one of the actions, given once", each.Action)
		}
		if err := checkNames(where, each.Name); err != nil {
			return err
		}
		switch {
		case each.ByAddress && !guests.ByAddress && manifest.Realtime == nil:
			return fmt.Errorf("%s is byAddress, and no one comes by the app's address: guests.byAddress lets them", where)
		case each.PerMinute < 0 || each.PerMinute > mostGuestActionsPerMinute:
			return fmt.Errorf("%s perMinute must be 1–%d", where, mostGuestActionsPerMinute)
		case each.Same < 0 || each.Same > maxSameSeconds:
			return fmt.Errorf("%s same must be 1–%d seconds", where, maxSameSeconds)
		case each.Same > 0 && !manifest.actionReads(each.Action):
			return fmt.Errorf("%s gives the same answer again (same) only where it changes nothing: name it in reads", where)
		}
		if err := manifest.checkReaches(where, each.Reaches); err != nil {
			return err
		}
	}
	if files := guests.Files; files != nil {
		switch {
		case manifest.Files == nil:
			return errors.New("guests.files are kept among the app's own files, which the manifest doesn't ask for (files)")
		case len(guests.Actions) == 0:
			return errors.New("guests.files are kept by an action the guest runs, and guests.actions names none")
		case files.Megabytes < 1 || files.Megabytes > maxGuestFileMB:
			return fmt.Errorf("guests.files.megabytes must be 1–%d", maxGuestFileMB)
		case totalBytes(files.Total) < int64(files.Megabytes)<<20:
			return errors.New(`guests.files.total must be a size such as "2GB" or "500MB", no smaller than one file`)
		}
	}
	return nil
}

// checkReaches holds the addresses named beside an action people with no
// account set going to those of the relay, as the relay writes them.
func (manifest Manifest) checkReaches(where string, reaches []string) error {
	relays := partOf(manifest.Network).Relay
	for index, address := range reaches {
		if address == reachesHooks {
			if len(partOf(manifest.Network).Hooks) == 0 {
				return fmt.Errorf("%s reaches %q, the webhooks people give the app, and network.hooks asks for none", where, address)
			}
			if slices.Contains(reaches[:index], address) {
				return fmt.Errorf("%s reaches %q twice", where, address)
			}
			continue
		}
		if key, named := outbound.SettingName(address); named && manifest.setting(key).Type == settingAddresses {
			return fmt.Errorf("%s reaches %q, a list the administrator keeps: what people with no account set going reaches no address of one", where, address)
		}
		if !slices.ContainsFunc(relays, func(entry relayEntry) bool { return entry.URL == address }) {
			return fmt.Errorf("%s reaches %q, which isn't one of network.relay's addresses as written there", where, address)
		}
		if slices.Contains(reaches[:index], address) {
			return fmt.Errorf("%s reaches %q twice", where, address)
		}
	}
	return nil
}

// guestActView is an action people with no account may run, as the
// administrator reads of it before they let them in: Address says anyone with
// the app's address may, and not only who came by a link.
type guestActView struct {
	Name    string `json:"name"`
	Address bool   `json:"address,omitempty"`
}

func (guests guestsPart) shown(language string) []guestActView {
	shown := []guestActView{}
	for _, each := range guests.Actions {
		shown = append(shown, guestActView{Name: oneLine(nameIn(each.Name, language)), Address: each.ByAddress})
	}
	return shown
}

// guestAction is an action among those people with no account may run, false for one they may not.
func (manifest Manifest) guestAction(action string) (guestAction, bool) {
	actions := partOf(manifest.Guests).Actions
	at := slices.IndexFunc(actions, func(each guestAction) bool { return each.Action == action })
	if at < 0 {
		return guestAction{}, false
	}
	return actions[at], true
}
