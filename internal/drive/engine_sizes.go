package drive

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/keptzstd"
)

// engineSizes is where, among a package's files, the sizes they have whole
// are listed, as an app's build lists its own files' beside its page. A
// browser keeps a package's files for good, and one that ended while it
// wrote a file down answers with the part it had ever after: a page whose
// editor fails measures what it read against this list, and fetches anew
// what came short (shared-web/src/packageFiles.ts).
const engineSizes = "app-files.json"

// engineFile is one of a package's files: its name under ui/ and its size.
type engineFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// engineFiles are the files a package carries: one it keeps compressed by
// the name it is read at, at the size it has unpacked (engine_zstd.go).
func engineFiles(pkg enginePackage) ([]engineFile, error) {
	files := []engineFile{}
	err := fs.WalkDir(pkg.Files, "ui", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if name, packed := strings.CutSuffix(path, keptzstd.Ending); packed {
			if kept, found := engineKept(pkg, name); found {
				files = append(files, engineFile{strings.TrimPrefix(name, "ui/"), kept.Unpacked})
				return nil
			}
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files = append(files, engineFile{strings.TrimPrefix(path, "ui/"), info.Size()})
		return nil
	})
	return files, err
}

// serveEngineSizes answers the sizes of a package's files by their paths
// under its address, those the server reads from their makers among them
// (engine_fetched.go).
func serveEngineSizes(response http.ResponseWriter, address string, pkg enginePackage) {
	files, err := engineFiles(pkg)
	if err != nil {
		http.Error(response, "the editors can't be read now", http.StatusServiceUnavailable)
		return
	}
	sizes := map[string]int64{}
	for _, file := range fetchedFiles(pkg) {
		sizes[address+file.Path] = file.Size
	}
	for _, file := range files {
		sizes[address+file.Name] = file.Size
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	_ = json.NewEncoder(response).Encode(map[string]any{"sizes": sizes})
}
