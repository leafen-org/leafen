package app

import (
	"encoding/json"
	"reflect"
)

// myTaskPageKeys are what "내 작업" keeps for itself as a page — its lock, its
// star among the sidebar's favorites and its cover — in the settings of its
// first view, whichever that is.
var myTaskPageKeys = []string{"viewsLocked", "myTasksFavorite", "myTasksCover", "myTasksCoverPosition"}

type myTaskFirstView struct {
	ID     string         `json:"id"`
	Config map[string]any `json:"config"`
}

func readMyTaskView(raw json.RawMessage) myTaskFirstView {
	view := myTaskFirstView{}
	_ = json.Unmarshal(raw, &view)
	return view
}

// withMyTaskPageKept gives the views to keep with what the page keeps for
// itself going on from the kept ones' first view to the one that is first
// now, where that is another: the first was taken away, or moved. What the
// new first view says anew stands — null is none of it — and what it leaves
// out, or says as it did beside the first, where it was no word of the
// page's, is the page's as it was. Taken away alone, the first view took the
// star, the lock and the cover, its file too, with it (2026-12-13).
func withMyTaskPageKept(kept, given []json.RawMessage) ([]json.RawMessage, error) {
	if len(kept) == 0 || len(given) == 0 {
		return given, nil
	}
	was, now := readMyTaskView(kept[0]), readMyTaskView(given[0])
	if was.ID == now.ID {
		return given, nil
	}
	beside := myTaskFirstView{}
	for _, raw := range kept[1:] {
		if view := readMyTaskView(raw); view.ID == now.ID {
			beside = view
			break
		}
	}
	fields, config := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	if err := json.Unmarshal(given[0], &fields); err != nil {
		return nil, err
	}
	if len(fields["config"]) > 0 {
		if err := json.Unmarshal(fields["config"], &config); err != nil {
			return nil, err
		}
	}
	if config == nil {
		config = map[string]json.RawMessage{}
	}
	for _, key := range myTaskPageKeys {
		value, said := now.Config[key]
		if before, had := beside.Config[key]; !said || (had && reflect.DeepEqual(value, before)) {
			value = was.Config[key]
		}
		delete(config, key)
		if value == nil {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		config[key] = encoded
	}
	first, err := withMyTaskViewConfig(fields, config)
	if err != nil {
		return nil, err
	}
	return append([]json.RawMessage{first}, given[1:]...), nil
}

// withMyTaskViewConfig writes a view with these settings, last among its
// fields as the app writes them, which tells two lists apart by their text.
func withMyTaskViewConfig(fields, config map[string]json.RawMessage) (json.RawMessage, error) {
	delete(fields, "config")
	own, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	settings, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(string(own[:len(own)-1]) + `,"config":` + string(settings) + `}`), nil
}
