//go:build windows

package main

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What WebView2 tells the app of the web views the app makes itself
// (window_tabs_windows_view.go), as COM objects that all have one shape: an
// event's Invoke(this, sender, args), and the end of something asked for,
// Invoke(this, result, object), or with no object where nothing comes of it
// (hearingDone). One object a hearing, for the app's main thread, where
// WebView2 tells everything.

// webViewHearing is such an object, whose first word is its methods. It
// lives while WebView2 holds it (webViewHearings).
type webViewHearing struct {
	methods *[4]uintptr
	iid     *windows.GUID
	hears   func(first uintptr, second *comObject)
	refs    int
}

var (
	webViewHearingMethods, webViewDoneMethods [4]uintptr
	// webViewHearings keeps each hearing held for as long as WebView2 holds it.
	webViewHearings = struct {
		mu   sync.Mutex
		held map[*webViewHearing]bool
	}{held: map[*webViewHearing]bool{}}
)

func init() {
	queryInterface := systemCallback(func(hearing *webViewHearing, iid *windows.GUID, object *unsafe.Pointer) uintptr {
		if *iid != iidUnknown && *iid != *hearing.iid {
			*object = nil
			return comNoInterface
		}
		hearing.hold(1)
		*object = unsafe.Pointer(hearing)
		return 0
	})
	addRef := systemCallback(func(hearing *webViewHearing) uintptr { return uintptr(hearing.hold(1)) })
	release := systemCallback(func(hearing *webViewHearing) uintptr { return uintptr(hearing.hold(-1)) })
	invoke := systemCallback(func(hearing *webViewHearing, first uintptr, second *comObject) uintptr {
		hearing.hears(first, second)
		return 0
	})
	invokeDone := systemCallback(func(hearing *webViewHearing, result uintptr) uintptr {
		hearing.hears(result, nil)
		return 0
	})
	webViewHearingMethods = [4]uintptr{queryInterface, addRef, release, invoke}
	webViewDoneMethods = [4]uintptr{queryInterface, addRef, release, invokeDone}
}

// hold changes how many hold the hearing, letting it go at none.
func (hearing *webViewHearing) hold(change int) int {
	webViewHearings.mu.Lock()
	defer webViewHearings.mu.Unlock()
	hearing.refs += change
	if hearing.refs > 0 {
		webViewHearings.held[hearing] = true
	} else {
		delete(webViewHearings.held, hearing)
	}
	return hearing.refs
}

// hearing gives the object to call with — its method at a place taking a
// hearing last, or before the token an event gives back — and says whether
// it took it.
func hearing(iid *windows.GUID, hears func(first uintptr, second *comObject), call func(answer uintptr) uintptr) bool {
	return (&webViewHearing{methods: &webViewHearingMethods, iid: iid, hears: hears}).given(call)
}

// hearingDone is hearing for what only ends, well or not.
func hearingDone(iid *windows.GUID, done func(result uintptr), call func(answer uintptr) uintptr) bool {
	return (&webViewHearing{methods: &webViewDoneMethods, iid: iid, hears: func(result uintptr, _ *comObject) { done(result) }}).given(call)
}

func (hearing *webViewHearing) given(call func(answer uintptr) uintptr) bool {
	hearing.hold(1)
	defer hearing.hold(-1)
	return int32(call(uintptr(unsafe.Pointer(hearing)))) >= 0
}

// hearEvent has the object tell the app an event of its own, by the place of
// the event's add method.
func hearEvent(object *comObject, add int, iid *windows.GUID, hears func(args *comObject)) bool {
	var token int64
	return hearing(iid, func(_ uintptr, args *comObject) { hears(args) }, func(answer uintptr) uintptr {
		return object.call(add, answer, uintptr(unsafe.Pointer(&token)))
	})
}

// comAs is the object by another of its interfaces, nil where it has none,
// for the caller to release.
func (object *comObject) comAs(iid *windows.GUID) *comObject {
	var as *comObject
	if object.call(comQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&as))) != 0 {
		return nil
	}
	return as
}

// comNumber reads a 32-bit number — a BOOL, an enumeration, an id — the
// object gives at its method place.
func (object *comObject) comNumber(place int) int32 {
	var number int32
	object.call(place, uintptr(unsafe.Pointer(&number)))
	return number
}

// comPart is an object the object gives at its method place, for the caller
// to release; nil for none.
func (object *comObject) comPart(place int) *comObject {
	var part *comObject
	if object.call(place, uintptr(unsafe.Pointer(&part))) != 0 {
		return nil
	}
	return part
}

// comPartAt is the one at index of the objects the object holds, as comPart.
func (object *comObject) comPartAt(place int, index uint32) *comObject {
	var part *comObject
	if object.call(place, uintptr(index), uintptr(unsafe.Pointer(&part))) != 0 {
		return nil
	}
	return part
}

func (object *comObject) release() {
	if object != nil {
		comRelease(unsafe.Pointer(object))
	}
}
