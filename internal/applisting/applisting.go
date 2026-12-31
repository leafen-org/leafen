// Package applisting is what a catalog entry carries for Leafen's list of
// apps beyond the package (the rules of the list): the app's screenshots on
// each device it is made for, and its icon of the list's size. Both kinds of
// apps' publish commands write them (leafen app publish): an entry names
// each screenshot by its address and SHA-256, and the servers that list
// the app fetch and check it before they show it.
package applisting

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp"

	"leafen.org/leafen/internal/appbuild"
)

// The devices an app may be made for.
const (
	Mobile  = "mobile"
	Desktop = "desktop"
)

// Devices are the devices in the order lists show them.
var Devices = []string{Mobile, Desktop}

// The list's bounds: at least MinShots screenshots on each device the app is
// made for, at most MaxShots, each at most MaxShotBytes; an icon of at
// least MinIconPixels square, or a drawing (SVG).
const (
	MinShots      = 2
	MaxShots      = 8
	MaxShotBytes  = 4 << 20
	MinIconPixels = 256
)

// Shot is a screenshot as an entry names it.
type Shot struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// File and data are the screenshot as read, to be written beside the catalog.
	File string `json:"-"`
	data []byte
}

var shotName = regexp.MustCompile(`^(mobile|desktop)-([0-9]{1,2})\.(png|jpe?g|webp)$`)

// Read reads a folder's screenshots by device, in order: files named
// mobile-1.png, mobile-2.png, desktop-1.webp … — PNG, JPEG or WebP.
func Read(folder string) (map[string][]Shot, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("the screenshots' folder doesn't read: %w", err)
	}
	shots := map[string][]Shot{}
	order := map[string]int{}
	for _, entry := range entries {
		match := shotName.FindStringSubmatch(strings.ToLower(entry.Name()))
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if match == nil {
			return nil, fmt.Errorf("%s: name screenshots mobile-1.png, desktop-1.png … (PNG, JPEG or WebP)", entry.Name())
		}
		data, err := appbuild.ReadAtMost(filepath.Join(folder, entry.Name()), MaxShotBytes)
		if errors.Is(err, appbuild.ErrOver) {
			return nil, fmt.Errorf("%s is over %d MiB", entry.Name(), MaxShotBytes>>20)
		}
		if err != nil {
			return nil, err
		}
		if kind := http.DetectContentType(data); kind != "image/png" && kind != "image/jpeg" && kind != "image/webp" {
			return nil, fmt.Errorf("%s isn't a PNG, JPEG or WebP picture", entry.Name())
		}
		size, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%s doesn't read as a picture: %v", entry.Name(), err)
		}
		sum := sha256.Sum256(data)
		number, _ := strconv.Atoi(match[2])
		order[entry.Name()] = number
		shots[match[1]] = append(shots[match[1]], Shot{SHA256: hex.EncodeToString(sum[:]), Width: size.Width, Height: size.Height,
			File: entry.Name(), data: data})
	}
	for device, each := range shots {
		if len(each) > MaxShots {
			return nil, fmt.Errorf("at most %d screenshots on %s", MaxShots, device)
		}
		sort.SliceStable(each, func(a, b int) bool { return order[each[a].File] < order[each[b].File] })
	}
	return shots, nil
}

// Place writes the screenshots into a catalog's folder, under
// screenshots/<id>/<version>/, and names each one's address: under base
// where given, else beside the catalog's index, which a server reads it
// against.
func Place(shots map[string][]Shot, output, id, version, base string) (map[string][]Shot, error) {
	if base != "" {
		if address, err := url.Parse(base); err != nil || address.Scheme != "https" || address.Host == "" {
			return nil, fmt.Errorf("--screenshots-url takes the https address the screenshots will be served under")
		}
	}
	folder := path.Join("screenshots", id, version)
	placed := map[string][]Shot{}
	for _, device := range Devices {
		for _, shot := range shots[device] {
			target := filepath.Join(output, filepath.FromSlash(folder), shot.File)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(target, shot.data, 0o644); err != nil {
				return nil, err
			}
			shot.URL = folder + "/" + shot.File
			if base != "" {
				shot.URL = strings.TrimSuffix(base, "/") + "/" + shot.File
			}
			placed[device] = append(placed[device], shot)
		}
	}
	return placed, nil
}

// Missing is what Leafen's list would still need of an app's screenshots
// for the devices it is made for, a line each.
func Missing(shots map[string][]Shot, devices []string) []string {
	missing := []string{}
	for _, device := range Devices {
		made := false
		for _, each := range devices {
			made = made || each == device
		}
		switch {
		case made && len(shots[device]) < MinShots:
			missing = append(missing, fmt.Sprintf("%d or more screenshots on %s (%s-1.png, %s-2.png …)", MinShots, device, device, device))
		case !made && len(shots[device]) > 0:
			missing = append(missing, fmt.Sprintf("no screenshots on %s: the app doesn't say it is made for it (devices)", device))
		}
	}
	return missing
}

// IconProblem is why an icon isn't of the list's size, "" for none: a
// drawing (SVG), or a square picture of at least MinIconPixels.
func IconProblem(name string, data []byte) string {
	if strings.EqualFold(path.Ext(name), ".svg") {
		return ""
	}
	size, _, err := image.DecodeConfig(bytes.NewReader(data))
	switch {
	case err != nil:
		return name + " doesn't read as a picture"
	case size.Width != size.Height || size.Width < MinIconPixels:
		return fmt.Sprintf("%s is %d×%d: the list takes a square icon of at least %d pixels, or a drawing (SVG)", name, size.Width, size.Height, MinIconPixels)
	}
	return ""
}
