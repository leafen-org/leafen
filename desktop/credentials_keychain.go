//go:build darwin

package main

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <stdlib.h>
#include <string.h>
#include <Security/Security.h>

// A generic password item of the app's service, for one account (every
// account where it is NULL), in an access group where one is named.
static CFMutableDictionaryRef leafenItemQuery(const char *service, const char *account, const char *group) {
	CFMutableDictionaryRef query = CFDictionaryCreateMutable(NULL, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFStringRef serviceRef = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFDictionarySetValue(query, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(query, kSecAttrService, serviceRef);
	CFRelease(serviceRef);
	if (account != NULL) {
		CFStringRef accountRef = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
		CFDictionarySetValue(query, kSecAttrAccount, accountRef);
		CFRelease(accountRef);
	}
	if (group != NULL && group[0] != 0) {
		CFStringRef groupRef = CFStringCreateWithCString(NULL, group, kCFStringEncodingUTF8);
		CFDictionarySetValue(query, kSecAttrAccessGroup, groupRef);
		CFRelease(groupRef);
	}
	return query;
}

static OSStatus leafenKeychainLoad(const char *service, const char *group, const char *account, char **secret, int *length) {
	CFMutableDictionaryRef query = leafenItemQuery(service, account, group);
	CFDictionarySetValue(query, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(query, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef result = NULL;
	OSStatus status = SecItemCopyMatching(query, &result);
	CFRelease(query);
	if (status != errSecSuccess) return status;
	CFDataRef data = (CFDataRef)result;
	*length = (int)CFDataGetLength(data);
	*secret = malloc(*length > 0 ? *length : 1);
	CFDataGetBytes(data, CFRangeMake(0, *length), (UInt8 *)*secret);
	CFRelease(result);
	return errSecSuccess;
}

static OSStatus leafenKeychainSave(const char *service, const char *group, const char *account, const char *secret, int length) {
	CFDataRef data = CFDataCreate(NULL, (const UInt8 *)secret, length);
	CFMutableDictionaryRef query = leafenItemQuery(service, account, group);
	CFMutableDictionaryRef update = CFDictionaryCreateMutable(NULL, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(update, kSecValueData, data);
	OSStatus status = SecItemUpdate(query, update);
	if (status == errSecItemNotFound) {
		CFDictionarySetValue(query, kSecValueData, data);
		// Readable once the device is first unlocked, and never restored to
		// another device.
		CFDictionarySetValue(query, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly);
		status = SecItemAdd(query, NULL);
	}
	CFRelease(update);
	CFRelease(query);
	CFRelease(data);
	return status;
}

static OSStatus leafenKeychainForget(const char *service, const char *group, const char *account) {
	CFMutableDictionaryRef query = leafenItemQuery(service, account, group);
	OSStatus status = SecItemDelete(query);
	CFRelease(query);
	return status;
}

// The accounts of the service's items, each followed by a newline. Only
// their names are read, which macOS gives without asking.
static OSStatus leafenKeychainList(const char *service, const char *group, char **accounts, int *length) {
	CFMutableDictionaryRef query = leafenItemQuery(service, NULL, group);
	CFDictionarySetValue(query, kSecReturnAttributes, kCFBooleanTrue);
	CFDictionarySetValue(query, kSecMatchLimit, kSecMatchLimitAll);
	CFTypeRef result = NULL;
	OSStatus status = SecItemCopyMatching(query, &result);
	CFRelease(query);
	*accounts = NULL;
	*length = 0;
	if (status != errSecSuccess) return status;
	CFMutableStringRef joined = CFStringCreateMutable(NULL, 0);
	CFArrayRef items = (CFArrayRef)result;
	for (CFIndex i = 0; i < CFArrayGetCount(items); i++) {
		CFDictionaryRef item = (CFDictionaryRef)CFArrayGetValueAtIndex(items, i);
		CFTypeRef account = CFDictionaryGetValue(item, kSecAttrAccount);
		if (account == NULL || CFGetTypeID(account) != CFStringGetTypeID()) continue;
		CFStringAppend(joined, (CFStringRef)account);
		CFStringAppend(joined, CFSTR("\n"));
	}
	CFRelease(result);
	CFIndex size = CFStringGetMaximumSizeForEncoding(CFStringGetLength(joined), kCFStringEncodingUTF8) + 1;
	*accounts = malloc(size);
	if (!CFStringGetCString(joined, *accounts, size, kCFStringEncodingUTF8)) (*accounts)[0] = 0;
	*length = (int)strlen(*accounts);
	CFRelease(joined);
	return errSecSuccess;
}
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"
)

// keychainAccessGroup is the keychain access group the app keeps its other
// servers' sign-ins and their list in, where its build names one: a phone
// app's build names the group the apps of one maker share, so each of them
// signs in with the sign-ins the others kept. Empty, as on a Mac, the items
// are the app's own, as they always were. The app's own server's sign-in
// and the proxy's password stay the app's own either way.
var keychainAccessGroup string

// keychainStore keeps sign-ins in the Keychain (macOS and iOS): the items
// of one service, in an access group when it names one.
type keychainStore struct {
	service string
	group   string
}

func systemSecretStore() secretStore { return keychainStore{service: credentialService} }

// systemSharedSecretStore keeps other servers' sign-ins.
func systemSharedSecretStore() secretStore {
	return keychainStore{service: credentialService, group: keychainAccessGroup}
}

// systemAccountListStore keeps the list of other servers' accounts.
func systemAccountListStore() accountStore {
	return keychainStore{service: accountListService, group: keychainAccessGroup}
}

func keychainError(status C.OSStatus) error {
	return fmt.Errorf("keychain status %d", int(status))
}

// names gives the service and group for C, and the way to free them.
func (store keychainStore) names() (*C.char, *C.char, func()) {
	service, group := C.CString(store.service), C.CString(store.group)
	return service, group, func() {
		C.free(unsafe.Pointer(service))
		C.free(unsafe.Pointer(group))
	}
}

func (store keychainStore) load(account string) (string, bool, error) {
	service, group, free := store.names()
	defer free()
	name := C.CString(account)
	defer C.free(unsafe.Pointer(name))
	var secret *C.char
	var length C.int
	status := C.leafenKeychainLoad(service, group, name, &secret, &length)
	if status == C.errSecItemNotFound {
		return "", false, nil
	}
	if status != C.errSecSuccess {
		return "", false, keychainError(status)
	}
	defer C.free(unsafe.Pointer(secret))
	return C.GoStringN(secret, length), true, nil
}

func (store keychainStore) save(account, secret string) error {
	service, group, free := store.names()
	defer free()
	name, value := C.CString(account), C.CString(secret)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(value))
	if status := C.leafenKeychainSave(service, group, name, value, C.int(len(secret))); status != C.errSecSuccess {
		return keychainError(status)
	}
	return nil
}

func (store keychainStore) forget(account string) error {
	service, group, free := store.names()
	defer free()
	name := C.CString(account)
	defer C.free(unsafe.Pointer(name))
	status := C.leafenKeychainForget(service, group, name)
	if status != C.errSecSuccess && status != C.errSecItemNotFound {
		return keychainError(status)
	}
	return nil
}

func (store keychainStore) list() ([]string, error) {
	service, group, free := store.names()
	defer free()
	var accounts *C.char
	var length C.int
	status := C.leafenKeychainList(service, group, &accounts, &length)
	if status == C.errSecItemNotFound {
		return nil, nil
	}
	if status != C.errSecSuccess {
		return nil, keychainError(status)
	}
	defer C.free(unsafe.Pointer(accounts))
	var names []string
	for _, name := range strings.Split(C.GoStringN(accounts, length), "\n") {
		if name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}
