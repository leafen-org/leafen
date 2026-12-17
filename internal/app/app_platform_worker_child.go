//go:build !leafen_noapps

package app

import (
	"io"

	"leafen.org/leafen/internal/appengine"
)

// The largest module an app's worker may have is the engine's own number: this
// builds only while the contract's, which the screens and the package's checks
// read, is the same.
var _ = [1]struct{}{}[appWorkerModuleMaxBytes-appengine.MaxModuleBytes]

// RunAppWorker is the whole of the `leafen app-worker` process (docs/app-platform.md
// 11): the apps' engine's child (internal/appengine), started by the server
// with an empty environment in an empty folder. It narrows itself, then runs
// a plugin's WebAssembly with the Extism calling convention, reaching
// nothing but the host functions each call names, until its input closes.
func RunAppWorker(stdin io.Reader, stdout io.Writer) int {
	return appengine.RunChild(stdin, stdout)
}
