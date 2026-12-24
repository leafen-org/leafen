//go:build !leafen_noapps

package platformmount

import (
	"archive/zip"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"leafen.org/leafen/internal/applisting"
	"leafen.org/leafen/internal/platform"
)

// `leafen app publish <package.zip>` writes an app on the app platform's
// entry into a catalog's folder, as it writes a page plugin's
// (internal/app's publish): apps/<id>/app.json and the package under
// releases/, which `leafen app catalog` then signs into a schema 2 index.
// The entry is its kind, the package's address and SHA-256, the key that
// signed it and its digest — what a server holds the downloaded package to
// before installing it — and what lists show: its names and line, its icon,
// what it reaches as its people, whether it gives agents something and how
// many schedules it keeps; and, as the maker or the list says, its source's
// repository and whether it is a sample; and, of the version the entry had,
// what a server too old for this one still installs (internal/applisting).

// catalogIconMaxBytes is the most of an icon an entry carries, as for a page plugin's.
const catalogIconMaxBytes = 16 << 10

// isServiceAppPackage says a file is an app on the app platform's package.
func isServiceAppPackage(file string) bool {
	archive, err := zip.OpenReader(file)
	if err != nil {
		return false
	}
	defer archive.Close()
	for _, entry := range archive.File {
		if entry.Name == platform.ManifestName {
			return true
		}
	}
	return false
}

// publishApp writes the entry and the release's copy of the package. What
// it prints to run next names the program as program does.
//
// listCategories are the list's categories, as the pages' catalog reads them
// (internal/app's appCategories): games show under the app market's Games.
var listCategories = []string{"work", "connectors", "mail", "data", "agents", "public", "games", "personal", "developer"}

func publishApp(program Program, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("publish", flag.ContinueOnError)
	output := flags.String("o", "catalog", "the folder to write into")
	flags.StringVar(output, "output", "catalog", "the folder to write into")
	packageURL := flags.String("package-url", "", "where the release will serve the package")
	category := flags.String("category", "work", "the list's category for the app: work, games, personal … (games go under Games)")
	minLeafen := flags.String("min-leafen", "", "the oldest Leafen it installs on, where its manifest names none (minLeafen)")
	screenshots := flags.String("screenshots", "", "a folder of the app's screenshots: mobile-1.png, desktop-1.png …")
	screenshotsURL := flags.String("screenshots-url", "", "where the release will serve the screenshots (default: beside the catalog)")
	listed := flags.Bool("listed", false, "hold the entry to what Leafen's list of apps requires")
	repo := flags.String("repo", "", "the source's GitHub repository, owner/name, which the app's details link to")
	example := flags.Bool("example", false, "mark the app as a sample, made to show how an app is built")
	file, rest := args[0], args[1:]
	if err := flags.Parse(rest); err != nil {
		return err
	}
	if !slices.Contains(listCategories, *category) {
		return fmt.Errorf("--category is one of %s", strings.Join(listCategories, ", "))
	}
	if address, err := url.Parse(*packageURL); *packageURL != "" && (err != nil || address.Scheme != "https" || address.Host == "") {
		return errors.New("--package-url takes the https address the release will serve the package at")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	pack, err := platform.ReadPackage(data)
	if err != nil {
		return err
	}
	if pack.SignedBy == "" {
		return errors.New("a catalog takes signed packages: `" + program.Command("app sign", file) + " --key <your key file> -o <signed.zip>` first")
	}
	manifest := pack.Manifest
	sum := sha256.Sum256(data)
	release := manifest.Slug + "-" + manifest.Version + ".zip"
	languages := []string{}
	for language := range manifest.Name {
		languages = append(languages, language)
	}
	sort.Strings(languages)
	uses := []map[string]any{}
	for service, may := range manifest.Uses.Services {
		use := map[string]any{"service": service, "may": string(may)}
		if why := manifest.Why[service]; len(why) > 0 {
			use["why"] = why
		}
		uses = append(uses, use)
	}
	sort.Slice(uses, func(a, b int) bool { return uses[a]["service"].(string) < uses[b]["service"].(string) })
	developer := ""
	if manifest.Developer != nil {
		developer = manifest.Developer.Name
	}
	entry := map[string]any{
		"kind": "service-app", "id": manifest.ID, "slug": manifest.Slug, "version": manifest.Version, "name": manifest.Name,
		"summary": manifest.Description, "developer": developer, "category": *category, "tags": []string{}, "languages": languages,
		"keyFingerprint": pack.SignedBy, "digest": pack.Digest, "uses": uses, "agent": manifest.Agent != nil,
		"schedules": len(manifest.Schedules),
		"package":   map[string]any{"url": *packageURL, "file": release, "sha256": hex.EncodeToString(sum[:]), "size": len(data)},
	}
	// The manifest's own word, which the server holds the package to; a list that said another would mislead.
	if named := manifest.MinLeafen; named != "" && *minLeafen != "" && *minLeafen != named {
		return fmt.Errorf("the manifest's minLeafen is %s, not %s: leave --min-leafen out", named, *minLeafen)
	}
	if oldest := cmp.Or(manifest.MinLeafen, *minLeafen); oldest != "" {
		entry["minLeafen"] = oldest
	}
	if *repo != "" {
		name, err := applisting.Repo(*repo)
		if err != nil {
			return err
		}
		entry["repo"] = name
	}
	if *example {
		entry["example"] = true
	}
	// Where it reaches outside through Leafen, for the review before it is installed from the list.
	if manifest.Network != nil && len(manifest.Network.Relay) > 0 {
		network := []map[string]any{}
		for _, relay := range manifest.Network.Relay {
			reach := map[string]any{"url": relay.URL}
			if relay.PrivateNetwork {
				reach["privateNetwork"] = true
			}
			if len(relay.Secrets) > 0 {
				reach["secrets"] = relay.Secrets
			}
			network = append(network, reach)
		}
		entry["network"] = network
	}
	// What else it reaches past Leafen and lets in, for the same review.
	if reaches := manifest.CatalogReaches(); reaches != nil {
		entry["reaches"] = reaches
	}
	icon, iconLeftOut := catalogIcon(pack, manifest.Icon)
	if icon != "" {
		entry["icon"] = icon
	}
	if err := listingOf(entry, listingAsked{pack: pack, folder: *screenshots, base: *screenshotsURL, output: *output,
		listed: *listed, packageURL: *packageURL, iconLeftOut: iconLeftOut}); err != nil {
		return err
	}
	entryPath := filepath.Join(*output, "apps", manifest.ID, "app.json")
	older, err := applisting.KeepOlder(*output, entryPath, entry, program.VersionChange)
	if err != nil {
		return err
	}
	encoded, _ := json.MarshalIndent(entry, "", "  ")
	releasePath := filepath.Join(*output, "releases", release)
	for _, each := range []string{entryPath, releasePath} {
		if err := os.MkdirAll(filepath.Dir(each), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(entryPath, append(encoded, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(releasePath, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s %s, an app on the app platform signed by %s\nwrote %s and %s\n", manifest.ID, manifest.Version, pack.SignedBy,
		entryPath, releasePath)
	if iconLeftOut != "" {
		fmt.Fprintf(stdout, "the entry carries no icon: %s; lists show the app's first letter\n", iconLeftOut)
	}
	if len(older) > 0 {
		fmt.Fprintln(stdout, applisting.OlderSaid(older))
	}
	fmt.Fprintf(stdout, "serve the package at its package.url, then sign the catalog: %s --key <the list key>\n", program.Command("app catalog", *output))
	if *listed {
		listLine(stdout, entry, *packageURL)
	}
	return nil
}

// catalogIcon is the package's icon as the data address an entry carries,
// or why it carries none.
func catalogIcon(pack platform.Package, icon string) (string, string) {
	data, found := pack.Files[icon]
	kind := map[string]string{".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
		".webp": "image/webp"}[strings.ToLower(path.Ext(icon))]
	switch {
	case icon == "" || !found:
		return "", "the package has no icon"
	case kind == "":
		return "", icon + " isn't a PNG, JPEG, WebP or SVG picture"
	case len(data) > catalogIconMaxBytes:
		return "", fmt.Sprintf("%s is over %d KiB, the most a catalog entry carries", icon, catalogIconMaxBytes>>10)
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(bytes.TrimSpace(data)), ""
}
