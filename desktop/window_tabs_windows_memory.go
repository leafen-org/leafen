//go:build windows

package main

import (
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// What the tabs' pages use of the computer's memory (window_tabs.go):
// WebView2 says which process draws which frame, and Windows what each
// process holds of its own.

const (
	environmentGetProcesses = 25  // ICoreWebView2Environment13
	coreWebView2GetFrameID  = 121 // ICoreWebView2_20
	collectionGetCount      = 3
	collectionGetValueAt    = 4
	processGetInfo          = 3
	processGetFrames        = 4
	processInfoGetID        = 3
	processInfoGetKind      = 4
	frameInfosGetIterator   = 3
	frameIteratorGetHas     = 3
	frameIteratorGetCurrent = 4
	frameIteratorMoveNext   = 5
	frameInfoGetParent      = 5 // ICoreWebView2FrameInfo2
	frameInfoGetID          = 6 // ICoreWebView2FrameInfo2
	processKindRenderer     = 1
	tabMemoryWait           = 5 * time.Second
	memoryShortLookEvery    = 10 * time.Second
	processQueryLimited     = 0x1000
	lowMemoryNotification   = 0
)

var (
	iidEnvironment13 = windows.GUID{Data1: 0xaf641f58, Data2: 0x72b2, Data3: 0x11ee,
		Data4: [8]byte{0xb9, 0x62, 0x02, 0x42, 0xac, 0x12, 0x00, 0x02}}
	iidWebView20 = windows.GUID{Data1: 0xb4bc1926, Data2: 0x7305, Data3: 0x11ee,
		Data4: [8]byte{0xb9, 0x62, 0x02, 0x42, 0xac, 0x12, 0x00, 0x02}}
	iidFrameInfo2 = windows.GUID{Data1: 0x56f85cfa, Data2: 0x72c4, Data3: 0x11ee,
		Data4: [8]byte{0xb9, 0x62, 0x02, 0x42, 0xac, 0x12, 0x00, 0x02}}
	iidProcessesHandler = windows.GUID{Data1: 0xf45e55aa, Data2: 0x3bc2, Data3: 0x11ee,
		Data4: [8]byte{0xbe, 0x56, 0x02, 0x42, 0xac, 0x12, 0x00, 0x02}}

	memoryKernel                 = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalMemoryStatus       = memoryKernel.NewProc("GlobalMemoryStatusEx")
	procCreateMemoryNotification = memoryKernel.NewProc("CreateMemoryResourceNotification")
	procQueryMemoryNotification  = memoryKernel.NewProc("QueryMemoryResourceNotification")
	procGetProcessMemoryInfo     = memoryKernel.NewProc("K32GetProcessMemoryInfo")
)

// pageProcess is a process that draws pages: its id, and the top frames
// whose pages it draws some of, a frame inside a page counting for the page.
type pageProcess struct {
	id     uint32
	frames map[uint32]bool
}

// pageProcesses has WebView2 say which process draws which page.
func pageProcesses(window *application.WebviewWindow) []pageProcess {
	said := make(chan []pageProcess, 1)
	application.InvokeSync(func() {
		environment := wailsPart(window, "environment", "*edge.ICoreWebView2Environment")
		if environment == nil {
			said <- nil
			return
		}
		fuller := environment.comAs(&iidEnvironment13)
		if fuller == nil {
			said <- nil
			return
		}
		defer fuller.release()
		if !hearing(&iidProcessesHandler, func(_ uintptr, processes *comObject) {
			said <- readPageProcesses(processes)
		}, func(answer uintptr) uintptr { return fuller.call(environmentGetProcesses, answer) }) {
			said <- nil
		}
	})
	select {
	case processes := <-said:
		return processes
	case <-time.After(tabMemoryWait):
		return nil
	}
}

func readPageProcesses(processes *comObject) []pageProcess {
	if processes == nil {
		return nil
	}
	read := []pageProcess{}
	for index := range uint32(processes.comNumber(collectionGetCount)) {
		process := processes.comPartAt(collectionGetValueAt, index)
		if process == nil {
			continue
		}
		if info := process.comPart(processGetInfo); info != nil {
			if info.comNumber(processInfoGetKind) == processKindRenderer {
				read = append(read, pageProcess{id: uint32(info.comNumber(processInfoGetID)), frames: topFramesOf(process)})
			}
			info.release()
		}
		process.release()
	}
	return read
}

// topFramesOf are the top frames of the pages a process draws a frame of.
func topFramesOf(process *comObject) map[uint32]bool {
	frames := map[uint32]bool{}
	infos := process.comPart(processGetFrames)
	if infos == nil {
		return frames
	}
	defer infos.release()
	each := infos.comPart(frameInfosGetIterator)
	if each == nil {
		return frames
	}
	defer each.release()
	for each.comNumber(frameIteratorGetHas) != 0 {
		if info := each.comPart(frameIteratorGetCurrent); info != nil {
			if frame := info.comAs(&iidFrameInfo2); frame != nil {
				for parent := frame.comPart(frameInfoGetParent); parent != nil; parent = frame.comPart(frameInfoGetParent) {
					above := parent.comAs(&iidFrameInfo2)
					parent.release()
					if above == nil {
						break
					}
					frame.release()
					frame = above
				}
				frames[uint32(frame.comNumber(frameInfoGetID))] = true
				frame.release()
			}
			info.release()
		}
		if each.comNumber(frameIteratorMoveNext) == 0 {
			break
		}
	}
	return frames
}

// processMemoryCounters is PROCESS_MEMORY_COUNTERS_EX.
type processMemoryCounters struct {
	size, pageFaults                                                          uint32
	peakWorkingSet, workingSet                                                uintptr
	peakPaged, paged, peakNonPaged, nonPaged, pagefile, peakPagefile, private uintptr
}

// privateMemory is what a process holds of its own, in bytes.
func privateMemory(id uint32) (private, working uint64) {
	process, err := windows.OpenProcess(processQueryLimited, false, id)
	if err != nil {
		return 0, 0
	}
	defer windows.CloseHandle(process)
	counters := processMemoryCounters{}
	counters.size = uint32(unsafe.Sizeof(counters))
	if done, _, _ := procGetProcessMemoryInfo.Call(uintptr(process), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size)); done == 0 {
		return 0, 0
	}
	return uint64(counters.private), uint64(counters.workingSet)
}

// readTabMemory is each tab's share of the processes that draw it.
func readTabMemory(window *application.WebviewWindow) map[string]uint64 {
	frames := map[uint32]string{}
	application.InvokeSync(func() {
		for id, view := range tabViews {
			if id == tabRow || view.webView == nil {
				continue
			}
			if fuller := view.webView.comAs(&iidWebView20); fuller != nil {
				frames[uint32(fuller.comNumber(coreWebView2GetFrameID))] = id
				fuller.release()
			}
		}
	})
	used := map[string]uint64{}
	for _, process := range pageProcesses(window) {
		if len(process.frames) == 0 {
			continue
		}
		private, _ := privateMemory(process.id)
		for frame := range process.frames {
			if id := frames[frame]; id != "" {
				used[id] += private / uint64(len(process.frames))
			}
		}
	}
	return used
}

// memoryStatus is MEMORYSTATUSEX.
type memoryStatus struct {
	size, load                                                                            uint32
	totalPhysical, freePhysical, totalPage, freePage, totalVirtual, freeVirtual, extended uint64
}

// computerMemory is this computer's, in bytes.
func computerMemory() uint64 {
	status := memoryStatus{}
	status.size = uint32(unsafe.Sizeof(status))
	if done, _, _ := procGlobalMemoryStatus.Call(uintptr(unsafe.Pointer(&status))); done == 0 {
		return 0
	}
	return status.totalPhysical
}

// watchMemoryShort tells as Windows says the computer runs short of memory,
// and, looking now and again, as it no longer does.
func watchMemoryShort(tell func(short bool)) {
	notice, _, _ := procCreateMemoryNotification.Call(lowMemoryNotification)
	if notice == 0 {
		return
	}
	go func() {
		for {
			if ended, err := windows.WaitForSingleObject(windows.Handle(notice), windows.INFINITE); err != nil || ended != windows.WAIT_OBJECT_0 {
				return
			}
			tell(true)
			for short := int32(1); short != 0; {
				time.Sleep(memoryShortLookEvery)
				if done, _, _ := procQueryMemoryNotification.Call(notice, uintptr(unsafe.Pointer(&short))); done == 0 {
					return
				}
			}
			tell(false)
		}
	}()
}
