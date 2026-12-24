package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// How a workspace is made its own (the customize page): the three reactions one
// press on a message gives, and the five statuses suggested. team.prefs.get
// reads them, admin.customize.set sets them, and every screen hears of it
// (team_pref_change).

const (
	quickReactionsKey = "quick_reactions"
	statusPresetsKey  = "custom_status_presets"
)

// quickReactions are the three a workspace starts with.
var quickReactions = []string{"white_check_mark", "eyes", "raised_hands"}

// presetLasts are how long a suggested status may last.
var presetLasts = []string{"no_expiration", "thirty_minutes", "one_hour", "four_hours", "all_day", "this_week"}

// customized are a workspace's own, or those it began with where it set none.
func customized(ctx context.Context, data *store.Store, workspace string) ([]string, [][4]string, error) {
	quick, presets := quickReactions, statusPresets
	began, err := data.WorkspaceSetting(ctx, workspace, store.FirstLists)
	if err != nil {
		return nil, nil, err
	}
	if began == "" {
		presets = earlierStatusPresets
	}
	kept, err := data.WorkspaceSetting(ctx, workspace, quickReactionsKey)
	if err != nil {
		return nil, nil, err
	}
	if kept != "" {
		quick = nil
		if err := json.Unmarshal([]byte(kept), &quick); err != nil {
			return nil, nil, err
		}
	}
	if kept, err = data.WorkspaceSetting(ctx, workspace, statusPresetsKey); err != nil {
		return nil, nil, err
	}
	if kept != "" {
		presets = nil
		if err := json.Unmarshal([]byte(kept), &presets); err != nil {
			return nil, nil, err
		}
	}
	return quick, presets, nil
}

func (w *web) teamPrefsGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	quick, presets, err := customized(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	shown, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	// Whether its people may make a file's link for anyone, by the Web API's
	// name; how names, emails and pronouns show.
	prefs := shown.shownToMembers()
	if prefs.FirstLists, err = me.data.WorkspaceSetting(ctx, me.workspace.ID, store.FirstLists); err != nil {
		return nil, err
	}
	prefs.QuickReactions, prefs.CustomStatusPresets, prefs.DisallowPublicFileURLs = quick, presets, !set.PublicFiles
	return slackapi.Answer(teamPrefsAnswer{Prefs: prefs}), nil
}

// teamPrefChanged tells the workspace's screens that one of what they
// follow of it changed (team_pref_change): by its name, with what it is now
// where they take it as it is (nil, none — they read it anew).
func teamPrefChanged(name string, value any) realtime.Event {
	return realtime.Event(slackapi.Fields(teamPrefChangeEventWire{Type: teamPrefChangeEvent, Name: name, Value: value}))
}

func (w *web) customizeSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	set := map[string]any{}
	if _, given := call.Args[quickReactionsKey]; given {
		names, err := names(call, quickReactionsKey)
		if err != nil || len(names) != 3 || slices.ContainsFunc(names, func(one string) bool { return !emojiRule.MatchString(one) }) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		set[quickReactionsKey] = names
	}
	if _, given := call.Args[statusPresetsKey]; given {
		presets := [][4]string{}
		if _, err := structured(call, statusPresetsKey, &presets); err != nil || len(presets) > 5 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		for at, one := range presets {
			emoji, words := strings.Trim(one[0], ":"), strings.TrimSpace(one[1])
			if words == "" || utf8.RuneCountInString(words) > 100 || !emojiRule.MatchString(emoji) || !slices.Contains(presetLasts, one[3]) {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			// One of the first ones' words is read in each person's language.
			presets[at] = [4]string{":" + emoji + ":", words, canonicalStatus(one[2]), one[3]}
		}
		set[statusPresetsKey] = presets
	}
	if len(set) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for key, value := range set {
			kept, err := json.Marshal(value)
			if err != nil {
				return err
			}
			if err := writer.SetWorkspaceSetting(me.workspace.ID, key, string(kept)); err != nil {
				return err
			}
		}
		return w.audit(writer, me, "workspace_customized", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, nil)
	}); err != nil {
		return nil, err
	}
	for key, value := range set {
		w.sendToWorkspace(ctx, me, teamPrefChanged(key, value))
	}
	return slackapi.Result{}, nil
}
