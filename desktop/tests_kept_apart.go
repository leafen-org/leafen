package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
)

// A test of the app's package (go test) is a program of its own, signed
// otherwise than the person's app, run on the person's computer. Left to the
// app's own places it would write into the person's data folder and beside
// it, and read the person's sign-ins from the keychain, which macOS asks the
// person about for a program they never started. So every test keeps to its
// own here, whatever it forgets to name:
//   - with no data folder named (LEAFEN_DESKTOP_DATA_DIR), its data folder and
//     all the app keeps by it are in a folder of the run's own in the
//     temporary folder (otherDataFolder, local_data.go), and so is the home
//     its cloud folders are looked for in (findSyncFolders);
//   - its secret storage is the run's memory, never the platform's
//     (platformSecretStore and the two beside it), named data folder or not,
//     unless the run says the platform's is a test one it may use
//     (LEAFEN_TEST_SECRET_STORE=1).

// testRunSecretStoreEnvironment lets a run's tests use the platform's secret
// storage, where that storage is a test one (a build machine's own keychain).
const testRunSecretStoreEnvironment = "LEAFEN_TEST_SECRET_STORE"

var testRunFolderOnce = sync.OnceValue(func() string {
	if !testing.Testing() {
		return ""
	}
	mark := make([]byte, 6)
	_, _ = rand.Read(mark)
	return filepath.Join(os.TempDir(), fmt.Sprintf("leafen-desktop-test-%d-%s", os.Getpid(), hex.EncodeToString(mark)))
})

// testRunFolder is a folder of the test run's own, made by whoever writes in
// it; "" outside a test.
func testRunFolder() string { return testRunFolderOnce() }

// testRunSecretStores are a test run's secret stores, by service, made as
// they are first asked for.
var testRunSecretStores struct {
	sync.Mutex
	stores map[string]*testRunSecrets
}

// testRunSecretStore is the store a test keeps a service's items in instead
// of the platform's; nil outside a test, and where the run lets its tests use
// the platform's.
func testRunSecretStore(service string) *testRunSecrets {
	if !testing.Testing() || os.Getenv(testRunSecretStoreEnvironment) == "1" {
		return nil
	}
	testRunSecretStores.Lock()
	defer testRunSecretStores.Unlock()
	if testRunSecretStores.stores == nil {
		testRunSecretStores.stores = map[string]*testRunSecrets{}
	}
	store := testRunSecretStores.stores[service]
	if store == nil {
		store = &testRunSecrets{items: map[string]string{}}
		testRunSecretStores.stores[service] = store
	}
	return store
}

// testRunSecrets keeps a service's items in the test run's memory.
type testRunSecrets struct {
	mu    sync.Mutex
	items map[string]string
}

func (store *testRunSecrets) load(account string) (string, bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	secret, found := store.items[account]
	return secret, found, nil
}

func (store *testRunSecrets) save(account, secret string) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.items[account] = secret
	return nil
}

func (store *testRunSecrets) forget(account string) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	delete(store.items, account)
	return nil
}

func (store *testRunSecrets) list() ([]string, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	accounts := make([]string, 0, len(store.items))
	for account := range store.items {
		accounts = append(accounts, account)
	}
	sort.Strings(accounts)
	return accounts, nil
}

// platformSecretStore is the platform's secret storage the app keeps its
// sign-ins in, sharedSecretStore where it keeps other servers' and
// accountListStore their list: the system's (systemSecretStore and the two
// beside it, by platform), a test's own in a test.
func platformSecretStore() secretStore {
	if store := testRunSecretStore(credentialService); store != nil {
		return store
	}
	return systemSecretStore()
}

func sharedSecretStore() secretStore {
	if store := testRunSecretStore(credentialService); store != nil {
		return store
	}
	return systemSharedSecretStore()
}

func accountListStore() accountStore {
	if store := testRunSecretStore(accountListService); store != nil {
		return store
	}
	return systemAccountListStore()
}
