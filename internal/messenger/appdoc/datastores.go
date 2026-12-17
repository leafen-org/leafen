package appdoc

import (
	"fmt"
	"regexp"
	"strings"
)

// Datastore is a table an app keeps its own items in, as a Slack-run app's
// (function_runtime "slack"): each item an object of its attributes, found
// by its primary key.
type Datastore struct {
	PrimaryKey string               `json:"primary_key"`
	Attributes map[string]Attribute `json:"attributes"`
	// TTL names the timestamp attribute an item is gone after, "" for none.
	TTL string `json:"time_to_live_attribute,omitempty"`
}

// Attribute is one of a datastore's attributes, by its type.
type Attribute struct {
	Type string `json:"type"`
}

// Runtimes are where an app's functions run: on the app's own computer
// (remote, the default), or on the server itself (slack, as Slack names it).
const (
	RuntimeRemote = "remote"
	RuntimeServer = "slack"
)

// Hosted says whether the app's functions run on the server, and so
// whether it keeps datastores there.
func (manifest Manifest) Hosted() bool { return manifest.Settings.Runtime == RuntimeServer }

// The most datastores an app has, and attributes one has.
const (
	MostDatastores = 50
	MostAttributes = 100
)

var datastoreName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// attributeTypes are the types an attribute may have besides Slack's own
// (slack#/types/…) and the app's (#/types/…).
var attributeTypes = map[string]bool{"string": true, "boolean": true, "integer": true, "int": true, "number": true, "array": true, "object": true}

func (manifest Manifest) checkDatastores(wrong func(pointer, format string, args ...any)) {
	if runtime := manifest.Settings.Runtime; runtime != "" && runtime != RuntimeRemote && runtime != RuntimeServer {
		wrong("/settings/function_runtime", "Must be `remote` or `slack`")
	}
	if len(manifest.Datastores) > MostDatastores {
		wrong("/datastores", "At most %d", MostDatastores)
	}
	for name, store := range manifest.Datastores {
		place := "/datastores/" + name
		if !datastoreName.MatchString(name) {
			wrong(place, "Must be named by letters, numbers, - and _, at most 64")
		}
		if len(store.Attributes) == 0 || len(store.Attributes) > MostAttributes {
			wrong(place+"/attributes", "Must have 1 to %d", MostAttributes)
		}
		for attribute, kind := range store.Attributes {
			if !attributeTypes[kind.Type] && !strings.HasPrefix(kind.Type, "slack#/types/") && !strings.HasPrefix(kind.Type, "#/types/") {
				wrong(fmt.Sprintf("%s/attributes/%s/type", place, attribute), "Unknown type `%s`", kind.Type)
			}
		}
		if _, ok := store.Attributes[store.PrimaryKey]; !ok {
			wrong(place+"/primary_key", "Must be one of its attributes")
		}
		if store.TTL != "" {
			if _, ok := store.Attributes[store.TTL]; !ok {
				wrong(place+"/time_to_live_attribute", "Must be one of its attributes")
			}
		}
	}
}
