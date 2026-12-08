//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What the Windows zip's version switch (update_helper.go) needs of Windows:
// where the program is installed — the folder its zip unpacked, holding
// leafen-desktop.exe — whether that folder can be switched, the helper's own
// copy of the program, its lock, and its processes. The program carries no
// signature (Leafen buys no Windows code signing certificate), so the
// release key's list and the file's SHA-256 are a new version's checks
// (app.ReadDesktopRelease, fetchVerified); the store's app is the store's to
// update and switches nothing (packagedApp).

// installedApp is where the running app is installed: the folder holding
// its program, which is the one its zip carries by that name.
func installedApp() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	if !strings.EqualFold(filepath.Base(executable), desktopProgram+".exe") {
		return "", errors.New("the app isn't running as " + desktopProgram + ".exe in its folder")
	}
	return filepath.Dir(executable), nil
}

// installedProgram is the program of the app installed at target, which the
// helper starts.
func installedProgram(target string) (string, error) {
	program := filepath.Join(target, desktopProgram+".exe")
	if info, err := os.Stat(program); err != nil || info.IsDir() {
		return "", errors.New("the app's folder holds no " + desktopProgram + ".exe")
	}
	return program, nil
}

// verifyPublisher: with no signature to check, the new folder only has to
// hold the program, the list and its SHA-256 having said whose it is.
func verifyPublisher(payload string) error {
	_, err := installedProgram(payload)
	return err
}

// switchPlace says why an app installed at target can't be switched where it
// is, or "" when it can: run from inside its zip, which Explorer or another
// archive tool unpacked into a temporary folder that the next open unpacks
// again — switched there, the next open would run the old version on the
// data the new one brought up to date —, or in a folder this user can't
// write in (Program Files for a standard user).
func switchPlace(target string) string {
	if insideTemporaryFolder(target) {
		return placeInsideZip
	}
	probe, err := os.CreateTemp(target, ".leafen-switch-*")
	if err != nil {
		return placeLocked
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return ""
}

// insideTemporaryFolder says whether a folder is in this user's temporary
// folder, by its long name (GetTempPath may give the short 8.3 one).
func insideTemporaryFolder(folder string) bool {
	temporary := longPath(os.TempDir())
	relative, err := filepath.Rel(temporary, longPath(folder))
	return err == nil && relative != "." && filepath.IsLocal(relative)
}

func longPath(path string) string {
	short, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return path
	}
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetLongPathName(short, &buffer[0], uint32(len(buffer)))
	if err != nil || n == 0 || int(n) > len(buffer) {
		return path
	}
	return windows.UTF16ToString(buffer[:n])
}

// copyAppForHelper copies the app's program beside the updates for the
// helper to run from, answering it there: the helper must not run from the
// folder it switches. Windows needs nothing else of the app's folder to run
// it.
func copyAppForHelper(dir, folder, program string) (string, error) {
	into := filepath.Join(dir, updateHelperCopy)
	// A helper copy left from before goes; one Windows still runs stays,
	// and this one takes a name of its own beside it.
	_ = os.RemoveAll(into)
	if err := os.MkdirAll(into, 0o700); err != nil {
		return "", err
	}
	copied := filepath.Join(into, program)
	if _, err := os.Stat(copied); err == nil {
		copied = filepath.Join(into, strconv.FormatInt(time.Now().UnixNano(), 36)+"-"+program)
	}
	info, err := os.Stat(filepath.Join(folder, program))
	if err != nil {
		return "", err
	}
	if err := copyFile(filepath.Join(folder, program), copied, info.Mode().Perm()); err != nil {
		_ = os.Remove(copied)
		return "", err
	}
	return copied, nil
}

// The helper's lock (update_handoff.go) is a byte range of the lock file far
// past its end: Windows keeps others from reading a locked range, and the
// file's first bytes say which process holds it. Windows lets it go when the
// helper ends.
const helperLockOffset = 1 << 30

func lockHelperFile(file *os.File) error {
	overlapped := windows.Overlapped{OffsetHigh: helperLockOffset}
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &overlapped)
}

func unlockHelperFile(file *os.File) {
	overlapped := windows.Overlapped{OffsetHigh: helperLockOffset}
	_ = windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &overlapped)
}

// holdHelperLock takes the helper lock for this process's life and writes
// the process into it, waiting a moment for an app that is only checking it;
// it answers nil when another helper holds it.
func holdHelperLock(dir string) *os.File {
	file, err := os.OpenFile(filepath.Join(dir, updateHelperLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil
	}
	for deadline := time.Now().Add(updateHelperLockWait); ; time.Sleep(100 * time.Millisecond) {
		if lockHelperFile(file) == nil {
			break
		}
		if time.Now().After(deadline) {
			file.Close()
			return nil
		}
	}
	_ = file.Truncate(0)
	_, _ = file.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	return file
}

// helperWorking says whether a helper holds the lock now.
func helperWorking(dir string) bool {
	file, err := os.OpenFile(filepath.Join(dir, updateHelperLock), os.O_RDONLY, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	if err := lockHelperFile(file); err != nil {
		return errors.Is(err, windows.ERROR_LOCK_VIOLATION)
	}
	unlockHelperFile(file)
	return false
}

// detach lets a started program — the update helper and the app it
// starts (update_helper.go) — outlive this one: in a process group and
// console of its own, and out of this one's job where the job lets it go (a
// job that ends its programs with it would end the helper with the app).
func detach(command *exec.Cmd) {
	flags := uint32(windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS)
	if jobLetsGo() {
		flags |= windows.CREATE_BREAKAWAY_FROM_JOB
	}
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
}

// jobLetsGo says whether this process is in a job that lets the programs it
// starts leave it; outside a job there is nothing to leave.
func jobLetsGo() bool {
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	if windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)), nil) != nil {
		return false
	}
	return limits.BasicLimitInformation.LimitFlags&windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK != 0
}

// startDetached starts a program detach prepared.
func startDetached(command *exec.Cmd) error { return command.Start() }

// processAlive says whether a process is still running; one this user may
// not open is.
func processAlive(pid int) bool {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(handle)
	event, err := windows.WaitForSingleObject(handle, 0)
	return err == nil && event == uint32(windows.WAIT_TIMEOUT)
}

// killProcess ends a process at once.
func killProcess(pid int) {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return
	}
	_ = windows.TerminateProcess(handle, 1)
	_ = windows.CloseHandle(handle)
}
