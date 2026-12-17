package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// What an app shows in Leafen's pages, as its manifest names it (pages):
// blocks people put in a page, a panel beside one, and lines in the "/"
// menu and in a page's or a row's "…" menu. The seats are the pages' own:
// they keep which app and which block by the app's id and the block's key,
// as they keep a page plugin's, and draw each in a frame of the platform's —
// Prefix+"<slug>/_/place/block/<key>" or ".../place/panel" — that holds the
// app's screen as its own page does (platform-web/src/seat.ts). Here is
// what the pages are told of the apps a person may use (pagesApps).

// pagesPart is what an app shows in pages, in the fields a page plugin's
// manifest has for the same.
type pagesPart struct {
	Blocks []pagesBlock `json:"blocks,omitempty"`
	// SidePanel is a screen beside a page.
	SidePanel *pagesEntry `json:"sidePanel,omitempty"`
	// SlashItems are lines in the "/" menu: one of the blocks, or an action.
	SlashItems []pagesSlashItem `json:"slashItems,omitempty"`
	// MenuActions are lines in "…" menus that run an action where they were chosen.
	MenuActions []pagesMenuAction `json:"menuActions,omitempty"`
	// PropertyEditors draw and enter a database property's cells, as a page plugin's (seat.ts).
	PropertyEditors []pagesPropertyEditor `json:"propertyEditors,omitempty"`
}

type pagesPropertyEditor struct {
	Key    string            `json:"key"`
	Name   map[string]string `json:"name"`
	Types  []string          `json:"types"`
	Screen string            `json:"screen"`
	Height int               `json:"height,omitempty"`
}

type pagesEntry struct {
	Entry string `json:"entry"`
}

type pagesBlock struct {
	Key           string            `json:"key"`
	Name          map[string]string `json:"name"`
	Entry         string            `json:"entry"`
	DefaultHeight int               `json:"defaultHeight,omitempty"`
}

type pagesSlashItem struct {
	Key      string            `json:"key"`
	Name     map[string]string `json:"name"`
	Keywords []string          `json:"keywords,omitempty"`
	Action   string            `json:"action,omitempty"`
	Block    string            `json:"block,omitempty"`
}

type pagesMenuAction struct {
	Key    string            `json:"key"`
	Name   map[string]string `json:"name"`
	On     []string          `json:"on"`
	Action string            `json:"action"`
}

const (
	maxPagesLines      = 20
	maxKeywords        = 8
	maxKeywordRunes    = 24
	defaultBlockHeight = 320
	minBlockHeight     = 48
	maxBlockHeight     = 2000
)

// seatKeyPattern is a block's or a line's key, as the pages keep one.
var seatKeyPattern = regexp.MustCompile(`^[a-z][a-zA-Z0-9_-]{0,47}$`)

// checkPages holds what an app shows in pages to the platform's rules.
func (manifest Manifest) checkPages(files map[string][]byte) error {
	pages := manifest.Pages
	if pages == nil {
		return nil
	}
	entry := func(where, file string) error {
		if !strings.HasPrefix(file, "ui/") || files[file] == nil {
			return fmt.Errorf("%s must name a file under ui/ in the package", where)
		}
		return nil
	}
	if len(pages.Blocks) > maxPagesLines || len(pages.SlashItems) > maxPagesLines || len(pages.MenuActions) > maxPagesLines {
		return fmt.Errorf("pages may name at most %d blocks, slashItems and menuActions each", maxPagesLines)
	}
	keys := map[string]bool{}
	line := func(list, key string, name map[string]string) error {
		if !seatKeyPattern.MatchString(key) || keys[list+key] {
			return fmt.Errorf("pages.%s key %q must start with a lowercase letter, up to 48 letters, digits, dashes or underscores, given once", list, key)
		}
		keys[list+key] = true
		return checkNames("pages."+list+" "+key, name)
	}
	for _, block := range pages.Blocks {
		if err := errors.Join(line("blocks", block.Key, block.Name), entry("pages.blocks "+block.Key+" entry", block.Entry)); err != nil {
			return err
		}
		if block.DefaultHeight != 0 && (block.DefaultHeight < minBlockHeight || block.DefaultHeight > maxBlockHeight) {
			return fmt.Errorf("pages.blocks %s defaultHeight must be %d–%d", block.Key, minBlockHeight, maxBlockHeight)
		}
	}
	if pages.SidePanel != nil {
		if err := entry("pages.sidePanel.entry", pages.SidePanel.Entry); err != nil {
			return err
		}
	}
	for _, editor := range pages.PropertyEditors {
		if err := errors.Join(line("propertyEditors", editor.Key, editor.Name), entry("pages.propertyEditors "+editor.Key+" screen", editor.Screen)); err != nil {
			return err
		}
		if len(editor.Types) == 0 || slices.ContainsFunc(editor.Types, func(kind string) bool {
			return !slices.Contains([]string{"rich_text", "number", "select", "status", "multi_select", "checkbox", "url", "email", "phone"}, kind)
		}) {
			return fmt.Errorf("pages.propertyEditors %s types must be some of the property types an editor takes", editor.Key)
		}
		if editor.Height != 0 && (editor.Height < minBlockHeight || editor.Height > 480) {
			return fmt.Errorf("pages.propertyEditors %s height must be %d–480", editor.Key, minBlockHeight)
		}
	}
	for _, item := range pages.SlashItems {
		if err := line("slashItems", item.Key, item.Name); err != nil {
			return err
		}
		if (item.Action == "") == (item.Block == "") || item.Action != "" && !slices.Contains(manifest.Actions, item.Action) ||
			item.Block != "" && !keys["blocks"+item.Block] {
			return fmt.Errorf("pages.slashItems %s must name one of the app's actions or one of its blocks", item.Key)
		}
		if len(item.Keywords) > maxKeywords || slices.ContainsFunc(item.Keywords, func(word string) bool {
			return strings.TrimSpace(word) == "" || len([]rune(word)) > maxKeywordRunes
		}) {
			return fmt.Errorf("pages.slashItems %s keywords must be at most %d, of 1–%d characters", item.Key, maxKeywords, maxKeywordRunes)
		}
	}
	for _, action := range pages.MenuActions {
		if err := line("menuActions", action.Key, action.Name); err != nil {
			return err
		}
		if !slices.Contains(manifest.Actions, action.Action) {
			return fmt.Errorf("pages.menuActions %s must name one of the app's actions", action.Key)
		}
		if len(action.On) == 0 || slices.ContainsFunc(action.On, func(on string) bool { return on != "row" && on != "page" }) {
			return fmt.Errorf(`pages.menuActions %s on must be "row", "page" or both`, action.Key)
		}
	}
	return nil
}

// entryOf is the screen an app draws at a place of a page ("block/<key>" or
// "panel"), false where it has none.
func (manifest Manifest) entryOf(place string) (string, bool) {
	if place == driveService && manifest.Drive != nil {
		return manifest.Drive.Open, true
	}
	if manifest.Pages == nil {
		return "", false
	}
	if place == "panel" && manifest.Pages.SidePanel != nil {
		return manifest.Pages.SidePanel.Entry, true
	}
	if key, editor := strings.CutPrefix(place, "propertyEditor/"); editor {
		for _, each := range manifest.Pages.PropertyEditors {
			if each.Key == key {
				return each.Screen, true
			}
		}
		return "", false
	}
	key, block := strings.CutPrefix(place, "block/")
	for _, each := range manifest.Pages.Blocks {
		if block && each.Key == key {
			return each.Entry, true
		}
	}
	return "", false
}

// pagesApp is an app as the pages are told of it, named in its reader's language.
type pagesApp struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Icon    string `json:"icon"`
	Version string `json:"version"`
	// Allowed says whether the person let the app do all it asks to as them.
	Allowed         bool            `json:"allowed"`
	Blocks          []pagesBlockOf  `json:"blocks"`
	SidePanel       bool            `json:"sidePanel"`
	SlashItems      []pagesSlashOf  `json:"slashItems"`
	MenuActions     []pagesActionOf `json:"menuActions"`
	PropertyEditors []pagesEditorOf `json:"propertyEditors"`
}

type pagesEditorOf struct {
	Key    string   `json:"key"`
	Name   string   `json:"name"`
	Types  []string `json:"types"`
	Height int      `json:"height"`
}

type pagesBlockOf struct {
	Key           string `json:"key"`
	Name          string `json:"name"`
	DefaultHeight int    `json:"defaultHeight"`
}

type pagesSlashOf struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Keywords []string `json:"keywords"`
	Action   string   `json:"action,omitempty"`
	Block    string   `json:"block,omitempty"`
}

type pagesActionOf struct {
	Key    string   `json:"key"`
	Name   string   `json:"name"`
	On     []string `json:"on"`
	Action string   `json:"action"`
}

// pagesApps answers the apps a person may use that show something in pages.
func (service *Service) pagesApps(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	language := service.language(ctx, identity.UserID)
	apps, usable := []pagesApp{}, service.usable(ctx, identity.UserID)
	for _, app := range service.installedApps() {
		if app.manifest.Pages == nil || !app.runs() || !usable(app) {
			continue
		}
		shown, err := service.pagesAppOf(ctx, app, identity, language)
		if err != nil {
			refuse(response, http.StatusInternalServerError, "apps_unread", "The apps couldn't be read.")
			return
		}
		apps = append(apps, shown)
	}
	answer(response, map[string]any{"apps": apps})
}

func (service *Service) pagesAppOf(ctx context.Context, app *installed, person account.Identity, language string) (pagesApp, error) {
	manifest, pages := app.manifest, app.manifest.Pages
	held, err := service.allowed(ctx, app, person.UserID)
	if err != nil {
		return pagesApp{}, err
	}
	shown := pagesApp{ID: manifest.ID, Slug: manifest.Slug, Name: manifest.NameIn(language), Version: manifest.Version,
		Icon:    service.screenAddress(manifest.Slug, person.UserID, manifest.Icon),
		Allowed: held.Covers(asking(service.uses(ctx, manifest.Uses, ""))), SidePanel: pages.SidePanel != nil,
		Blocks: []pagesBlockOf{}, SlashItems: []pagesSlashOf{}, MenuActions: []pagesActionOf{}, PropertyEditors: []pagesEditorOf{}}
	for _, editor := range pages.PropertyEditors {
		height := editor.Height
		if height == 0 {
			height = 240
		}
		shown.PropertyEditors = append(shown.PropertyEditors, pagesEditorOf{Key: editor.Key, Name: nameIn(editor.Name, language),
			Types: append([]string{}, editor.Types...), Height: height})
	}
	for _, block := range pages.Blocks {
		height := block.DefaultHeight
		if height == 0 {
			height = defaultBlockHeight
		}
		shown.Blocks = append(shown.Blocks, pagesBlockOf{Key: block.Key, Name: nameIn(block.Name, language), DefaultHeight: height})
	}
	for _, item := range pages.SlashItems {
		shown.SlashItems = append(shown.SlashItems, pagesSlashOf{Key: item.Key, Name: nameIn(item.Name, language),
			Keywords: append([]string{}, item.Keywords...), Action: item.Action, Block: item.Block})
	}
	for _, action := range pages.MenuActions {
		shown.MenuActions = append(shown.MenuActions, pagesActionOf{Key: action.Key, Name: nameIn(action.Name, language),
			On: append([]string{}, action.On...), Action: action.Action})
	}
	return shown, nil
}

// seat is where in a page an action was run from, as the page says it:
// what the app's screen there sent, not what anyone may read.
type seat struct {
	Page  string `json:"page,omitempty"`
	Block string `json:"block,omitempty"`
	Row   string `json:"row,omitempty"`
}

// seatOf reads where an action was run from.
func seatOf(request *http.Request) (seat, bool) {
	query := request.URL.Query()
	from := seat{Page: query.Get("page"), Block: query.Get("block"), Row: query.Get("row")}
	for _, id := range []string{from.Page, from.Block, from.Row} {
		if len(id) > 100 {
			return seat{}, false
		}
	}
	return from, from != seat{}
}

// PagesListing is an app that shows in Leafen's pages, as an organization's
// settings list it to turn it off there (pagesListed).
type PagesListing struct {
	ID, Slug, Name, Icon string
}

// PagesListed are the installed apps that show in Leafen's pages: for a
// person, those they may use; with all, every one, for an organization's
// administrator, who turns an app off in their organization's pages whether
// they use it or not — the program says who is one. Each is named in that
// person's language, with its icon where its files open to them, the first
// letter of its name otherwise. The platform off, there are none.
func (service *Service) PagesListed(ctx context.Context, userID string, all bool) []PagesListing {
	if !service.Answers(ctx) {
		return nil
	}
	language, usable, listed := service.language(ctx, userID), service.usable(ctx, userID), []PagesListing{}
	for _, app := range service.installedApps() {
		if app.manifest.Pages == nil {
			continue
		}
		mine := usable(app)
		if !all && (!mine || !app.runs()) {
			continue
		}
		listing := PagesListing{ID: app.manifest.ID, Slug: app.manifest.Slug, Name: app.manifest.NameIn(language)}
		if mine || service.mayOpenFiles(ctx, app, userID) {
			listing.Icon = service.screenAddress(app.manifest.Slug, userID, app.manifest.Icon)
		}
		listed = append(listed, listing)
	}
	return listed
}
