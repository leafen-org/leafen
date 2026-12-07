//go:build darwin && !ios

#import <CoreLocation/CoreLocation.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

// ---- The device's location ----
//
// A page's navigator.geolocation asks the web view's delegate whether the
// page may have the device's location, through WebKit's private delegate
// calls (WKUIDelegatePrivate); WebKit takes a delegate with no answer as a
// "no" and asks no one, and Wails' has none: a place's "현재 위치" only said
// location was refused, macOS never asked, and Leafen was never listed under
// Location Services (2026-12-04, macOS 27.2). And where it is allowed, WebKit
// on the Mac has no position of its own to give: an app gives it through
// WebKit's geolocation provider (its C API) — given none, the page's ask ran
// out of time (seen 2026-12-04 on the test app).
//
// So the app's own page (its wails: origin; never another) is answered by
// Core Location: the first ask has macOS ask the person once, with the app's
// NSLocationWhenInUseUsageDescription (scripts/mac-info-plist.mjs), and list
// Leafen under System Settings › Privacy & Security › Location Services,
// where it is turned on or off later; allowed there, the page has the
// position Core Location finds; refused there or with Location Services off,
// the page hears a refusal and says where to turn it on. The signed app also
// needs the hardened runtime's location entitlement
// (desktop/build/darwin/entitlements.plist).

// WebKit's geolocation provider, from its C API (WKGeolocationManager.h,
// WKGeolocationPosition.h, WKContext.h): the SDK exports these and a
// WKProcessPool is its WKContextRef.
typedef const void *LeafenWKTypeRef;
typedef const struct OpaqueWKGeolocationManager *LeafenWKGeolocationManagerRef;
typedef const struct OpaqueWKGeolocationPosition *LeafenWKGeolocationPositionRef;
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
extern LeafenWKGeolocationPositionRef WKGeolocationPositionCreate(double timestamp, double latitude, double longitude, double accuracy);
extern void WKRelease(LeafenWKTypeRef object);

@interface LeafenLocation : NSObject <CLLocationManagerDelegate>
@property(nonatomic, strong) CLLocationManager *locator;
// The asks waiting for the person's answer to macOS's ask.
@property(nonatomic, strong) NSMutableArray<void (^)(BOOL)> *waiting;
// The geolocation managers given the provider, and those a page is updating.
@property(nonatomic, strong) NSMutableSet<NSValue *> *provided;
@property(nonatomic, strong) NSMutableSet<NSValue *> *updating;
@end

static LeafenLocation *leafenLocation(void);

static void leafenStartUpdating(LeafenWKGeolocationManagerRef manager, const void *clientInfo) {
	LeafenLocation *location = leafenLocation();
	[location.updating addObject:[NSValue valueWithPointer:manager]];
	[location.locator startUpdatingLocation];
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

// Whether macOS lets the app have the location (on the Mac, "always" is its
// only yes); NO while it hasn't asked.
- (BOOL)allowed {
	return self.locator.authorizationStatus == kCLAuthorizationStatusAuthorizedAlways;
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

// The page's ask answered: at once where macOS has answered, else once the
// person answers macOS's ask, which the first such ask brings up.
- (void)answer:(void (^)(BOOL))decision {
	if (![CLLocationManager locationServicesEnabled]) {
		decision(NO);
		return;
	}
	if (self.locator.authorizationStatus != kCLAuthorizationStatusNotDetermined) {
		decision(self.allowed);
		return;
	}
	[self.waiting addObject:[decision copy]];
	if (self.waiting.count == 1) [self.locator requestWhenInUseAuthorization];
}

- (void)locationManagerDidChangeAuthorization:(CLLocationManager *)manager {
	if (manager.authorizationStatus == kCLAuthorizationStatusNotDetermined || !self.waiting.count) return;
	BOOL allowed = self.allowed;
	NSArray<void (^)(BOOL)> *answered = [self.waiting copy];
	[self.waiting removeAllObjects];
	for (void (^decision)(BOOL) in answered) decision(allowed);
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
	// Still looking, which Core Location says on its way to a first fix.
	if ([error.domain isEqualToString:kCLErrorDomain] && error.code == kCLErrorLocationUnknown) return;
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

static void leafenAnswerAsk(WKWebView *webView, WKSecurityOrigin *origin, void (^decision)(BOOL)) {
	if (!decision) return;
	if (!leafenOwnPage(origin) || ![webView isKindOfClass:[WKWebView class]]) {
		decision(NO);
		return;
	}
	LeafenLocation *location = leafenLocation();
	[location provide:webView];
	[location answer:decision];
}

// WebKit's ask with the asking origin and frame (macOS 12 and later).
static void leafenLocationForOrigin(id delegate, SEL command, WKWebView *webView, WKSecurityOrigin *origin, id frame,
		void (^decision)(BOOL)) {
	leafenAnswerAsk(webView, origin, decision);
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
