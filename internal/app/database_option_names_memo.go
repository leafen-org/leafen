package app

import (
	"encoding/json"
	"sync"
)

// databaseOptionNamesMemo keeps the names of the options a few properties'
// settings list, for work that reads cell after cell of one: the versions and
// the search text of rows written together read each cell's option by its
// name, and a list of two thousand options was taken apart again for each of
// their rows.
type databaseOptionNamesMemo struct {
	mutex sync.Mutex
	kept  [8]databaseOptionNames
	next  int
}

type databaseOptionNames struct {
	config string
	names  map[string]string
}

var databaseOptionNamesRead databaseOptionNamesMemo

// databaseOptionNamesOf is the name of each option a property's settings
// list, by its ID; it is only read.
func databaseOptionNamesOf(config string) map[string]string {
	return databaseOptionNamesRead.of(config)
}

func (memo *databaseOptionNamesMemo) of(config string) map[string]string {
	memo.mutex.Lock()
	for _, kept := range memo.kept {
		if kept.names != nil && kept.config == config {
			memo.mutex.Unlock()
			return kept.names
		}
	}
	memo.mutex.Unlock()
	settings := map[string]any{}
	_ = json.Unmarshal([]byte(config), &settings)
	names := map[string]string{}
	for _, option := range databasePropertyConversionOptions(settings) {
		id, _ := option["id"].(string)
		name, _ := option["name"].(string)
		names[id] = name
	}
	memo.mutex.Lock()
	memo.kept[memo.next] = databaseOptionNames{config: config, names: names}
	memo.next = (memo.next + 1) % len(memo.kept)
	memo.mutex.Unlock()
	return names
}
