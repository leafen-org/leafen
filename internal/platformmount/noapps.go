//go:build leafen_noapps

package platformmount

import (
	"io"
)

// A build without apps (leafen_noapps) has no platform layer: no engine to
// run an app's code, and nothing to mount under /a/.

// RunWorker runs no engine child.
func RunWorker([]string, io.Reader, io.Writer) (int, bool) { return 0, false }

// RunCommand runs no package command.
func RunCommand(Program, []string, io.Writer, io.Writer) (int, bool) { return 0, false }

// FindsPeople names no one: without apps nothing here asks the server's directory.
var FindsPeople []string

// Make makes no platform.
func Make() (Service, bool) { return Service{}, false }
