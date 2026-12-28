// Package appengine runs an installed app's server code shut in: WebAssembly
// modules with the Extism calling convention, in a child process of the
// server started with an empty environment in an empty folder, which reaches
// nothing — no files, no network, no environment — but the host functions
// the caller names for each call, each answered by the caller in the server.
// WASI gives a module a clock and random numbers; memory, time, output and
// host calls are bounded per call. The child's own side, not the module,
// keeps the module's compiled code in the folder a call names, if it names
// one (Call.CompiledIn).
//
// It is the one engine apps' code runs in: the platform's (the platform
// layer's shared part), whose Engine keeps a few children for all apps, and
// Leafen Pages plugins', whose own pool keeps each plugin's children and
// runs calls on them (Child). The caller decides which host functions a
// module gets and what each does, so the engine knows nothing of what an app
// may reach. It keeps to the standard library, Extism and its runtime, and
// the package it starts its child with (internal/childstart).
package appengine

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	// maxFrameBytes bounds one message between the server and its child,
	// but the module it carries.
	maxFrameBytes = 24 << 20
	// MaxModuleBytes is the largest module the engine runs.
	MaxModuleBytes = 32 << 20
)

// errFrameTooLarge is a message past maxFrameBytes, refused before any of it
// is sent.
var errFrameTooLarge = errors.New("more than the engine carries at once")

// message is one frame between the parent and the child: the parent's call,
// the child's word that its function begins ("begun"), what the module prints
// ("printed"), its host call and the parent's answer to it, and its result. It
// goes as two lengths, then the message as JSON and the module's bytes as they
// are.
type message struct {
	Op     string `json:"op"`
	ID     int64  `json:"id,omitempty"`
	HostID int64  `json:"hostId,omitzero"`
	// Module names the module by its digest; Wasm is sent with the first
	// call that names it to a child, and again when the child says it has
	// none (Missing).
	Module string   `json:"module,omitempty"`
	Wasm   []byte   `json:"-"`
	Hosts  []string `json:"hosts,omitempty"`
	// Unknown has the child give the module the platform's functions it
	// imports beside Hosts (imports.go).
	Unknown     bool   `json:"unknown,omitzero"`
	Function    string `json:"function,omitempty"`
	Input       []byte `json:"input,omitempty"`
	TimeoutMs   int64  `json:"timeoutMs,omitzero"`
	MemoryPages uint32 `json:"memoryPages,omitzero"`
	MaxOutput   int    `json:"maxOutput,omitzero"`
	Name        string `json:"name,omitempty"`
	Payload     []byte `json:"payload,omitempty"`
	Result      []byte `json:"result,omitempty"`
	Error       string `json:"error,omitempty"`
	// End: the host's refusal ends the run (its host calls ran out); any
	// other refusal is the module's to handle.
	End     bool `json:"end,omitempty"`
	Missing bool `json:"missing,omitempty"`
	// Refusal: the call's error is the module's own reason (Refusal).
	Refusal bool `json:"refusal,omitzero"`
	// PastLimit: the call's time ended it.
	PastLimit bool `json:"pastLimit,omitzero"`
	// Last says the child went below the server's priority during the call
	// (pace.go): the parent lets it go, as the next call wouldn't deserve it.
	Last bool `json:"last,omitzero"`
	// Long marks a long call, which may run up to MaxLongCall.
	Long bool `json:"long,omitzero"`
	// Load has the child take the module in and run nothing (spare.go).
	Load bool `json:"load,omitzero"`
	// AheadMs is how far ahead of the wall's the clock the module reads is
	// (Config.Ahead), with a call and each answer to it.
	AheadMs int64 `json:"aheadMs,omitzero"`
	// RanMs is how long the call ran already as its module asks the host for
	// something: its time counts from its own start, not from what it asks first.
	RanMs int64 `json:"ranMs,omitzero"`
	// Prints says the call's caller hears what the module prints, which
	// comes as it does ("printed", printed.go).
	Prints bool `json:"prints,omitzero"`
	// Checked has the module look at its time as it goes round a loop
	// (overran.go).
	Checked bool `json:"checked,omitzero"`
	// Resident names the instance the child keeps for the next call with
	// the same name, rather than one made for each call.
	Resident string `json:"resident,omitempty"`
	// CompiledIn is the folder the child keeps the module's compiled code
	// in (Call.CompiledIn).
	CompiledIn string `json:"compiledIn,omitempty"`
}

// moduleKey names a call's compiled module in a child: a module is compiled
// with its memory bound and the host functions its call names, so the same
// module given other ones is another compiled module, and one that looks at its
// time in its loops another still. The parent names it alike to know whether
// the child has it.
func moduleKey(frame message) string {
	return fmt.Sprintf("%s/%d/%t/%t\x00%s", frame.Module, frame.MemoryPages, frame.Checked, frame.Unknown, strings.Join(frame.Hosts, ","))
}

func writeFrame(writer io.Writer, frame message) error {
	encoded, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	if len(encoded) > maxFrameBytes {
		return fmt.Errorf("%d bytes: %w", len(encoded), errFrameTooLarge)
	}
	header := make([]byte, 8)
	binary.BigEndian.PutUint32(header, uint32(len(encoded)))
	binary.BigEndian.PutUint32(header[4:], uint32(len(frame.Wasm)))
	if _, err := writer.Write(append(header, encoded...)); err != nil {
		return err
	}
	// Written only when there is one: over a pipe inside the process
	// (NewChild) even an empty write waits for a read that doesn't come.
	if len(frame.Wasm) > 0 {
		if _, err := writer.Write(frame.Wasm); err != nil {
			return err
		}
	}
	return nil
}

func readFrame(reader io.Reader) (message, error) {
	frame := message{}
	header := make([]byte, 8)
	if _, err := io.ReadFull(reader, header); err != nil {
		return frame, err
	}
	size, module := binary.BigEndian.Uint32(header), binary.BigEndian.Uint32(header[4:])
	if size > maxFrameBytes || module > MaxModuleBytes {
		return frame, fmt.Errorf("a frame of %d bytes and a module of %d", size, module)
	}
	encoded := make([]byte, size)
	if _, err := io.ReadFull(reader, encoded); err != nil {
		return frame, err
	}
	if err := json.Unmarshal(encoded, &frame); err != nil {
		return frame, err
	}
	if module > 0 {
		frame.Wasm = make([]byte, module)
		if _, err := io.ReadFull(reader, frame.Wasm); err != nil {
			return frame, err
		}
	}
	return frame, nil
}

// Refusal is a call's error that is the module's own reason, as it set it.
type Refusal struct{ Reason string }

func (refusal Refusal) Error() string { return refusal.Reason }

// PastLimit is a call its time ended.
type PastLimit struct{ Text string }

func (past PastLimit) Error() string { return past.Text }

// ErrStopped wraps a call's failure when its child went away during it, or
// was stopped before it.
var ErrStopped = errors.New("the engine's child stopped")

// EndRun makes a host function's error one that ends the run — a bound the
// caller keeps, passed — rather than a refusal the module sees and may
// handle.
func EndRun(err error) error { return ending{err} }

// EndsRun says an error of a host function's ends the run (EndRun).
func EndsRun(err error) bool { return errors.As(err, new(ending)) }

type ending struct{ error }

func (end ending) Unwrap() error { return end.error }
