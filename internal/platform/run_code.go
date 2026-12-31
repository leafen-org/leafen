package platform

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/coderun"
	"leafen.org/leafen/internal/datafiles"
)

// Code others wrote for an app (the manifest's plugins, leafen_run): a
// WebAssembly module run on the server shut in, with a clock and random
// numbers and nothing else — none of the app's data, no host function, file,
// environment or address. It reads its input and writes its output, and what
// comes of that is the app's to decide. internal/coderun runs it, in a place
// of its own beside those of the apps' runs: the run that asks holds its own
// as it waits.

const (
	maxRunInput    = coderun.MaxInput
	runCodeMS      = 200
	maxRunCodeMS   = 2000
	runCodeMB      = 64
	maxRunCodeMB   = 128
	maxRunsOfCode  = 20
	reasonRunTime  = "run_time"
	reasonRunMem   = "run_memory"
	reasonRunFails = "run_failed"
	// maxRunFailed is how many characters of why a run failed a worker is told.
	maxRunFailed = 500
	// keptCode is how many bytes the modules' machine code takes on the disk.
	keptCode = 128 << 20
)

// runPrefix is where a package holds the modules leafen_run runs, apart from
// its worker's.
const runPrefix = "run/"

// runAsked is what a worker sends leafen_run: a module of its package's
// (under run/) or of its files, and what it reads.
type runAsked struct {
	Module struct {
		Package string `json:"package"`
		File    string `json:"file"`
	} `json:"module"`
	Input    string `json:"input"`
	MS       int    `json:"ms"`
	MemoryMB int    `json:"memoryMb"`
}

// runAnswered is what it wrote, and how long it took.
type runAnswered struct {
	Output string `json:"output"`
	MS     int64  `json:"ms"`
}

func readRun(payload []byte, manifest Manifest) (runAsked, error) {
	asked := runAsked{}
	if json.Unmarshal(payload, &asked) != nil || (asked.Module.Package == "") == (asked.Module.File == "") {
		return asked, saysNo(reasonRequest, `leafen_run takes {"module": {"package"} or {"file"}, "input", "ms", "memoryMb"}`)
	}
	if !manifest.Plugins {
		return asked, saysNo(reasonNotDeclared, "the manifest doesn't say the app runs others' code (plugins)")
	}
	if name := asked.Module.Package; name != "" && (!strings.HasPrefix(name, runPrefix) || !strings.HasSuffix(name, ".wasm")) {
		return asked, saysNo(reasonRequest, "module.package names a .wasm file under run/ in the package")
	}
	if len(asked.Input) > maxRunInput {
		return asked, saysNo(reasonSize, "its input is at most %d MB", maxRunInput>>20)
	}
	if asked.MS == 0 {
		asked.MS = runCodeMS
	}
	if asked.MemoryMB == 0 {
		asked.MemoryMB = runCodeMB
	}
	if asked.MS < 1 || asked.MS > maxRunCodeMS || asked.MemoryMB < 1 || asked.MemoryMB > maxRunCodeMB {
		return asked, saysNo(reasonRequest, "ms is at most %d and memoryMb %d", maxRunCodeMS, maxRunCodeMB)
	}
	return asked, nil
}

// codeRunner is leafen_run for a run, which may ask for so many of them: runs is how many it has had.
func (service *Service) codeRunner(run performance, runs *int) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, err := readRun(payload, run.app.manifest)
		if err != nil {
			return nil, err
		}
		if *runs++; *runs > maxRunsOfCode {
			// With no retryAfter: however long this run waits, it has had its runs.
			return nil, saysNo(reasonTooMany, "One run of an action runs others' code %d times at most.", maxRunsOfCode)
		}
		module := codeModule{}
		if asked.Module.File == "" {
			module = service.packageModule(ctx, run.app, asked.Module.Package)
		} else if module, err = service.fileModule(ctx, run, asked.Module.File); err != nil {
			return nil, codeNo(err, asked)
		}
		// No more than a run of the app's own may hold here (memory.go).
		asked.MemoryMB = min(asked.MemoryMB, int(service.memoryRuns.Load()))
		slug := run.app.manifest.Slug
		ran, err := service.config.Code.Run(ctx, coderun.Job{Owner: slug, Guest: run.kind() == runOfGuest, Module: module.name, Open: module.open, Input: []byte(asked.Input),
			Time: time.Duration(asked.MS) * time.Millisecond, MemoryMB: asked.MemoryMB,
			CompiledIn: func() string { return service.keptCode().In(slug, module.name) }})
		if module.ran != nil && coderun.Began(err) {
			module.ran()
		}
		if err != nil {
			return nil, codeNo(err, asked)
		}
		if !utf8.Valid(ran.Output) {
			return nil, saysNo(reasonRunFails, "it wrote what isn't text (UTF-8): have it write other bytes as base64")
		}
		return json.Marshal(runAnswered{Output: string(ran.Output), MS: ran.Took.Milliseconds()})
	}
}

// keptCode is where the modules' machine code lies between two runs.
func (service *Service) keptCode() coderun.Kept {
	return coderun.Kept{Root: filepath.Join(datafiles.Scratch(service.folder, ""), "platform-code"), Most: keptCode}
}

// codeNo is a run of others' code that didn't go, as the worker is told it.
// What failed says is the module's and the runtime's own words.
func codeNo(err error, asked runAsked) error {
	failed, no := coderun.Failed{}, (*hostNo)(nil)
	switch {
	case errors.As(err, &no), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, coderun.ErrBusy):
		return saysNo(reasonBusy, "Other code runs on the server now. Try again in a moment.")
	case errors.Is(err, coderun.ErrPastTime):
		return saysNo(reasonRunTime, "The code ran past %d milliseconds.", asked.MS)
	case errors.Is(err, coderun.ErrMemory):
		return saysNo(reasonRunMem, "The code wanted more than %d MB of memory.", asked.MemoryMB)
	case errors.As(err, &failed):
		why := []rune(failed.Why)
		return saysNo(reasonRunFails, "%s", string(why[:min(len(why), maxRunFailed)]))
	}
	panicLog.Error("leafen others' code not run", "service", Name, "error", err)
	return saysNo(reasonFailed, "Leafen couldn't run the code.")
}
