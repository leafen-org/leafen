//go:build windows

package childstart

import (
	"debug/pe"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// Windows shows its busy pointer, the arrow with a wheel, from the moment a
// window program starts until it first waits for input, ends, or two seconds
// pass. The desktop app is a window program, and the programs it starts
// beside itself — a file's reader, an app's worker — are it started again:
// each flashed the busy pointer over Leafen's window for up to a second,
// though none of them ever shows a window. So a window program starts here
// with STARTF_FORCEOFFFEEDBACK, which exec can't give (the STARTUPINFO it
// passes is its own), through CreateProcess as exec calls it: the standard
// handles the only ones it inherits, and its command line, environment,
// folder and creation flags as exec gives them. A console program gets no
// busy pointer and starts through exec, as does a program this can't start
// (the caller then has exec's own answer).

const (
	startfUseShowWindow           = 0x00000001
	startfForceOffFeedback        = 0x00000080
	startfUseStdHandles           = 0x00000100
	extendedStartupInfoPresent    = 0x00080000
	procThreadAttributeHandleList = 0x00020002
	localMemoryFixed              = 0
)

var (
	kernel32                              = syscall.NewLazyDLL("kernel32.dll")
	procInitializeProcThreadAttributeList = kernel32.NewProc("InitializeProcThreadAttributeList")
	procUpdateProcThreadAttribute         = kernel32.NewProc("UpdateProcThreadAttribute")
	procDeleteProcThreadAttributeList     = kernel32.NewProc("DeleteProcThreadAttributeList")
	procLocalAlloc                        = kernel32.NewProc("LocalAlloc")
	procRtlMoveMemory                     = kernel32.NewProc("RtlMoveMemory")
)

// startupInfoEx is STARTUPINFOEXW: STARTUPINFOW and its attribute list.
type startupInfoEx struct {
	syscall.StartupInfo
	attributeList uintptr
}

// windowPrograms remembers, by path, whether a program is a window program.
var windowPrograms sync.Map

// windowProgram says whether the program at path is a window program (its
// image's subsystem is Windows' GUI), as the desktop app's is.
func windowProgram(path string) bool {
	if known, ok := windowPrograms.Load(path); ok {
		return known.(bool)
	}
	window := false
	if file, err := pe.Open(path); err == nil {
		switch header := file.OptionalHeader.(type) {
		case *pe.OptionalHeader64:
			window = header.Subsystem == pe.IMAGE_SUBSYSTEM_WINDOWS_GUI
		case *pe.OptionalHeader32:
			window = header.Subsystem == pe.IMAGE_SUBSYSTEM_WINDOWS_GUI
		}
		_ = file.Close()
	}
	windowPrograms.Store(path, window)
	return window
}

// startQuietly starts a window program with pipes to and from it, its errors
// where command.Stderr sends them; started is false where it isn't one, where
// command asks for what this doesn't give (a context, other standard
// streams, process attributes beyond its creation flags and hidden window),
// or where it couldn't be started here.
func startQuietly(command *exec.Cmd) (input io.WriteCloser, output io.ReadCloser, started bool) {
	if command.Process != nil || command.Stdin != nil || command.Stdout != nil || command.Cancel != nil ||
		len(command.ExtraFiles) > 0 || !plainAttributes(command.SysProcAttr) || !windowProgram(command.Path) {
		return nil, nil, false
	}
	errorsTo, closeErrors, ok := errorsFile(command.Stderr)
	if !ok {
		return nil, nil, false
	}
	defer closeErrors()
	inputRead, inputWrite, err := os.Pipe()
	if err != nil {
		return nil, nil, false
	}
	outputRead, outputWrite, err := os.Pipe()
	if err != nil {
		_ = inputRead.Close()
		_ = inputWrite.Close()
		return nil, nil, false
	}
	process, err := createProcess(command, [3]*os.File{inputRead, outputWrite, errorsTo})
	// The program has its own ends of the pipes now; these are this one's.
	_ = inputRead.Close()
	_ = outputWrite.Close()
	if err != nil {
		_ = inputWrite.Close()
		_ = outputRead.Close()
		return nil, nil, false
	}
	command.Process = process
	return inputWrite, outputRead, true
}

// plainAttributes says whether attributes ask for no more than creation
// flags and a hidden window.
func plainAttributes(attributes *syscall.SysProcAttr) bool {
	return attributes == nil || attributes.CmdLine == "" && attributes.Token == 0 && attributes.ProcessAttributes == nil &&
		attributes.ThreadAttributes == nil && !attributes.NoInheritHandles && len(attributes.AdditionalInheritedHandles) == 0 &&
		attributes.ParentProcess == 0
}

// errorsFile is where the program's errors go: the null device for none (no
// writer, or io.Discard, which exec copies to through a pipe), the file
// itself for a file; ok is false for any other writer.
func errorsFile(stderr io.Writer) (file *os.File, closeFile func(), ok bool) {
	if given, isFile := stderr.(*os.File); isFile && given != nil {
		return given, func() {}, true
	}
	if stderr != nil && stderr != io.Discard {
		return nil, nil, false
	}
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return nil, nil, false
	}
	return null, func() { _ = null.Close() }, true
}

// createProcess starts command's program with files as its standard input,
// output and errors, and the start feedback off.
func createProcess(command *exec.Cmd, files [3]*os.File) (*os.Process, error) {
	program, err := syscall.UTF16PtrFromString(command.Path)
	if err != nil {
		return nil, err
	}
	args := command.Args
	if len(args) == 0 {
		args = []string{command.Path}
	}
	escaped := make([]string, len(args))
	for index, arg := range args {
		escaped[index] = syscall.EscapeArg(arg)
	}
	commandLine, err := syscall.UTF16PtrFromString(strings.Join(escaped, " "))
	if err != nil {
		return nil, err
	}
	var folder *uint16
	if command.Dir != "" {
		if folder, err = syscall.UTF16PtrFromString(command.Dir); err != nil {
			return nil, err
		}
	}
	environment, err := environmentBlock(command.Env)
	if err != nil {
		return nil, err
	}
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, err
	}
	var handles [3]syscall.Handle
	for index, file := range files {
		if err := syscall.DuplicateHandle(self, syscall.Handle(file.Fd()), self, &handles[index], 0, true, syscall.DUPLICATE_SAME_ACCESS); err != nil {
			closeHandles(handles[:index])
			return nil, err
		}
	}
	defer closeHandles(handles[:])
	list, freeList, err := handleList(handles[:])
	if err != nil {
		return nil, err
	}
	defer freeList()
	info := startupInfoEx{attributeList: list}
	info.Cb = uint32(unsafe.Sizeof(info))
	info.Flags = startfUseStdHandles | startfForceOffFeedback
	info.StdInput, info.StdOutput, info.StdErr = handles[0], handles[1], handles[2]
	flags := uint32(syscall.CREATE_UNICODE_ENVIRONMENT | extendedStartupInfoPresent)
	if attributes := command.SysProcAttr; attributes != nil {
		flags |= attributes.CreationFlags
		if attributes.HideWindow {
			info.Flags |= startfUseShowWindow
			info.ShowWindow = syscall.SW_HIDE
		}
	}
	var created syscall.ProcessInformation
	if err := syscall.CreateProcess(program, commandLine, nil, nil, true, flags, environment, folder, &info.StartupInfo, &created); err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(created.Thread)
	defer syscall.CloseHandle(created.Process)
	// Found while this still holds the process open, so its number names it.
	process, err := os.FindProcess(int(created.ProcessId))
	if err != nil {
		_ = syscall.TerminateProcess(created.Process, 1)
		return nil, err
	}
	return process, nil
}

func closeHandles(handles []syscall.Handle) {
	for _, handle := range handles {
		_ = syscall.CloseHandle(handle)
	}
}

// environmentBlock is environment — this program's own where it is nil — as
// CreateProcess takes it, with SYSTEMROOT as exec adds it where it is missing.
func environmentBlock(environment []string) (*uint16, error) {
	if environment == nil {
		environment = os.Environ()
	}
	systemRoot := false
	for _, entry := range environment {
		if name, _, ok := strings.Cut(entry, "="); ok && strings.EqualFold(name, "SYSTEMROOT") {
			systemRoot = true
		}
	}
	if !systemRoot {
		environment = append(environment[:len(environment):len(environment)], "SYSTEMROOT="+os.Getenv("SYSTEMROOT"))
	}
	var block []uint16
	for _, entry := range environment {
		words, err := syscall.UTF16FromString(entry)
		if err != nil {
			return nil, err
		}
		block = append(block, words...)
	}
	block = append(block, 0)
	return &block[0], nil
}

// handleList is a PROC_THREAD_ATTRIBUTE_HANDLE_LIST of handles, the only
// handles the program inherits, in memory of the system's that stays where it
// is until free.
func handleList(handles []syscall.Handle) (list uintptr, free func(), err error) {
	var size uintptr
	_, _, _ = procInitializeProcThreadAttributeList.Call(0, 1, 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return 0, nil, errors.New("the system gave no size for an attribute list")
	}
	valuesSize := uintptr(len(handles)) * unsafe.Sizeof(handles[0])
	list, _, err = procLocalAlloc.Call(localMemoryFixed, size)
	if list == 0 {
		return 0, nil, err
	}
	values, _, err := procLocalAlloc.Call(localMemoryFixed, valuesSize)
	if values == 0 {
		_, _ = syscall.LocalFree(syscall.Handle(list))
		return 0, nil, err
	}
	release := func() {
		_, _ = syscall.LocalFree(syscall.Handle(values))
		_, _ = syscall.LocalFree(syscall.Handle(list))
	}
	_, _, _ = procRtlMoveMemory.Call(values, uintptr(unsafe.Pointer(&handles[0])), valuesSize)
	if done, _, err := procInitializeProcThreadAttributeList.Call(list, 1, 0, uintptr(unsafe.Pointer(&size))); done == 0 {
		release()
		return 0, nil, err
	}
	if done, _, err := procUpdateProcThreadAttribute.Call(list, 0, procThreadAttributeHandleList, values, valuesSize, 0, 0); done == 0 {
		_, _, _ = procDeleteProcThreadAttributeList.Call(list)
		release()
		return 0, nil, err
	}
	return list, func() {
		_, _, _ = procDeleteProcThreadAttributeList.Call(list)
		release()
	}, nil
}
