package platform

import (
	"slices"
	"strings"
)

// What an app's manifest changes in its screen's policy beside the addresses
// it reaches (pageRules): more for a screen that computes itself, less where
// words that aren't the app's own may stand in it.

// What device "compute" opens: web workers from code the screen makes itself,
// which keep to the screen's own policy, and WebAssembly. Code made from text
// (eval) stays shut.
const (
	computeWorkers = "worker-src blob:"
	computeScripts = "'wasm-unsafe-eval'"
)

// computes says a screen may work beside itself.
func (manifest Manifest) computes() bool { return slices.Contains(manifest.Device, deviceCompute) }

// openCompute adds what a screen that computes needs to its policy.
func openCompute(policy string) string {
	directives := strings.Split(policy, "; ")
	at := slices.IndexFunc(directives, func(each string) bool { return strings.HasPrefix(each, "script-src ") })
	directives[at] += " " + computeScripts
	return strings.Join(append(directives, computeWorkers), "; ")
}

// runsWrittenAlone says the app's pages run, of the scripts that stand in a
// page itself, only those its package wrote there (writtenAlone): where people with no
// account put words in the app, or code others wrote answers it (plugins), the
// app may put them in its screen as HTML, and nothing in them runs.
func (manifest Manifest) runsWrittenAlone() bool {
	return len(partOf(manifest.Guests).Actions) > 0 || manifest.Plugins
}

// screenPolicy is a page's policy as it goes out, by its rules and its HTML.
func (app *installed) screenPolicy(rules string, page []byte) string {
	if app.whole.runsWrittenAlone() {
		return writtenAlone(rules, page)
	}
	return rules
}
