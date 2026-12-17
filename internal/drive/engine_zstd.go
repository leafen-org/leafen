package drive

import (
	"io"
	"io/fs"
	"net/http"

	"leafen.org/leafen/internal/keptzstd"
	"leafen.org/leafen/internal/webscreens"
)

// A package may keep a large file zstd-compressed beside the name it has,
// which it is answered at (internal/keptzstd): the Office Editor keeps its
// engines' WebAssembly so. A browser that takes zstd gets the bytes kept; one
// that doesn't gets the file unpacked, gzipped as the package's other files
// are (engine_gzip.go), from a copy kept after the first. The lists of a
// package's files (engine_sizes.go, engine_offline.go) name it by that name,
// at the size it has unpacked, as a page reads it.

// engineKept is the file a package keeps zstd-compressed for name, if any.
func engineKept(pkg enginePackage, name string) (keptzstd.Kept, bool) {
	kept := name + keptzstd.Ending
	info, err := fs.Stat(pkg.Files, kept)
	if err != nil || info.IsDir() {
		return keptzstd.Kept{}, false
	}
	file, err := pkg.Files.Open(kept)
	if err != nil {
		return keptzstd.Kept{}, false
	}
	unpacked, err := keptzstd.UnpackedSize(file)
	_ = file.Close()
	if err != nil {
		return keptzstd.Kept{}, false
	}
	open := func() (io.ReadCloser, error) { return pkg.Files.Open(kept) }
	return keptzstd.Kept{Open: open, Size: info.Size(), Unpacked: unpacked}, true
}

// serveEngineKept answers name from the file the package keeps compressed
// for it, and says whether it keeps one.
func (service *Service) serveEngineKept(response http.ResponseWriter, request *http.Request, pkg enginePackage, name string) bool {
	kept, found := engineKept(pkg, name)
	if !found {
		return false
	}
	response.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	webscreens.AnswerEveryOrigin(response.Header())
	keptzstd.Serve(response, request, kept, engineFileType(name), func(kept keptzstd.Kept) bool {
		return service.serveEngineGzippedFrom(response, request, pkg, name, kept.Unpacking, kept.Unpacked)
	})
	return true
}
