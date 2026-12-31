package platform

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"leafen.org/leafen/internal/appkv"
)

// ManifestName is the manifest's name in an app's package.
const ManifestName = "leafen-service-app.json"

// SignatureName is an optional Ed25519 signature in an app's package, in the
// form of Leafen's signing keys (leafen app key): {"algorithm": "ed25519",
// "publicKey", "signature"}, base64, over signatureMessage and the
// package's digest. Its own message keeps a signature on one kind of
// package from passing for another kind's.
const SignatureName = "signature.json"

const signatureMessage = "leafen-service-app-v1\n"

// MaxPackageBytes is the most a package may be, and may unpack to.
const MaxPackageBytes = 32 << 20

// The refusals of one that is more, which `leafen app` gives before it reads one.
var (
	ErrPackageTooLarge = fmt.Errorf("the package is larger than %d MB", MaxPackageBytes>>20)
	ErrUnpacksTooLarge = fmt.Errorf("the package unpacks to more than %d MB", MaxPackageBytes>>20)
)

// The bounds of a package, kept in the platform's own file (platform.db).
const (
	maxPackageFiles   = 500
	maxMigrations     = 1000
	maxMigrationBytes = 64 << 10
	maxActions        = 200
)

var (
	slugPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,38}[a-z0-9]$`)
	idPattern          = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*){2,}$`)
	versionPattern     = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$`)
	actionPattern      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	languagePattern    = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	fingerprintPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Manifest is what an app says of itself (leafen-service-app.json): who it
// is, its screen, its worker and the actions the worker answers, and the
// steps that make and change its own SQLite file.
type Manifest struct {
	Schema  int    `json:"schema"`
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Version string `json:"version"`
	// MinLeafen is the oldest Leafen this version installs on, "" for any:
	// what a later Leafen added, an earlier one doesn't know (needs_leafen.go).
	MinLeafen string            `json:"minLeafen,omitempty"`
	Name      map[string]string `json:"name"`
	// Description says in a line what the app is for, by language, where
	// it is listed with others: the drive's apps (drive.go).
	Description map[string]string `json:"description,omitempty"`
	// Developer is who made the app: a name, an https address, and the
	// fingerprint of the key that signs its packages (SHA-256 of its public
	// key), when they are signed.
	Developer *Developer `json:"developer,omitempty"`
	Icon      string     `json:"icon"`
	Screen    string     `json:"screen"`
	Worker    string     `json:"worker"`
	Actions   []string   `json:"actions"`
	// Reads are those of the actions that change nothing, which an agent's
	// key that only reads may run: the platform holds them to it (reads.go).
	Reads []string `json:"reads,omitempty"`
	// Agent is what the app gives its people's agents (agents.go): an action
	// it doesn't name there is the person's own, on the app's screen.
	Agent *agentPart `json:"agent,omitempty"`
	// Uses are the server's services the app uses as the person at it, each
	// to read or to change too ({"pages": "read", "drive": "change"}), and
	// other apps' actions (app_uses.go): they let it the first time they open
	// the app (uses.go).
	Uses usesPart `json:"uses,omitzero"`
	// ForApps are those of its actions it opens to other apps (app_uses.go).
	ForApps []openedAction `json:"forApps,omitempty"`
	// Share is what of the app's own its people may let other Leafens take by a link (share_setups.go).
	Share *sharePart `json:"share,omitempty"`
	// Why, Devices, License and Changes are what the app says for the
	// people who choose it (about.go): why it uses each service and how,
	// the devices it is made for, its source's license, and what this
	// version changed.
	Why     map[string]map[string]string `json:"why,omitempty"`
	Devices []string                     `json:"devices,omitempty"`
	License string                       `json:"license,omitempty"`
	Changes map[string]string            `json:"changes,omitempty"`
	// Notices says the app sends notices to the people who use it (notices.go).
	Notices bool `json:"notices,omitempty"`
	// Files gives the app a place of its own in the drive, for the files its
	// people and it keep there (app_files.go).
	Files *filesPart `json:"files,omitempty"`
	// Units is unitsRead for an app that reads the drive's departments and who is in them (units.go).
	Units string `json:"units,omitempty"`
	// People is what it asks of the people here beside that (people_emails.go).
	People *peoplePart `json:"people,omitempty"`
	// Plugins says the app runs code others wrote for it, shut in on the server (run_code.go).
	Plugins bool `json:"plugins,omitempty"`
	// Jobs are the actions it runs later, by itself (later.go).
	Jobs []jobPart `json:"jobs,omitempty"`
	// Optional are the parts above and below that the app goes without where
	// this Leafen doesn't know them or the administrator doesn't open them (doors.go).
	Optional []string `json:"optional,omitempty"`
	// Schedules are what the app does at set times (schedules.go).
	Schedules []schedule `json:"schedules,omitempty"`
	// Pages are what the app shows in Leafen's pages (pages.go).
	Pages *pagesPart `json:"pages,omitempty"`
	// Drive is how it opens a person's files in the drive (drive.go).
	Drive *drivePart `json:"drive,omitempty"`
	// Network is what its worker reaches outside Leafen (network.go), and
	// Settings and Credentials what the administrator and each person give
	// it for that (connections.go).
	Network     *networkPart     `json:"network,omitempty"`
	Settings    []settingPart    `json:"settings,omitempty"`
	Credentials []credentialPart `json:"credentials,omitempty"`
	// TimeoutSeconds bounds a run of the worker, 1–60 (10 if not given), as
	// a page plugin's worker declares it: a run waiting on an outside
	// address may need more.
	TimeoutSeconds int `json:"timeoutSeconds,omitzero"`
	// MemoryMB bounds what a run of the worker holds in memory, 1–256 (64 if
	// not given), as a page plugin's worker declares it (memory.go).
	MemoryMB int `json:"memoryMb,omitzero"`
	// Webhooks are the outside services' calls it takes (hooks.go).
	Webhooks []hookPart `json:"webhooks,omitempty"`
	// Endpoints are where programs outside Leafen reach it (endpoints.go).
	Endpoints []endpointPart `json:"endpoints,omitempty"`
	// Tables are its own tables in each organization's pages, and Events
	// the changes there it hears of (tables.go).
	Tables []tablePart `json:"tables,omitempty"`
	Events []eventPart `json:"events,omitempty"`
	// KV is its in-memory store, and LongRunning the action kept running (live.go).
	KV          *appkv.Limits `json:"kv,omitempty"`
	LongRunning *longRunPart  `json:"longRunning,omitempty"`
	// Realtime are its rooms (rooms.go), and Guests who comes to them by a link (guests.go).
	Realtime *realtimePart `json:"realtime,omitempty"`
	Guests   *guestsPart   `json:"guests,omitempty"`
	// Device are the browser's features its screen asks for: camera,
	// microphone, geolocation, fullscreen, clipboard-write, screen-wake-lock,
	// compute (rooms.go).
	Device  []string `json:"device,omitempty"`
	Storage struct {
		// Migrations are SQL run once each, in order, on the app's own file;
		// a later version only adds to the list.
		Migrations []string `json:"migrations"`
	} `json:"storage"`
}

// Developer is who made an app.
type Developer struct {
	Name           string `json:"name"`
	URL            string `json:"url,omitempty"`
	KeyFingerprint string `json:"keyFingerprint,omitempty"`
}

// Package is an app's package as the platform keeps it: its manifest, its
// files by path, a digest over them, and the fingerprint of the key that
// signed it ("" for one not signed), with its signature as it came.
type Package struct {
	Manifest  Manifest
	Files     map[string][]byte
	Digest    string
	SignedBy  string
	Signature []byte
	// Without are the optional parts of its manifest this Leafen reads it without, each with why (manifest_read.go).
	Without map[string]string
}

// NameIn is the app's name in a language, else in English, else any.
func (manifest Manifest) NameIn(language string) string { return nameIn(manifest.Name, language) }

// nameIn is a name in a language, else in English, else any.
func nameIn(names map[string]string, language string) string {
	if name := names[language]; name != "" {
		return name
	}
	if base, _, cut := strings.Cut(language, "-"); cut && names[base] != "" {
		return names[base]
	}
	if name := names["en"]; name != "" || len(names) == 0 {
		return name
	}
	keys := make([]string, 0, len(names))
	for key := range names {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return names[keys[0]]
}

// readPackage reads a package from a zip's bytes and checks it: its files,
// its manifest, and its signature against the key its manifest names.
func readPackage(data []byte) (Package, error) {
	return readPackageSigned(data, false)
}

// readPackageSigned is readPackage, for a package that may be signed only
// later where signLater: one just built isn't yet, though its manifest names
// the key that will sign it.
func readPackageSigned(data []byte, signLater bool) (Package, error) {
	files, signature, err := unpack(data)
	if err != nil {
		return Package{}, err
	}
	manifest, without, err := readManifest(files)
	if err != nil {
		return Package{}, err
	}
	// Whoever builds it has the Leafen it is written for: a part that doesn't read there is written wrong.
	for name, why := range without {
		if signLater {
			return Package{}, fmt.Errorf("%s, which optional names, doesn't read: %s", name, why)
		}
	}
	pack := Package{Manifest: manifest, Files: files, Digest: digest(files), Without: without}
	named := ""
	if manifest.Developer != nil {
		named = manifest.Developer.KeyFingerprint
	}
	switch {
	case signature != nil:
		fingerprint, err := verifySignature(signature, pack.Digest)
		if err != nil {
			return Package{}, err
		}
		if fingerprint != named {
			return Package{}, errors.New("the signing key isn't the one developer.keyFingerprint names")
		}
		pack.SignedBy, pack.Signature = fingerprint, signature
	case named != "" && !signLater:
		return Package{}, errors.New("developer.keyFingerprint names a signing key, but the package isn't signed")
	}
	return pack, nil
}

// unpack reads a package's files from a zip's bytes, its signature apart.
func unpack(data []byte) (map[string][]byte, []byte, error) {
	if len(data) > MaxPackageBytes {
		return nil, nil, ErrPackageTooLarge
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, errors.New("the package isn't a zip file")
	}
	if len(archive.File) > maxPackageFiles {
		return nil, nil, fmt.Errorf("the package holds more than %d files", maxPackageFiles)
	}
	files := map[string][]byte{}
	var signature []byte
	total := int64(0)
	for _, entry := range archive.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		name := entry.Name
		if name != path.Clean(name) || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") || strings.Contains(name, "\\") {
			return nil, nil, fmt.Errorf("the package names a file outside it: %q", name)
		}
		if name != ManifestName && name != SignatureName && !strings.HasPrefix(name, "ui/") && !strings.HasPrefix(name, "workers/") &&
			!strings.HasPrefix(name, sitePrefix) && !strings.HasPrefix(name, tablesPrefix) && !strings.HasPrefix(name, runPrefix) {
			return nil, nil, fmt.Errorf("the package holds %q: files go under ui/, workers/, tables/, site/ or run/", name)
		}
		if _, twice := files[name]; twice {
			return nil, nil, fmt.Errorf("the package holds %q twice", name)
		}
		total += int64(entry.UncompressedSize64)
		if total > MaxPackageBytes {
			return nil, nil, ErrUnpacksTooLarge
		}
		opened, err := entry.Open()
		if err != nil {
			return nil, nil, fmt.Errorf("the package's %q doesn't open", name)
		}
		content, err := io.ReadAll(io.LimitReader(opened, MaxPackageBytes+1))
		_ = opened.Close()
		if err != nil || int64(len(content)) > MaxPackageBytes {
			return nil, nil, fmt.Errorf("the package's %q doesn't read", name)
		}
		if name == SignatureName {
			if signature != nil {
				return nil, nil, fmt.Errorf("the package holds %q twice", name)
			}
			signature = content
			continue
		}
		files[name] = content
	}
	return files, signature, nil
}

// check holds a manifest to the platform's rules, against its package's files.
func (manifest Manifest) check(files map[string][]byte) error {
	switch {
	case manifest.Schema != 1:
		return errors.New("schema must be 1")
	case !idPattern.MatchString(manifest.ID) || len(manifest.ID) > 100:
		return errors.New("id must be a reverse domain name, such as com.example.leave")
	case !slugPattern.MatchString(manifest.Slug):
		return errors.New("slug must be 2–40 lowercase letters, digits or dashes, starting and ending with a letter or digit")
	case !versionPattern.MatchString(manifest.Version):
		return errors.New("version must be a semantic version, such as 1.2.0")
	case manifest.MinLeafen != "" && !versionPattern.MatchString(manifest.MinLeafen):
		return errors.New("minLeafen must be the oldest version of Leafen it installs on, such as 0.10.3")
	}
	if developer := manifest.Developer; developer != nil {
		if strings.TrimSpace(developer.Name) == "" || len([]rune(developer.Name)) > 60 ||
			developer.URL != "" && !strings.HasPrefix(developer.URL, "https://") ||
			developer.KeyFingerprint != "" && !fingerprintPattern.MatchString(developer.KeyFingerprint) {
			return errors.New("developer must give a name of 1–60 characters, an https url if any, and a key's 64-digit fingerprint if any")
		}
	}
	if err := checkNames("name", manifest.Name); err != nil {
		return err
	}
	for language, line := range manifest.Description {
		if !languagePattern.MatchString(language) || strings.TrimSpace(line) == "" || len([]rune(line)) > maxDescription {
			return fmt.Errorf("description %q must be a language tag and a line of 1–%d characters", language, maxDescription)
		}
	}
	for field, file := range map[string]string{"icon": manifest.Icon, "screen": manifest.Screen} {
		if !strings.HasPrefix(file, "ui/") || files[file] == nil {
			return fmt.Errorf("%s must name a file under ui/ in the package", field)
		}
	}
	if !strings.HasPrefix(manifest.Worker, "workers/") || !strings.HasSuffix(manifest.Worker, ".wasm") || len(files[manifest.Worker]) == 0 {
		return errors.New("worker must name a .wasm file under workers/ in the package, not an empty one")
	}
	if len(manifest.Actions) == 0 || len(manifest.Actions) > maxActions {
		return fmt.Errorf("actions must name 1–%d functions of the worker", maxActions)
	}
	for index, action := range manifest.Actions {
		if !actionPattern.MatchString(action) || slices.Contains(manifest.Actions[:index], action) {
			return fmt.Errorf("action %q must be a lowercase name, given once", action)
		}
	}
	for index, action := range manifest.Reads {
		if !slices.Contains(manifest.Actions, action) || slices.Contains(manifest.Reads[:index], action) {
			return fmt.Errorf("reads %q must be one of the actions, given once", action)
		}
	}
	if err := manifest.checkAgent(); err != nil {
		return err
	}
	if err := checkUses(manifest.Uses.Services); err != nil {
		return err
	}
	if err := manifest.checkInvitations(); err != nil {
		return err
	}
	if err := manifest.checkApps(); err != nil {
		return err
	}
	if err := manifest.checkShare(); err != nil {
		return err
	}
	if err := manifest.checkAbout(); err != nil {
		return err
	}
	if err := manifest.checkPages(files); err != nil {
		return err
	}
	if err := manifest.checkDrive(files); err != nil {
		return err
	}
	if err := manifest.checkSchedules(); err != nil {
		return err
	}
	if err := manifest.checkNetwork(); err != nil {
		return err
	}
	if err := manifest.checkConnections(); err != nil {
		return err
	}
	if err := manifest.checkHooks(); err != nil {
		return err
	}
	if err := manifest.checkTables(files); err != nil {
		return err
	}
	if err := manifest.checkEndpoints(); err != nil {
		return err
	}
	if err := manifest.checkLive(); err != nil {
		return err
	}
	if err := manifest.checkRealtime(); err != nil {
		return err
	}
	if err := manifest.checkGuests(); err != nil {
		return err
	}
	if err := manifest.checkDevice(); err != nil {
		return err
	}
	if err := manifest.checkOpened(files); err != nil {
		return err
	}
	if manifest.TimeoutSeconds < 0 || manifest.TimeoutSeconds > 60 {
		return errors.New("timeoutSeconds must be 1–60")
	}
	if manifest.MemoryMB < 0 || manifest.MemoryMB > maxRunMB {
		return fmt.Errorf("memoryMb must be 1–%d", maxRunMB)
	}
	if len(manifest.Storage.Migrations) > maxMigrations {
		return fmt.Errorf("storage.migrations may hold at most %d steps", maxMigrations)
	}
	for index, step := range manifest.Storage.Migrations {
		if strings.TrimSpace(step) == "" || len(step) > maxMigrationBytes {
			return fmt.Errorf("storage.migrations[%d] must be SQL of at most %d KB", index, maxMigrationBytes>>10)
		}
	}
	return nil
}

// checkNames holds a name, in as many languages as it is given, to the rules.
func checkNames(field string, names map[string]string) error {
	if len(names) == 0 {
		return fmt.Errorf("%s must give a name in at least one language", field)
	}
	for language, name := range names {
		if !languagePattern.MatchString(language) || strings.TrimSpace(name) == "" || len([]rune(name)) > 60 {
			return fmt.Errorf("%s %q must be a language tag and a name of 1–60 characters", field, language)
		}
	}
	return nil
}

// digest is a SHA-256 over every file's path, size and digest, in order.
func digest(files map[string][]byte) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	whole := sha256.New()
	for _, name := range names {
		sum := sha256.Sum256(files[name])
		fmt.Fprintf(whole, "%s\x00%d\x00%x\n", name, len(files[name]), sum)
	}
	return hex.EncodeToString(whole.Sum(nil))
}

// CheckPackage reads a package's zip as an install would, without
// installing it: its manifest, or why it wouldn't install anywhere.
func CheckPackage(data []byte) (Manifest, error) {
	pack, err := readPackage(data)
	return pack.Manifest, err
}

// CheckBuiltPackage is CheckPackage for a package just built: one whose
// manifest names the key that signs it is checked as it will be once signed
// with it (leafen platform-app sign), the step after the build.
func CheckBuiltPackage(data []byte) (Manifest, error) {
	pack, err := readPackageSigned(data, true)
	return pack.Manifest, err
}
