//go:build darwin

#import <CoreLocation/CoreLocation.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <TargetConditionals.h>

// ---- The device's location ----
//
// A page's navigator.geolocation asks the web view's delegate whether the
// page may have the device's location, through WebKit's private delegate
// calls (WKUIDelegatePrivate). On the Mac, WebKit takes a delegate with no
// answer as a "no" and asks no one, and Wails' has none: a place's "현재 위치"
// only said location was refused, macOS never asked, and Leafen was never
// listed under Location Services (2026-12-04, macOS 27.2). On the iPhone,
// WebKit with no answer asks iOS and then asks again itself, in English, as
// a site named "localhost" — and a refusal there, or iOS's, held for the
// page's life: turned on in Settings, the location stayed refused until the
// app was started again (2026-12-10, iOS 27.0). And where it is allowed,
// WebKit on the Mac has no position of its own to give: an app gives it
// through WebKit's geolocation provider (its C API) — given none, the page's
// ask ran out of time (on the test app).
//
// So the app's own page (its wails: origin; never another) is answered by
// Core Location, on both: the first ask has the system ask the person once,
// with the app's NSLocationWhenInUseUsageDescription (in the person's
// language, scripts/system-ask-words.mjs), and list Leafen under the
// system's Location Services, where it is turned on or off later. WebKit's
// own answer is always yes, once the system has an answer — WebKit keeps a
// "no" for the page's life — and the provider decides each time a position
// is asked for: allowed, the page has the position Core Location finds;
// refused, or with Location Services off, it hears so in the words below
// and says where to turn it on, and once turned on there the next ask has
// it. The signed Mac app also needs the hardened runtime's location
// entitlement (desktop/build/darwin/entitlements.plist).

// What the page hears when the system doesn't let the app have the location:
// a position WebKit couldn't find, with these words, which the page reads as
// a refusal (web/src/components/database/placeCurrentPosition.ts).
static const char *leafenLocationRefused = "leafen: location not allowed";

// WebKit's geolocation provider, from its C API (WKGeolocationManager.h,
// WKGeolocationPosition.h, WKContext.h, WKString.h): the SDKs export these
// and a WKProcessPool is its WKContextRef.
typedef const void *LeafenWKTypeRef;
typedef const struct OpaqueWKGeolocationManager *LeafenWKGeolocationManagerRef;
typedef const struct OpaqueWKGeolocationPosition *LeafenWKGeolocationPositionRef;
typedef const struct OpaqueWKString *LeafenWKStringRef;
typedef struct {
	int version;
	const void *clientInfo;
} LeafenWKGeolocationProviderBase;
typedef struct {
	LeafenWKGeolocationProviderBase base;
	void (*startUpdating)(LeafenWKGeolocationManagerRef manager, const void *clientInfo);
	void (*stopUpdating)(LeafenWKGeolocationManagerRef manager, const void *clientInfo);
	void (*setEnableHighAccuracy)(LeafenWKGeolocationManagerRef manager, bool enabled, const void *clientInfo);
} LeafenWKGeolocationProviderV1;
extern LeafenWKGeolocationManagerRef WKContextGetGeolocationManager(LeafenWKTypeRef context);
extern void WKGeolocationManagerSetProvider(LeafenWKGeolocationManagerRef manager, const LeafenWKGeolocationProviderBase *provider);
extern void WKGeolocationManagerProviderDidChangePosition(LeafenWKGeolocationManagerRef manager, LeafenWKGeolocationPositionRef position);
extern void WKGeolocationManagerProviderDidFailToDeterminePosition(LeafenWKGeolocationManagerRef manager);
extern void WKGeolocationManagerProviderDidFailToDeterminePositionWithErrorMessage(LeafenWKGeolocationManagerRef manager, LeafenWKStringRef message);
extern LeafenWKGeolocationPositionRef WKGeolocationPositionCreate(double timestamp, double latitude, double longitude, double accuracy);
extern LeafenWKStringRef WKStringCreateWithUTF8CString(const char *string);
extern void WKRelease(LeafenWKTypeRef object);

@interface LeafenLocation : NSObject <CLLocationManagerDelegate>
@property(nonatomic, strong) CLLocationManager *locator;
// The page's asks waiting for the person's answer to the system's ask.
@property(nonatomic, strong) NSMutableArray<void (^)(void)> *waiting;
// The geolocation managers given the provider, and those a page is updating.
@property(nonatomic, strong) NSMutableSet<NSValue *> *provided;
@property(nonatomic, strong) NSMutableSet<NSValue *> *updating;
- (void)update;
@end

static LeafenLocation *leafenLocation(void);

static void leafenStartUpdating(LeafenWKGeolocationManagerRef manager, const void *clientInfo) {
	LeafenLocation *location = leafenLocation();
	[location.updating addObject:[NSValue valueWithPointer:manager]];
	[location update];
}

static void leafenStopUpdating(LeafenWKGeolocationManagerRef manager, const void *clientInfo) {
	LeafenLocation *location = leafenLocation();
	[location.updating removeObject:[NSValue valueWithPointer:manager]];
	if (!location.updating.count) [location.locator stopUpdatingLocation];
}

static void leafenHighAccuracy(LeafenWKGeolocationManagerRef manager, bool enabled, const void *clientInfo) {
	leafenLocation().locator.desiredAccuracy = enabled ? kCLLocationAccuracyBest : kCLLocationAccuracyHundredMeters;
}

static const LeafenWKGeolocationProviderV1 leafenProvider = {
	{1, NULL}, leafenStartUpdating, leafenStopUpdating, leafenHighAccuracy,
};

@implementation LeafenLocation
- (instancetype)init {
	if ((self = [super init])) {
		_locator = [CLLocationManager new];
		_locator.desiredAccuracy = kCLLocationAccuracyHundredMeters;
		_locator.delegate = self;
		_waiting = [NSMutableArray array];
		_provided = [NSMutableSet set];
		_updating = [NSMutableSet set];
	}
	return self;
}

// Whether the system has answered for the app (Location Services off is an answer).
- (BOOL)answered {
	return ![CLLocationManager locationServicesEnabled] || self.locator.authorizationStatus != kCLAuthorizationStatusNotDetermined;
}

// Whether the system lets the app have the location now: on the Mac
// "always" is its only yes, on the iPhone while the app is in use too.
- (BOOL)allowed {
	if (![CLLocationManager locationServicesEnabled]) return NO;
	CLAuthorizationStatus status = self.locator.authorizationStatus;
#if TARGET_OS_IPHONE
	if (status == kCLAuthorizationStatusAuthorizedWhenInUse) return YES;
#endif
	return status == kCLAuthorizationStatusAuthorizedAlways;
}

// The process pool is WebKit's one context, whatever pool a view names; its
// geolocation manager takes the provider once.
- (void)provide:(WKWebView *)webView {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
	id pool = webView.configuration.processPool;
#pragma clang diagnostic pop
	if (!pool) return;
	LeafenWKGeolocationManagerRef manager = WKContextGetGeolocationManager((__bridge LeafenWKTypeRef)pool);
	NSValue *key = [NSValue valueWithPointer:manager];
	if (!manager || [self.provided containsObject:key]) return;
	[self.provided addObject:key];
	WKGeolocationManagerSetProvider(manager, &leafenProvider.base);
}

// `ready` runs once the system has answered for the app: at once where it
// has, else after the person answers the system's ask, which the first such
// ask brings up.
- (void)whenAnswered:(void (^)(void))ready {
	if (self.answered) {
		ready();
		return;
	}
	[self.waiting addObject:[ready copy]];
	if (self.waiting.count == 1) [self.locator requestWhenInUseAuthorization];
}

// The pages updating hear a position, or why there is none, as the system
// allows now: read on every ask, so a location turned on in the system's
// settings counts from the next one.
- (void)update {
	if (!self.updating.count) return;
	if (self.allowed) {
		[self.locator startUpdatingLocation];
		return;
	}
	if (!self.answered) {
		[self whenAnswered:^{ [self update]; }];
		return;
	}
	[self.locator stopUpdatingLocation];
	LeafenWKStringRef refused = WKStringCreateWithUTF8CString(leafenLocationRefused);
	for (NSValue *each in [self.updating copy]) {
		WKGeolocationManagerProviderDidFailToDeterminePositionWithErrorMessage((LeafenWKGeolocationManagerRef)each.pointerValue, refused);
	}
	if (refused) WKRelease(refused);
}

- (void)locationManagerDidChangeAuthorization:(CLLocationManager *)manager {
	if (!self.answered) return;
	NSArray<void (^)(void)> *answered = [self.waiting copy];
	[self.waiting removeAllObjects];
	for (void (^ready)(void) in answered) ready();
	[self update];
}

- (void)locationManager:(CLLocationManager *)manager didUpdateLocations:(NSArray<CLLocation *> *)locations {
	CLLocation *last = locations.lastObject;
	if (!last) return;
	LeafenWKGeolocationPositionRef position = WKGeolocationPositionCreate(last.timestamp.timeIntervalSince1970,
		last.coordinate.latitude, last.coordinate.longitude, last.horizontalAccuracy);
	if (!position) return;
	for (NSValue *each in [self.updating copy]) {
		WKGeolocationManagerProviderDidChangePosition((LeafenWKGeolocationManagerRef)each.pointerValue, position);
	}
	WKRelease(position);
}

- (void)locationManager:(CLLocationManager *)manager didFailWithError:(NSError *)error {
	if ([error.domain isEqualToString:kCLErrorDomain]) {
		// Still looking, which Core Location says on its way to a first fix.
		if (error.code == kCLErrorLocationUnknown) return;
		// Refused: the change of the app's authorization says so too.
		if (error.code == kCLErrorDenied) {
			[self update];
			return;
		}
	}
	for (NSValue *each in [self.updating copy]) {
		WKGeolocationManagerProviderDidFailToDeterminePosition((LeafenWKGeolocationManagerRef)each.pointerValue);
	}
}
@end

static LeafenLocation *leafenLocation(void) {
	static LeafenLocation *location;
	if (!location) location = [LeafenLocation new];
	return location;
}

static BOOL leafenOwnPage(WKSecurityOrigin *origin) {
	return [origin isKindOfClass:[WKSecurityOrigin class]] && [origin.protocol isEqualToString:@"wails"];
}

// The page's ask answered: yes for the app's own page once the system has
// answered for the app (the provider then decides each time), no for any other.
static void leafenAnswerAsk(WKWebView *webView, WKSecurityOrigin *origin, void (^decision)(BOOL)) {
	if (!decision) return;
	if (!leafenOwnPage(origin) || ![webView isKindOfClass:[WKWebView class]]) {
		decision(NO);
		return;
	}
	LeafenLocation *location = leafenLocation();
	[location provide:webView];
	[location whenAnswered:^{ decision(YES); }];
}

// WebKit's ask with the asking origin and frame (macOS 12 and iOS 15 and
// later), answered as WebKit's permission decision: granted or denied —
// never "prompt", which would have WebKit ask itself.
static void leafenLocationForOrigin(id delegate, SEL command, WKWebView *webView, WKSecurityOrigin *origin, id frame,
		void (^decision)(WKPermissionDecision)) {
	if (!decision) return;
	leafenAnswerAsk(webView, origin, ^(BOOL allowed) { decision(allowed ? WKPermissionDecisionGrant : WKPermissionDecisionDeny); });
}

// The older ask, with the frame alone.
static void leafenLocationForFrame(id delegate, SEL command, WKWebView *webView, id frame, void (^decision)(BOOL)) {
	leafenAnswerAsk(webView, [frame isKindOfClass:[WKFrameInfo class]] ? ((WKFrameInfo *)frame).securityOrigin : nil, decision);
}

// leafenAnswerLocation gives a web view delegate's class both answers;
// WebKit reads which answers a delegate has when it becomes one.
void leafenAnswerLocation(Class delegate) {
	if (!delegate) return;
	class_addMethod(delegate, NSSelectorFromString(@"_webView:requestGeolocationPermissionForOrigin:initiatedByFrame:decisionHandler:"),
		(IMP)leafenLocationForOrigin, "v@:@@@@?");
	class_addMethod(delegate, NSSelectorFromString(@"_webView:requestGeolocationPermissionForFrame:decisionHandler:"),
		(IMP)leafenLocationForFrame, "v@:@@@?");
}
