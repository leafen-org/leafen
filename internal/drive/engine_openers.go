package drive

import (
	"context"
	"encoding/json"
	"io/fs"
	"path"
	"strings"
)

// The office opens a page's Word, Excel, PowerPoint and Hangul files too, in
// the screen its engine packages carry for it (ui/index.html, which speaks
// the app SDK's file opening): the documents offer each kind beside the apps
// installed for it, open the screen in the window a file opens in, and make
// a library's new document from the package's blank file
// (internal/app service_file_openers.go). What each opens and the blank
// files it starts are the package manifest's (surfaces.fileOpeners); each is
// called by the office's name, as the office is called on the server
// (app.Service's Names), not by the app its package once was.

// FileOpener is a kind of a page's files the office opens.
type FileOpener struct {
	// Key names it among the office's, and Slug the screen it opens in.
	Key, Slug string
	// Home is the office's home of the files it opens (engineHomes).
	Home string
	// Types are the endings and media types it opens.
	Types []string
	// Edit says it saves a file back.
	Edit bool
	// Alpha says its editors are still in alpha (enginesInAlpha).
	Alpha bool
	// NewFiles are the blank files it starts.
	NewFiles []NewFile
	// Screen is where its screen is for a person.
	Screen func(ctx context.Context, userID string) (string, error)
}

// NewFile is a blank file of a kind an opener starts.
type NewFile struct {
	Type     string
	Name     map[string]string
	Template func(ctx context.Context, userID string) ([]byte, error)
}

// openerManifest is what a package's manifest says of its file openers.
type openerManifest struct {
	Slug     string `json:"slug"`
	Surfaces struct {
		FileOpeners []struct {
			Key      string   `json:"key"`
			Types    []string `json:"types"`
			Entry    string   `json:"entry"`
			Edit     bool     `json:"edit"`
			NewFiles []struct {
				Type     string            `json:"type"`
				Name     map[string]string `json:"name"`
				Template string            `json:"template"`
			} `json:"newFiles"`
		} `json:"fileOpeners"`
	} `json:"surfaces"`
}

// engineManifestFiles are the packages' files by name, as the program
// carries them, for their manifests: what they open doesn't change with a
// development folder's screen (engine_dev.go).
var engineManifestFiles = map[string]func() fs.FS{"office": craftFiles, "hwp": hwpFiles}

// engineHomes are where the office lists each package's files: an address
// or a sidebar shortcut kept to the app a package once was leads there — the
// Hangul editor's to the Hangul files' home, the Word, Excel and PowerPoint
// editors' to the office's first (/office/, the documents').
var engineHomes = map[string]string{"office": "/office/", "hwp": "/office/hwp"}

// enginesInAlpha are the packages whose editors are still in alpha: a page's
// file window opened in them says so, as the office's own screens do. Craft's
// Word, Excel and PowerPoint editors are; rhwp's Hangul editor isn't.
var enginesInAlpha = map[string]bool{"office": true}

// FileOpeners are the kinds of a page's files the office opens, each
// package's in the order its manifest lists them, Word, Excel and
// PowerPoint's before Hangul's.
func (service *Service) FileOpeners() []FileOpener {
	openers := []FileOpener{}
	for _, pack := range []string{"office", "hwp"} {
		raw, err := fs.ReadFile(engineManifestFiles[pack](), "leafen-app.json")
		manifest := openerManifest{}
		if err != nil || json.Unmarshal(raw, &manifest) != nil {
			// The program carries its packages: one it can't read is its build's mistake, and opens nothing.
			continue
		}
		for _, declared := range manifest.Surfaces.FileOpeners {
			entry, ok := strings.CutPrefix(path.Clean(declared.Entry), "ui/")
			if !ok {
				continue
			}
			opener := FileOpener{Key: declared.Key, Slug: manifest.Slug, Home: engineHomes[pack], Edit: declared.Edit, Alpha: enginesInAlpha[pack],
				Types: lowered(declared.Types),
				Screen: func(ctx context.Context, userID string) (string, error) {
					return service.openerScreen(ctx, userID, pack, entry)
				}}
			for _, made := range declared.NewFiles {
				template := path.Clean(made.Template)
				opener.NewFiles = append(opener.NewFiles, NewFile{Type: strings.ToLower(made.Type), Name: made.Name,
					Template: func(ctx context.Context, userID string) ([]byte, error) {
						return service.blank(ctx, userID, pack, template)
					}})
			}
			openers = append(openers, opener)
		}
	}
	return openers
}

func lowered(list []string) []string {
	out := make([]string, len(list))
	for at, one := range list {
		out[at] = strings.ToLower(one)
	}
	return out
}

// openerScreen is where a package's screen for opening a page's file is for
// a person: its file under the package's address for them, which a page
// frames with no origin of its own, as an app's file screen is.
func (service *Service) openerScreen(ctx context.Context, userID, pack, entry string) (string, error) {
	pkg, found, err := service.engineFor(ctx, userID, pack)
	if err != nil || !found {
		return "", err
	}
	key, err := service.engineKey(ctx)
	if err != nil {
		return "", err
	}
	return engineRoot + pkg.Hash + "/" + engineAddress(key, userID, pkg.Hash) + "/" + entry, nil
}

// blank is a package's blank file for a person, in the language they read
// Leafen in where it is a Word file, a spreadsheet or a presentation
// (engine_template_language.go), as the drive's New makes one.
func (service *Service) blank(ctx context.Context, userID, pack, template string) ([]byte, error) {
	pkg, found, err := service.engineFor(ctx, userID, pack)
	if err != nil || !found {
		return nil, err
	}
	data, err := fs.ReadFile(pkg.Files, template)
	if err != nil {
		return nil, err
	}
	name := path.Base(template)
	if _, written := map[string]bool{"blank.docx": true, "blank.xlsx": true, "blank.pptx": true}[name]; written && service.checks.Language != nil {
		if code, err := service.checks.Language(ctx, userID); err == nil {
			if theirs := blankInLanguage(name, data, code); theirs != nil {
				return theirs, nil
			}
		}
	}
	return data, nil
}
