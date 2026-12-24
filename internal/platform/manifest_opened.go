package platform

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// checkOpened holds the parts that open something to an app (doors.go) to
// the rules, beside those whose own file does as the manifest is checked.
func (manifest Manifest) checkOpened(files map[string][]byte) error {
	for name := range files {
		if !strings.HasPrefix(name, runPrefix) {
			continue
		}
		if !strings.HasSuffix(name, ".wasm") || !manifest.Plugins {
			return fmt.Errorf("the package holds %q: under run/ are the .wasm modules the worker runs with leafen_run, in an app with plugins", name)
		}
	}
	for _, check := range []func() error{manifest.checkUnits, manifest.checkJobs, manifest.checkOutside, manifest.checkGuestActions, manifest.checkKept,
		func() error { return manifest.checkMail(files) }} {
		if err := check(); err != nil {
			return err
		}
	}
	for _, endpoint := range manifest.Endpoints {
		if len(endpoint.Reaches) > 0 && !endpoint.Public {
			return fmt.Errorf("endpoints %s reaches is for one open to anyone (public): any other runs for its person", endpoint.Key)
		}
		if err := manifest.checkReaches("endpoints "+endpoint.Key, endpoint.Reaches); err != nil {
			return err
		}
	}
	return manifest.checkReaches("realtime", partOf(manifest.Realtime).Reaches)
}

// checkKept holds how long rooms are kept to the rules.
func (manifest Manifest) checkKept() error {
	if keep := partOf(manifest.Realtime).Keep; keep != "" && !slices.Contains(keptFor, keep) {
		return errors.New(`realtime.keep must be "1d", "30d" or "forever": how long the document of a room such as board:42 is kept after the last one left`)
	}
	return nil
}
