package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// localDataDirEnvironment points a development build at other data than the
// person's own.
const localDataDirEnvironment = "LEAFEN_DESKTOP_DATA_DIR"

// localDataDir is where the app keeps its local workspace, made if it
// isn't there yet.
func localDataDir() (string, error) {
	dir, err := localDataPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// localDataPath is where the app keeps its local workspace: the person's
// own application data, closed to other users of the machine; on a phone,
// the app's own storage; a development build's or a test's own folder
// (otherDataFolder).
func localDataPath() (string, error) {
	if dir := otherDataFolder(); dir != "" {
		return dir, nil
	}
	if storage := application.Mobile.StoragePath(); storage != "" {
		return filepath.Join(storage, "local"), nil
	}
	base, err := applicationDataFolder()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Leafen", "local"), nil
}

// otherDataFolder is a data folder kept apart from the person's own app's:
// the one a development build was pointed at (LEAFEN_DESKTOP_DATA_DIR), else,
// in a test, the test run's own (tests_kept_apart.go); "" for the person's
// own app. Everything the app keeps by its data folder — the files beside it,
// the update's copy, its one running app — follows.
func otherDataFolder() string {
	if dir := os.Getenv(localDataDirEnvironment); dir != "" {
		return dir
	}
	if run := testRunFolder(); run != "" {
		return filepath.Join(run, "local")
	}
	return ""
}

// dataDigest tells a development build's data folder (LEAFEN_DESKTOP_DATA_DIR)
// from another's; "" for the person's own app, which sets none. A test that
// names none keeps the plain names too: its folder is its own and its secret
// items are in its own memory (tests_kept_apart.go).
func dataDigest() string {
	dir := os.Getenv(localDataDirEnvironment)
	if dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(dir))
	return hex.EncodeToString(sum[:6])
}

// besideData is where the app keeps a file of its own beside its data folder
// — its first start's choices, whether its window starts on the pages —, so that a
// restore leaves them. A development build pointed at other data names its
// own by that folder's digest, as it does its secret items (appItemAccount):
// data folders side by side in one folder shared them, and one started on a
// new data folder opened the other's tabs on "페이지 찾지 못함" (the Windows
// VM, 2026-12-06).
func besideData(name string) (string, error) {
	local, err := localDataDir()
	if err != nil {
		return "", err
	}
	if digest := dataDigest(); digest != "" {
		extension := filepath.Ext(name)
		name = strings.TrimSuffix(name, extension) + "-" + digest + extension
	}
	return filepath.Join(filepath.Dir(local), name), nil
}

// webViewDataPath is the folder a Windows window keeps its pages' storage in:
// WebView2's own for the person's app (""), and beside its data folder for a
// development build pointed at other data — sharing the person's app's and
// every other build's, a new data folder's window opened another's server
// (the Windows VM, 2026-12-06).
func webViewDataPath() string {
	if dataDigest() == "" {
		return ""
	}
	path, err := besideData("WebView2")
	if err != nil {
		return ""
	}
	return path
}

const localProfilePath = "/leafen-local/profile"

// localPage is the app's own page, which only the app's window loads: the
// web build it carries, opened at once, and the local profile it asks for —
// what profile says now (the app's own server, why it couldn't start, or
// that the first screens show). It always answers 200: Android's window
// takes no other answer from the app's page.
func localPage(dist fs.FS, profile func() map[string]string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(localProfilePath, func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Cache-Control", "no-store")
		response.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(response).Encode(profile())
	})
	mux.Handle("/", singlePageFiles(dist))
	return mux
}

// singlePageFiles serves the web build, and its page for any address that
// isn't one of its files, the page routing it itself. The page is served
// as itself too when asked for by name, as Android's window asks, where the
// file server would redirect.
func singlePageFiles(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		name := strings.TrimPrefix(path.Clean(request.URL.Path), "/")
		if info, err := fs.Stat(dist, name); err != nil || info.IsDir() || name == "index.html" {
			request = request.Clone(request.Context())
			request.URL.Path = "/"
		}
		files.ServeHTTP(response, request)
	})
}
