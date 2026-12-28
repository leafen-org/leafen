package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// A manifest is read whole or not at all, so what is misspelled in it is told
// rather than left out — but for the parts it names in optional: a Leafen that
// doesn't know one, or doesn't know what a later one lets it say, installs the
// app without that part, and the app hears so (can). The package's own file
// keeps it, for the Leafen that knows it.

// readManifest reads and checks a package's manifest, and names the optional
// parts it is read without, each with why.
func readManifest(files map[string][]byte) (manifest Manifest, without map[string]string, err error) {
	raw, ok := files[ManifestName]
	if !ok {
		return Manifest{}, nil, fmt.Errorf("the package has no %s", ManifestName)
	}
	manifest, whole := decodeManifest(raw, files)
	if whole == nil {
		return manifest, nil, manifest.checkOptional()
	}
	tree, optional := map[string]any{}, []string{}
	reader := json.NewDecoder(bytes.NewReader(raw))
	reader.UseNumber()
	if reader.Decode(&tree) != nil {
		return manifest, nil, whole
	}
	named, _ := tree["optional"].([]any)
	for _, each := range named {
		if name, is := each.(string); is && !slices.Contains(optional, name) {
			optional = append(optional, name)
		}
	}
	read := func() (Manifest, error) {
		raw, _ := json.Marshal(tree)
		return decodeManifest(raw, files)
	}
	puts := map[string]func(){}
	for _, name := range optional {
		if put := takePart(tree, name); put != nil {
			puts[name] = put
		}
	}
	bare, err := read()
	if err != nil || len(puts) == 0 {
		// What is wrong isn't in an optional part.
		return manifest, nil, whole
	}
	// Each comes back where the manifest still reads with it: the outer ones first, as they were taken.
	for _, name := range slices.Backward(optional) {
		put := puts[name]
		if put == nil {
			continue
		}
		put()
		with, err := read()
		if err == nil {
			bare = with
			continue
		}
		takePart(tree, name)
		if without == nil {
			without = map[string]string{}
		}
		without[name] = err.Error()
	}
	if len(without) == 0 {
		// Each reads alone, and together they don't: the manifest is wrong.
		return manifest, nil, whole
	}
	return bare, without, nil
}

// decodeManifest reads a manifest's JSON, every field of it known, and holds it to the rules.
func decodeManifest(raw []byte, files map[string][]byte) (Manifest, error) {
	manifest := Manifest{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("%s doesn't read: %v", ManifestName, err)
	}
	if err := manifest.check(files); err != nil {
		return manifest, err
	}
	manifest.goesToLists()
	return manifest, nil
}

// checkOptional holds what optional names to the rules: parts the manifest
// has, that open something. It is asked of a manifest this Leafen reads whole,
// so a part it doesn't know by name is no part to go without.
func (manifest Manifest) checkOptional() error {
	if len(manifest.Optional) > maxOptional {
		return fmt.Errorf("optional may name at most %d parts", maxOptional)
	}
	for index, name := range manifest.Optional {
		opens, known := doorNamed(name)
		switch {
		case slices.Contains(manifest.Optional[:index], name):
			return fmt.Errorf("optional names %q twice", name)
		case !known:
			return fmt.Errorf("optional names %q, which isn't a part that opens something: name one such as network.mail", name)
		case !opens.has(manifest):
			return fmt.Errorf("optional names %q, which the manifest doesn't have", name)
		}
	}
	return nil
}
