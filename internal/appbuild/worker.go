// Package appbuild builds an app's Go worker one way wherever it is built —
// `leafen app validate`, `build` and `dev`, and the build of Leafen's own
// apps (scripts/build-app-worker) — so the same source makes the same bytes.
// It builds the worker as its own module, without a go.work above it, without
// paths of the machine or the Git revision, and with the Go release its go.mod
// names.
package appbuild

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/commandline"
)

var (
	toolchainLine = regexp.MustCompile(`(?m)^toolchain[ \t]+(go\d+\.\d+\.\d+)[ \t]*(?://.*)?\r?$`)
	goLine        = regexp.MustCompile(`(?m)^go[ \t]+(\d+\.\d+\.\d+)[ \t]*(?://.*)?\r?$`)
	goRelease     = regexp.MustCompile(`^go(\d+)\.(\d+)`)
)

// MinimumGo is the oldest Go that builds a worker: its exported functions
// (go:wasmexport) came with Go 1.24.
const MinimumGo = "1.24"

// Toolchain is the Go release a worker's go.mod names to build it with: its
// toolchain line, else a go line naming a release (go 1.27.4). It is "" for
// one naming none: a go line like 1.24 says only the oldest that will do.
func Toolchain(goMod []byte) string {
	if named := toolchainLine.FindSubmatch(goMod); named != nil {
		return string(named[1])
	}
	if named := goLine.FindSubmatch(goMod); named != nil {
		return "go" + string(named[1])
	}
	return ""
}

// Available says why the go command can't run a release here, when it has
// neither it nor a way to get it.
func Available(source, toolchain string) error {
	command := exec.Command("go", "env", "GOVERSION")
	command.Dir = source
	command.Env = environment(toolchain)
	commandline.NoConsoleWindow(command)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.Join(strings.Fields(string(output)), " "))
	}
	return nil
}

// Build builds the Go worker module in source to target, an absolute path,
// with toolchain, or the installed Go when that is "".
func Build(source, target, toolchain string, output io.Writer) error {
	command := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-buildmode=c-shared", "-o", target, ".")
	command.Dir, command.Stdout, command.Stderr = source, output, output
	command.Env = environment(toolchain)
	commandline.NoConsoleWindow(command)
	return command.Run()
}

func environment(toolchain string) []string {
	variables := append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "GOWORK=off")
	if toolchain != "" {
		variables = append(variables, "GOTOOLCHAIN="+toolchain)
	}
	return variables
}

// Explain says why Build failed where the cause is this machine's Go: no go
// command, or one older than MinimumGo. It is nil otherwise — the worker's
// code didn't build, and the compiler's own messages, which Build wrote to
// its output, say where.
func Explain(source, toolchain string, buildErr error) error {
	if errors.Is(buildErr, exec.ErrNotFound) {
		return fmt.Errorf("this machine has no go command; a worker needs Go %s or later", MinimumGo)
	}
	command := exec.Command("go", "env", "GOVERSION")
	command.Dir, command.Env = source, environment(toolchain)
	commandline.NoConsoleWindow(command)
	output, err := command.Output()
	if err != nil {
		return nil
	}
	version := strings.TrimSpace(string(output))
	if !olderThanMinimum(version) {
		return nil
	}
	if version == "" {
		version = "older than Go 1.16"
	}
	return fmt.Errorf("this machine's Go is %s; a worker needs Go %s or later", version, MinimumGo)
}

// olderThanMinimum says a GOVERSION is a release before MinimumGo; one that
// names none — a development build — isn't, and an empty one, from a Go
// before GOVERSION was named, is.
func olderThanMinimum(version string) bool {
	if version == "" {
		return true
	}
	release := goRelease.FindStringSubmatch(version)
	if release == nil {
		return false
	}
	major, _ := strconv.Atoi(release[1])
	minor, _ := strconv.Atoi(release[2])
	least := strings.SplitN(MinimumGo, ".", 2)
	leastMajor, _ := strconv.Atoi(least[0])
	leastMinor, _ := strconv.Atoi(least[1])
	return major < leastMajor || major == leastMajor && minor < leastMinor
}
