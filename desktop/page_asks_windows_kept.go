//go:build windows

package main

import (
	"errors"
	"io/fs"
	"log"
	"net"
	"os"
	"slices"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WebView2 keeps an answer it is given in its store, by the site of the whole
// page, and from then on asks the app nothing: not for that site again, in
// this start of the app or a later one, nor for a frame of another site's in
// its pages — whose own answer it keeps as the page's. So what the app itself
// answers, and whatever it says to a frame, is kept by none, and is asked for
// each time. Answers kept before are let go of as a web view starts: earlier
// versions said yes to every site, and later no to every other one, and an
// update left it standing. What the person themselves told WebView2 stays, but
// for the one time letGoOfEarlierAnswers says.

const (
	permissionArgsPutKept     = 12 // ICoreWebView2PermissionRequestedEventArgs3
	profileSetPermission      = 15 // ICoreWebView2Profile4
	profileGetPermissions     = 16 // ICoreWebView2Profile4
	permissionsGetAt          = 3
	permissionsGetCount       = 4
	permissionSettingGetKind  = 3
	permissionSettingGetSite  = 4
	permissionSettingGetState = 5
)

var (
	iidPermissionArgs3 = windows.GUID{Data1: 0xe61670bc, Data2: 0x3dce, Data3: 0x4177,
		Data4: [8]byte{0x86, 0xd2, 0xc6, 0x29, 0xae, 0x3c, 0xb6, 0xac}}
	iidProfile4 = windows.GUID{Data1: 0x8f4ae680, Data2: 0x192e, Data3: 0x4ec8,
		Data4: [8]byte{0x83, 0x3a, 0x21, 0xcf, 0xad, 0xae, 0xf6, 0x28}}
	iidPermissionsReadHandler = windows.GUID{Data1: 0x38274481, Data2: 0xa15c, Data3: 0x4563,
		Data4: [8]byte{0x94, 0xcf, 0x99, 0x0e, 0xdc, 0x9a, 0xeb, 0x95}}
	iidPermissionSetHandler = windows.GUID{Data1: 0xfc77fb30, Data2: 0x9c9e, Data3: 0x4076,
		Data4: [8]byte{0xb8, 0xc7, 0x76, 0x44, 0xa7, 0x03, 0xca, 0x1b}}
)

// answeredByApp says whether the answer to what a site asks for is only ever
// the app's own word, and never the person's to WebView2: the location's,
// which the app has them asked for itself, and the clipboard's on the app's
// own page, which has it unasked.
func answeredByApp(kind int32, address string) bool {
	return kind == webViewAsksLocation || kind == webViewAsksClipboard && ownPageAddress(address)
}

// keepNoAnswer has WebView2 keep nothing of the answer to an ask.
func keepNoAnswer(args *comObject) {
	if fuller := args.comAs(&iidPermissionArgs3); fuller != nil {
		fuller.call(permissionArgsPutKept, 0)
		fuller.release()
	}
}

// letGoOfGiven lets go of what the store a web view is in still keeps of the
// app's own answers (answeredByApp), a yes and a no alike.
func letGoOfGiven(webView *comObject) {
	letGoOfAnswers(webView, func(kind int32, site string, _ int32) bool { return answeredByApp(kind, site) }, func() {})
}

// earlierAnswersFile says that letGoOfEarlierAnswers was done.
const earlierAnswersFile = "earlier-page-answers.json"

// givenUnasked are the kinds versions before 0.10.2 gave every site a page of
// which asked, with nothing asked of the person. The location was one more,
// and goes at each start (answeredByApp); the camera and the microphone were
// always the person's to give; and several downloads at once and sound every
// page has unasked still (askAnswered).
var givenUnasked = []int32{webViewAsksClipboard, webViewAsksNotices, webViewAsksSensors, webViewAsksFiles, webViewAsksFonts,
	webViewAsksMIDI, webViewAsksWindows}

// letGoOfEarlierAnswers lets go, once, of what those versions gave other
// sites (givenUnasked): a site asks the person the next time. What they said
// themselves since can't be told from it and goes too; what they say from now
// on stays, so it is never done again. The app's servers keep theirs: the
// messenger, the drive and the office are read into and out of there as in the
// app's own pages. Those versions had one store, the window's own.
func letGoOfEarlierAnswers(webView *comObject) {
	path, err := besideData(earlierAnswersFile)
	if err != nil {
		return
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	servers := appServerSites()
	letGoOfAnswers(webView, func(kind int32, site string, answer int32) bool {
		return answer == webViewGives && slices.Contains(givenUnasked, kind) && !ownPageAddress(site) && !servers[siteOf(site)]
	}, func() {
		if err := os.WriteFile(path, []byte("{\"letGo\":true}"), 0o600); err != nil {
			log.Printf("page asks: couldn't keep that the answers of earlier versions were let go of: %v", err)
		}
	})
}

// appServerSites are the sites of the app's servers, where they answer now
// and where they did: its own's, not up yet as the app starts, at the port it
// had the last time.
func appServerSites() map[string]bool {
	sites := map[string]bool{}
	if dir, err := localDataDir(); err == nil {
		if settings := readLocalServerSettings(dir); settings.Port > 0 {
			sites["http://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(settings.Port))] = true
		}
	}
	for _, profile := range menuBarSignIns.profiles() {
		sites[menuBarOrigin(profile)] = true
	}
	for _, address := range menuBarSignIns.everyAddress() {
		sites[address] = true
	}
	delete(sites, "")
	return sites
}

// letGoOfAnswers lets go of the answers that go, of those the store a web
// view is in keeps, and says so once that is done; never where they can't be
// read.
func letGoOfAnswers(webView *comObject, goes func(kind int32, site string, answer int32) bool, gone func()) {
	fuller := webView.comAs(&iidWebView13)
	if fuller == nil {
		return
	}
	defer fuller.release()
	part := fuller.comPart(coreWebView2GetProfile)
	if part == nil {
		return
	}
	defer part.release()
	profile := part.comAs(&iidProfile4)
	if profile == nil {
		return
	}
	asked := hearing(&iidPermissionsReadHandler, func(_ uintptr, kept *comObject) {
		defer profile.release()
		if kept == nil {
			return
		}
		// One more than the answers going: the reading itself.
		going := 1
		went := func() {
			if going--; going == 0 {
				gone()
			}
		}
		for index := range uint32(kept.comNumber(permissionsGetCount)) {
			setting := kept.comPartAt(permissionsGetAt, index)
			if setting == nil {
				continue
			}
			kind := setting.comNumber(permissionSettingGetKind)
			site, ok := argsAddress(setting, permissionSettingGetSite)
			if ok && goes(kind, site, setting.comNumber(permissionSettingGetState)) {
				going++
				letGoOfOne(profile, kind, site, went)
			}
			setting.release()
		}
		went()
	}, func(answer uintptr) uintptr { return profile.call(profileGetPermissions, answer) })
	if !asked {
		profile.release()
	}
}

// letGoOfOne lets go of one, and says so once WebView2 has, or can't: one it
// can't let go of now it never can.
func letGoOfOne(profile *comObject, kind int32, site string, went func()) {
	address, err := windows.UTF16PtrFromString(site)
	if err != nil || !hearingDone(&iidPermissionSetHandler, func(uintptr) { went() }, func(answer uintptr) uintptr {
		return profile.call(profileSetPermission, uintptr(kind), uintptr(unsafe.Pointer(address)), webViewAsksPerson, answer)
	}) {
		went()
	}
}
