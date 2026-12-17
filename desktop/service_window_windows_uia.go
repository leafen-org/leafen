//go:build windows

package main

import (
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The title bar's UI Automation elements as the system's COM objects
// (service_window_windows_access.go says what each one is). Each element is
// one object with every interface a fragment's provider has —
// IRawElementProviderSimple and IRawElementProviderFragment, the window's
// IRawElementProviderFragmentRoot too and a button's IInvokeProvider — each
// a table of methods made once here, each a function the system calls
// (systemCallback), on threads of UI Automation's own. The elements live as
// long as the app: the system may hold one after its window is gone, which
// then answers that it isn't there any more.

var (
	uiaCore                           = windows.NewLazySystemDLL("uiautomationcore.dll")
	procUiaReturnRawElementProvider   = uiaCore.NewProc("UiaReturnRawElementProvider")
	procUiaHostProviderFromHwnd       = uiaCore.NewProc("UiaHostProviderFromHwnd")
	procUiaRaiseStructureChangedEvent = uiaCore.NewProc("UiaRaiseStructureChangedEvent")
	procUiaRaiseAutomationEvent       = uiaCore.NewProc("UiaRaiseAutomationEvent")
	procUiaClientsAreListening        = uiaCore.NewProc("UiaClientsAreListening")
	procUiaDisconnectProvider         = uiaCore.NewProc("UiaDisconnectProvider")
	oleAut                            = windows.NewLazySystemDLL("oleaut32.dll")
	procSysAllocString                = oleAut.NewProc("SysAllocString")
	procSafeArrayCreateVector         = oleAut.NewProc("SafeArrayCreateVector")
	procSafeArrayPutElement           = oleAut.NewProc("SafeArrayPutElement")
)

// The interfaces' ids (UIAutomationCore.h).
var (
	iidRawElementProviderSimple       = windows.GUID{Data1: 0xd6dd68d1, Data2: 0x86fd, Data3: 0x4332, Data4: [8]byte{0x86, 0x66, 0x9a, 0xbe, 0xde, 0xa2, 0xd2, 0x4c}}
	iidRawElementProviderFragment     = windows.GUID{Data1: 0xf7063da8, Data2: 0x8359, Data3: 0x439c, Data4: [8]byte{0x92, 0x97, 0xbb, 0xc5, 0x29, 0x9a, 0x7d, 0x87}}
	iidRawElementProviderFragmentRoot = windows.GUID{Data1: 0x620ce2a5, Data2: 0xab8f, Data3: 0x40a9, Data4: [8]byte{0x86, 0xcb, 0xde, 0x3c, 0x75, 0x59, 0x9b, 0x58}}
	iidInvokeProvider                 = windows.GUID{Data1: 0x54fcb24b, Data2: 0xe18e, Data3: 0x47a2, Data4: [8]byte{0xb4, 0xd3, 0xec, 0xcb, 0xe7, 0x75, 0x99, 0xa2}}
)

// The numbers UI Automation speaks in.
const (
	uiaRootObjectID          = -25 // UiaRootObjectId, WM_GETOBJECT's ask for a window's provider
	uiaAppendRuntimeID       = 3   // UiaAppendRuntimeId
	uiaServerSideProvider    = 0x2
	uiaRefuseNonClient       = 0x40 // ProviderOptions_RefuseNonClientSupport
	uiaInvokePattern         = 10000
	uiaInvokedEvent          = 20009
	uiaChildrenInvalidated   = 2 // StructureChangeType_ChildrenInvalidated
	uiaElementNotAvailable   = 0x80040201
	uiaNavigateParent        = 0
	uiaNavigateNext          = 1
	uiaNavigatePrevious      = 2
	uiaNavigateFirstChild    = 3
	uiaNavigateLastChild     = 4
	uiaControlTypeProperty   = 30003
	uiaNameProperty          = 30005
	uiaHasFocusProperty      = 30008
	uiaFocusableProperty     = 30009
	uiaEnabledProperty       = 30010
	uiaAutomationIDProperty  = 30011
	uiaHelpTextProperty      = 30013
	uiaButtonControlType     = 50000
	uiaTitleBarControlType   = 50037
	variantInt               = 3  // VT_I4
	variantString            = 8  // VT_BSTR
	variantBool              = 11 // VT_BOOL
	variantTrue              = -1 // VARIANT_TRUE
	uiaElementPartsInRuntime = 2
)

// uiaElement is one element's object: a pointer to each interface's method
// table, the system's pointer to an interface being the place of its own,
// then what it is.
type uiaElement struct {
	simple, fragment, root, invoke unsafe.Pointer
	bar                            *titleBar
	part                           int
	gone                           atomic.Bool
}

// uiaRect is UiaRect: a place on the screen, in pixels.
type uiaRect struct{ left, top, width, height float64 }

// variant is VARIANT, for the kinds an element's properties are.
type variant struct {
	kind  uint16
	_     [3]uint16
	value uintptr
	_     uintptr
}

var (
	uiaSimpleMethods   [7]uintptr
	uiaFragmentMethods [9]uintptr
	uiaRootMethods     [5]uintptr
	uiaInvokeMethods   [4]uintptr
	// keptElements keeps every element made for as long as the app runs.
	keptElements []*uiaElement
)

// The interfaces' places in uiaElement.
var (
	simpleAt   = unsafe.Offsetof(uiaElement{}.simple)
	fragmentAt = unsafe.Offsetof(uiaElement{}.fragment)
	rootAt     = unsafe.Offsetof(uiaElement{}.root)
	invokeAt   = unsafe.Offsetof(uiaElement{}.invoke)
)

// elementAt is the element whose interface at its place at the system holds.
func elementAt(interfacePointer unsafe.Pointer, at uintptr) *uiaElement {
	return (*uiaElement)(unsafe.Add(interfacePointer, -int(at)))
}

// newUIAElement makes one of a bar's elements, kept for the app's life.
func newUIAElement(bar *titleBar, part int) *uiaElement {
	element := &uiaElement{bar: bar, part: part,
		simple: unsafe.Pointer(&uiaSimpleMethods), fragment: unsafe.Pointer(&uiaFragmentMethods),
		root: unsafe.Pointer(&uiaRootMethods), invoke: unsafe.Pointer(&uiaInvokeMethods)}
	keptElements = append(keptElements, element)
	return element
}

// The interfaces' own pointers, as the system takes them.
func (element *uiaElement) asSimple() unsafe.Pointer   { return unsafe.Pointer(&element.simple) }
func (element *uiaElement) asFragment() unsafe.Pointer { return unsafe.Pointer(&element.fragment) }
func (element *uiaElement) asRoot() unsafe.Pointer     { return unsafe.Pointer(&element.root) }

// query answers QueryInterface: every interface the element has is itself.
func (element *uiaElement) query(iid *windows.GUID, object *unsafe.Pointer) uintptr {
	var found unsafe.Pointer
	switch *iid {
	case iidUnknown, iidRawElementProviderSimple:
		found = element.asSimple()
	case iidRawElementProviderFragment:
		found = element.asFragment()
	case iidRawElementProviderFragmentRoot:
		if element.part == uiaWindow {
			found = element.asRoot()
		}
	case iidInvokeProvider:
		if pressablePart(element.part) {
			found = unsafe.Pointer(&element.invoke)
		}
	}
	*object = found
	if found == nil {
		return comNoInterface
	}
	return 0
}

func init() {
	// AddRef and Release: the elements live as long as the app.
	held := systemCallback(func(unsafe.Pointer) uintptr { return 1 })
	query := func(at uintptr) uintptr {
		return systemCallback(func(this unsafe.Pointer, iid *windows.GUID, object *unsafe.Pointer) uintptr {
			return elementAt(this, at).query(iid, object)
		})
	}
	// answer runs a method of the element, or says it is gone: its window
	// ended, or no longer shows it.
	answer := func(element *uiaElement, method func() uintptr) uintptr {
		if element.gone.Load() || !element.bar.partShown(element.part) {
			return uiaElementNotAvailable
		}
		return method()
	}
	uiaSimpleMethods = [7]uintptr{query(simpleAt), held, held,
		// get_ProviderOptions
		systemCallback(func(this unsafe.Pointer, options *int32) uintptr {
			*options = uiaServerSideProvider
			if elementAt(this, simpleAt).part == uiaWindow {
				*options |= uiaRefuseNonClient
			}
			return 0
		}),
		// GetPatternProvider
		systemCallback(func(this unsafe.Pointer, pattern uintptr, found *unsafe.Pointer) uintptr {
			element := elementAt(this, simpleAt)
			*found = nil
			if int32(pattern) == uiaInvokePattern && pressablePart(element.part) {
				*found = unsafe.Pointer(&element.invoke)
			}
			return 0
		}),
		// GetPropertyValue
		systemCallback(func(this unsafe.Pointer, property uintptr, value *variant) uintptr {
			element := elementAt(this, simpleAt)
			*value = variant{}
			return answer(element, func() uintptr {
				element.bar.partProperty(element.part, int32(property), value)
				return 0
			})
		}),
		// get_HostRawElementProvider: the window's element is its window's.
		systemCallback(func(this unsafe.Pointer, host *uintptr) uintptr {
			element := elementAt(this, simpleAt)
			*host = 0
			if element.part != uiaWindow || element.gone.Load() {
				return 0
			}
			result, _, _ := procUiaHostProviderFromHwnd.Call(uintptr(element.bar.hwnd), uintptr(unsafe.Pointer(host)))
			return result
		}),
	}
	uiaFragmentMethods = [9]uintptr{query(fragmentAt), held, held,
		// Navigate
		systemCallback(func(this unsafe.Pointer, direction uintptr, found *unsafe.Pointer) uintptr {
			element := elementAt(this, fragmentAt)
			*found = nil
			return answer(element, func() uintptr {
				if to := element.bar.partNear(element.part, int32(direction)); to >= 0 {
					*found = element.bar.element(to).asFragment()
				}
				return 0
			})
		}),
		// GetRuntimeId: the window's is its window's.
		systemCallback(func(this unsafe.Pointer, id *uintptr) uintptr {
			element := elementAt(this, fragmentAt)
			*id = 0
			if element.part != uiaWindow {
				*id = runtimeID(element.part)
			}
			return 0
		}),
		// get_BoundingRectangle: the window's is its window's.
		systemCallback(func(this unsafe.Pointer, place *uiaRect) uintptr {
			element := elementAt(this, fragmentAt)
			*place = uiaRect{}
			return answer(element, func() uintptr {
				if element.part != uiaWindow {
					*place = element.bar.partPlace(element.part)
				}
				return 0
			})
		}),
		// GetEmbeddedFragmentRoots: none.
		systemCallback(func(_ unsafe.Pointer, roots *uintptr) uintptr {
			*roots = 0
			return 0
		}),
		// SetFocus: the bar takes no keys (service_window_windows_access.go).
		systemCallback(func(unsafe.Pointer) uintptr { return 0 }),
		// get_FragmentRoot
		systemCallback(func(this unsafe.Pointer, root *unsafe.Pointer) uintptr {
			element := elementAt(this, fragmentAt)
			*root = element.bar.element(uiaWindow).asRoot()
			return 0
		}),
	}
	uiaRootMethods = [5]uintptr{query(rootAt), held, held,
		// ElementProviderFromPoint, its point's doubles brought by the bridge.
		pointBridge(systemCallback(func(this unsafe.Pointer, x, y uintptr, found *unsafe.Pointer) uintptr {
			element := elementAt(this, rootAt)
			*found = nil
			return answer(element, func() uintptr {
				if part := element.bar.partAtPoint(x, y); part != uiaWindow {
					*found = element.bar.element(part).asFragment()
				}
				return 0
			})
		})),
		// GetFocus: the keys are the page's, never the bar's.
		systemCallback(func(_ unsafe.Pointer, found *unsafe.Pointer) uintptr {
			*found = nil
			return 0
		}),
	}
	uiaInvokeMethods = [4]uintptr{query(invokeAt), held, held,
		// Invoke: the press is posted, as the method may not wait for it.
		systemCallback(func(this unsafe.Pointer) uintptr {
			element := elementAt(this, invokeAt)
			return answer(element, func() uintptr {
				postPartPress(element.bar.hwnd, element.part)
				if uiaClientsListening() {
					procUiaRaiseAutomationEvent.Call(uintptr(element.asSimple()), uiaInvokedEvent)
				}
				return 0
			})
		}),
	}
}

// runtimeID is a part's id among the window's (a SAFEARRAY the system frees).
func runtimeID(part int) uintptr {
	array, _, _ := procSafeArrayCreateVector.Call(variantInt, 0, uiaElementPartsInRuntime)
	if array == 0 {
		return 0
	}
	for index, value := range [uiaElementPartsInRuntime]int32{uiaAppendRuntimeID, int32(part)} {
		at := int32(index)
		procSafeArrayPutElement.Call(array, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&value)))
	}
	return array
}

func (value *variant) setInt(number int32) {
	value.kind = variantInt
	*(*int32)(unsafe.Pointer(&value.value)) = number
}

func (value *variant) setBool(yes bool) {
	value.kind = variantBool
	*(*int16)(unsafe.Pointer(&value.value)) = 0
	if yes {
		*(*int16)(unsafe.Pointer(&value.value)) = variantTrue
	}
}

// setString gives a string the system frees once read; nothing for none.
func (value *variant) setString(words string) {
	if words == "" {
		return
	}
	text, err := windows.UTF16PtrFromString(words)
	if err != nil {
		return
	}
	if copied, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(text))); copied != 0 {
		value.kind, value.value = variantString, copied
	}
}

// uiaClientsListening says whether anything reads the screen's elements now.
func uiaClientsListening() bool {
	if procUiaClientsAreListening.Find() != nil {
		return false
	}
	listening, _, _ := procUiaClientsAreListening.Call()
	return listening != 0
}
