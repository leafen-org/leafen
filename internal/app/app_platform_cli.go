//go:build !leafen_noapps

package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/appbuild"
	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/applisting"
	"leafen.org/leafen/internal/appwords"
	"leafen.org/leafen/internal/countwords"
)

// `leafen app` (docs/app-platform.md 18): make an app's folder, check it as
// Leafen would, pack it, sign it, try it on a throwaway local Leafen, and
// write its entry in a catalog and sign that catalog's index. A Go worker
// whose source is the folder's worker/ builds to workers/main.wasm first.

// RunAppCommand runs `leafen app …` without opening a data folder: the app
// commands work on an app's files, and dev starts its own server. Its help
// names the program by its name, as the program's own help does; the
// commands it prints name it as it is typed (leafenCommand).
func RunAppCommand(program string, args []string) int {
	root := &cobra.Command{Use: program, SilenceUsage: true}
	root.AddCommand(appCommand())
	root.SetArgs(append([]string{"app"}, args...))
	if err := root.Execute(); err != nil {
		return 1
	}
	return 0
}

func appCommand() *cobra.Command {
	command := &cobra.Command{Use: "app", Short: "Make, check, sign and try Leafen apps",
		// Reached only by a word no command under it has, or by none, which asks for what there is.
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("there's no command %s: `%s` lists what there is", appTypedCommand(args[0]), leafenCommand("app --help"))
			}
			return command.Help()
		},
	}
	command.AddCommand(appInitCommand(), appValidateCommand(), appBuildCommand(), appKeyCommand(), appSignCommand(), appDevCommand(),
		appTryCommand(), appPublishCommand(), appCatalogCommand())
	return command
}

func appFolderArgument(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "."
}

// readAppFolder builds a Go worker the folder holds and packs the folder
// into a new file in dir, with the problems Leafen would find; the caller
// moves or removes the file.
func readAppFolder(out io.Writer, folder, dir string) (appPackage, string, error) {
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return appPackage{}, "", fmt.Errorf("%s isn't a folder", folder)
	}
	if err := buildAppFolderWorker(out, folder); err != nil {
		return appPackage{}, "", err
	}
	packed, err := packAppFolderFile(folder, dir)
	if err != nil {
		return appPackage{}, "", err
	}
	pkg, err := readAppPackagePath(packed)
	if err != nil {
		_ = os.Remove(packed)
		return appPackage{}, "", err
	}
	for _, notice := range append(appFolderScreenNotices(folder, pkg.Manifest), appFolderGoingNotices(folder)...) {
		fmt.Fprintln(out, "warning: "+notice)
	}
	// What the screen's words lack (ui/locales), as an app on the app platform is told; nothing stops the package.
	manifest := map[string]any{}
	if raw, err := os.ReadFile(filepath.Join(folder, appManifestFile)); err == nil && json.Unmarshal(raw, &manifest) == nil {
		for _, note := range appwords.Notes(folder, appManifestFile, manifest) {
			fmt.Fprintln(out, "note: words: "+note+".")
		}
	}
	for _, note := range appframe.TakenByUpload(pkg.Manifest.Device) {
		fmt.Fprintln(out, "note: "+note+".")
	}
	return pkg, packed, nil
}

// buildAppFolderWorker builds worker/ (a Go module) to workers/main.wasm
// when the folder has one, as Leafen's own apps' workers are built
// (internal/appbuild). A release the go.mod names that this machine can't
// get leaves the installed Go to build it, saying the bytes may differ.
func buildAppFolderWorker(out io.Writer, folder string) error {
	source := filepath.Join(folder, "worker")
	if _, err := os.Stat(filepath.Join(source, "go.mod")); err != nil {
		return nil
	}
	target, err := filepath.Abs(filepath.Join(folder, "workers", "main.wasm"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	goMod, err := os.ReadFile(filepath.Join(source, "go.mod"))
	if err != nil {
		return err
	}
	toolchain := appbuild.Toolchain(goMod)
	if toolchain != "" {
		if err := appbuild.Available(source, toolchain); err != nil {
			fmt.Fprintf(out, "warning: go.mod names %s, which this machine can't get (%v); building with the installed Go, "+
				"so the wasm may differ from one built with %[1]s\n", toolchain, err)
			toolchain = ""
		}
	}
	if err := appbuild.Build(source, target, toolchain, out); err != nil {
		// The machine's Go only where it is the cause; else the code, which the compiler's lines above name.
		if why := appbuild.Explain(source, toolchain, err); why != nil {
			return fmt.Errorf("building the Go worker in %s: %w", source, why)
		}
		return fmt.Errorf("building the Go worker in %s failed (%v): the Go compiler's messages above say where", source, err)
	}
	fmt.Fprintf(out, "built %s → workers/main.wasm\n", source)
	return nil
}

func describeAppPackage(out io.Writer, pkg appPackage) {
	signed := "unsigned"
	if pkg.Signed {
		signed = "signed by key " + pkg.KeyFingerprint[:16] + "…"
	}
	fmt.Fprint(out, countwords.Sprintf("%s %s (%s): %d files, %d bytes, %s\nfingerprint %s\n", pkg.Manifest.ID, pkg.Manifest.Version, pagesAddress("/apps/"+pkg.Manifest.Slug),
		len(pkg.Files), pkg.Size, signed, pkg.Hash))
	if needs := appNeedsLeafen(pkg.Manifest); needs != "" {
		fmt.Fprintf(out, "note: it needs Leafen %s or later; this Leafen is %s\n", needs, leafenReleaseVersion)
	}
	// A license in another form still installs, as plugins made before the rule do; Leafen's list waits for the form.
	if problem := applisting.LicenseDoubt(pkg.Manifest.License); problem != "" {
		fmt.Fprintf(out, "warning: %s (it says %q); Leafen still installs the plugin, but its list of apps takes it only with a license in that form\n", problem, pkg.Manifest.License)
	}
	for _, notice := range appDeprecationNotices(pkg) {
		fmt.Fprintln(out, "warning: "+notice)
	}
	for _, action := range pkg.Manifest.Actions {
		if action.RunAs == "person" && pkg.Manifest.PersonAccess == "" {
			fmt.Fprintf(out, "warning: action %s runs as the person (\"runAs\": \"person\"), and is refused: the plugin has no personAccess; "+
				"give it one, or have the action run as the plugin (\"runAs\": \"app\")\n", action.Key)
		}
	}
	// What a person does on the screen their agent does too: every action is
	// an agent tool unless it says "tool": false (docs/apps.md "Agents").
	for _, action := range pkg.Manifest.Actions {
		if !action.offeredToAgents() {
			fmt.Fprintf(out, "note: action %s is kept from agents (\"tool\": false); a person's agent does what they do on the screen unless the app can't let it\n", action.Key)
		}
	}
}

// appDeprecation is something apps may still use that Leafen will remove or
// change (docs/apps.md "Versions and compatibility"): it keeps working until
// the next minor release after the one that announced it and for at least
// 90 days, and validate and build say so meanwhile. A release adds one here
// with its release notes; a security fix may close something at once.
type appDeprecation struct {
	announced string // the Leafen release that announced it
	until     string // the earliest day it may go, YYYY-MM-DD
	notice    string
	uses      func(appPackage) bool
}

// appDeprecations lists what is going.
var appDeprecations = []appDeprecation{
	// An app's frame has no origin, so no service worker reaches it or its files (in Chrome too).
	{announced: "0.1.0", until: "2027-01-05", notice: "pwa.offline does nothing — an app's frame has no origin, so no service worker can keep its files " +
		"offline; keep what a person needs in storage or the app's databases",
		uses: func(pkg appPackage) bool { return pkg.Manifest.PWA != nil && len(pkg.Manifest.PWA.Offline) > 0 }},
}

// appDeprecationNotices says what of the package Leafen will remove or change.
func appDeprecationNotices(pkg appPackage) []string {
	notices := []string{}
	for _, deprecation := range appDeprecations {
		if deprecation.uses(pkg) {
			notices = append(notices, fmt.Sprintf("%s — announced in Leafen %s; Leafen still takes it until the next minor release and at least %s",
				deprecation.notice, deprecation.announced, deprecation.until))
		}
	}
	return notices
}

// saysAppLanguages says how many languages an app's screen speaks, which isn't
// amiss in it: `leafen app dev`, which packs it at every change, leaves it out.
func saysAppLanguages(out io.Writer, folder string) {
	if spoken := appwords.Spoken(folder); spoken != "" {
		fmt.Fprintln(out, spoken)
	}
}

func appValidateCommand() *cobra.Command {
	return &cobra.Command{
		Use: "validate [folder]", Short: "Check an app's folder as Leafen checks its package", Args: appArguments("app folder", false),
		RunE: func(command *cobra.Command, args []string) error {
			pkg, packed, err := readAppFolder(command.ErrOrStderr(), appFolderArgument(args), os.TempDir())
			if err != nil {
				return err
			}
			_ = os.Remove(packed)
			describeAppPackage(command.OutOrStdout(), pkg)
			saysAppLanguages(command.ErrOrStderr(), appFolderArgument(args))
			fmt.Fprintln(command.OutOrStdout(), "ok")
			return nil
		},
	}
}

func appBuildCommand() *cobra.Command {
	output := ""
	command := &cobra.Command{
		Use: "build [folder]", Short: "Pack an app's folder: an app on the app platform into <slug>-<version>.zip, a page plugin into a .leafenapp file", Args: appArguments("app folder", false),
		RunE: func(command *cobra.Command, args []string) error {
			if err := appOutputFolder(output); err != nil {
				return err
			}
			pkg, packed, err := readAppFolder(command.ErrOrStderr(), appFolderArgument(args), filepath.Dir(output))
			if err != nil {
				return err
			}
			if output == "" {
				output = pkg.Manifest.Slug + "-" + pkg.Manifest.Version + ".leafenapp"
			}
			if err := putAppPackageFile(packed, output); err != nil {
				_ = os.Remove(packed)
				return err
			}
			describeAppPackage(command.OutOrStdout(), pkg)
			saysAppLanguages(command.ErrOrStderr(), appFolderArgument(args))
			fmt.Fprintf(command.OutOrStdout(), "wrote %s\n", output)
			return nil
		},
	}
	command.Flags().StringVarP(&output, "output", "o", "", "the file to write (default <slug>-<version>.zip for an app on the app platform, .leafenapp for a page plugin)")
	return command
}

type appKeyFile struct {
	Algorithm  string `json:"algorithm"`
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey"`
}

func appKeyCommand() *cobra.Command {
	return &cobra.Command{
		Use: "key <file>", Short: "Make a signing key and print the fingerprint the manifest names", Args: appArguments("key file to write", true),
		RunE: func(command *cobra.Command, args []string) error {
			public, private, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				return err
			}
			encoded, _ := json.MarshalIndent(appKeyFile{Algorithm: "ed25519", PublicKey: base64.StdEncoding.EncodeToString(public),
				PrivateKey: base64.StdEncoding.EncodeToString(private.Seed())}, "", "  ")
			if err := appOutputFolder(args[0]); err != nil {
				return err
			}
			file, err := os.OpenFile(args[0], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if errors.Is(err, os.ErrExist) {
				return fmt.Errorf("%s exists: a key file is never overwritten, so name a new one", args[0])
			}
			if err != nil {
				return err
			}
			if _, err := file.Write(append(encoded, '\n')); err != nil {
				_ = file.Close()
				return err
			}
			if err := file.Close(); err != nil {
				return err
			}
			digest := sha256.Sum256(public)
			fmt.Fprintf(command.OutOrStdout(), "wrote %s — keep it secret\nput this in the manifest's developer.keyFingerprint:\n%s\n", args[0],
				hex.EncodeToString(digest[:]))
			return nil
		},
	}
}

// appKeyMissing asks for the key file a command's --key leaves out, in the
// command as it is typed with the key left to give.
func appKeyMissing(path, usage string) error {
	if path == "" {
		return errors.New("give your key file with --key: " + usage + " --key <file>")
	}
	return nil
}

// readAppKeyFile reads the key a command's --key names.
func readAppKeyFile(path string) (ed25519.PrivateKey, string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", errors.New("there's no key file " + path + ": make one with `" + appTypedCommand("key", path) + "`")
	}
	if err != nil {
		return nil, "", err
	}
	key := appKeyFile{}
	if json.Unmarshal(raw, &key) != nil || key.Algorithm != "ed25519" {
		return nil, "", errors.New(path + " isn't a key `" + leafenCommand("app key") + "` made")
	}
	seed, err := base64.StdEncoding.DecodeString(key.PrivateKey)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, "", errors.New(path + " has a malformed private key")
	}
	private := ed25519.NewKeyFromSeed(seed)
	digest := sha256.Sum256(private.Public().(ed25519.PublicKey))
	return private, hex.EncodeToString(digest[:]), nil
}

func appSignCommand() *cobra.Command {
	keyPath, output := "", ""
	command := &cobra.Command{
		Use: "sign <package> --key <file>", Short: "Sign a package with your key: an app on the app platform's .zip (with -o), or a page plugin's .leafenapp", Args: appArguments("package to sign", true),
		RunE: func(command *cobra.Command, args []string) error {
			if err := appKeyMissing(keyPath, appTypedCommand("sign", args[0])); err != nil {
				return err
			}
			private, fingerprint, err := readAppKeyFile(keyPath)
			if err != nil {
				return err
			}
			if output == "" {
				output = args[0]
			}
			if err := appOutputFolder(output); err != nil {
				return err
			}
			pkg, err := signAppPackageFile(args[0], output, private, fingerprint)
			if err != nil {
				return err
			}
			describeAppPackage(command.OutOrStdout(), pkg)
			fmt.Fprintf(command.OutOrStdout(), "wrote %s\n", output)
			return nil
		},
	}
	// A flag's help names its value by the word in backquotes; the command
	// that makes the file goes by its words under `app`, as the help lists it.
	command.Flags().StringVar(&keyPath, "key", "", "the key `file` made by the app key command")
	command.Flags().StringVarP(&output, "output", "o", "", "the file to write (default: the package itself)")
	return command
}

// appPublishCommand writes a signed package's entry into a catalog's folder
// and copies the package beside it as its release file; `leafen app catalog`
// then signs the folder's index. Leafen's official catalog carries Leafen's
// own page plugins and takes no others' (leafen-org/apps): another maker
// shares the package as a file or a GitHub release, or publishes a catalog of
// their own, which administrators add by its address and list key.
func appPublishCommand() *cobra.Command {
	output, packageURL, listing := "", "", appPublishListing{}
	command := &cobra.Command{
		Use: "publish <package>", Short: "Write a signed package's entry and release file into a catalog's folder: an app on the app platform's .zip or a page plugin's .leafenapp", Args: appArguments("signed package", true),
		Long: `Write a signed package's entry and release file into a catalog's folder: an app on the app platform's .zip or a page plugin's .leafenapp.

An app on the app platform's also takes --category, the list's category for it (work, games, personal …), and --min-leafen, the oldest Leafen it installs on where its manifest names none; --devices and --changes are a page plugin's, as the other's manifest says them.`,
		RunE: func(command *cobra.Command, args []string) error {
			if address, err := url.Parse(packageURL); packageURL != "" && (err != nil || address.Scheme != "https" || address.Host == "") {
				return errors.New("--package-url takes the https address the release will serve the package at")
			}
			pkg, err := readAppPackagePath(args[0])
			if err != nil {
				return err
			}
			if !pkg.Signed {
				return errors.New("a catalog takes signed packages: run `" + appTypedCommand("sign", args[0]) + " --key <your key file>` first")
			}
			manifest := pkg.Manifest
			fileDigest, size, err := appPackageFileDigest(args[0])
			if err != nil {
				return err
			}
			release := manifest.Slug + "-" + manifest.Version + ".leafenapp"
			languages, _ := appwords.SpokenBy(packagePaths(pkg.Files), manifest.Name)
			tags := manifest.Tags
			if tags == nil {
				tags = []string{}
			}
			entry := map[string]any{
				"id": manifest.ID, "slug": manifest.Slug, "version": manifest.Version, "name": manifest.Name, "summary": appTextOrEmpty(manifest.Description),
				// The catalog's index names the developer by name (catalog.json, docs/apps.md); the key stays in the package.
				"developer": manifest.Developer.Name, "category": appOneOfOr(manifest.Category, appCategories, "work"), "tags": tags,
				"languages": languages, "network": appManifestNetworkKind(manifest), "risk": appManifestRisk(manifest),
				"package": map[string]any{"url": packageURL, "file": release, "sha256": fileDigest, "packageHash": pkg.Hash,
					"size": size},
			}
			// The entry carries the package's icon inside the signed index, so the
			// lists show it before the app is installed.
			icon, iconLeftOut := appPublishIcon(args[0], manifest.Icon)
			for name, value := range map[string]string{"minLeafen": manifest.MinLeafen, "license": manifest.License, "icon": icon} {
				if value != "" {
					entry[name] = value
				}
			}
			if err := listing.fill(entry, manifest, output, packageURL, icon, iconLeftOut); err != nil {
				return err
			}
			entryPath := filepath.Join(output, "apps", manifest.ID, "app.json")
			older, err := applisting.KeepOlder(output, entryPath, entry, appVersionChange)
			if err != nil {
				return err
			}
			encoded, _ := json.MarshalIndent(entry, "", "  ")
			releasePath := filepath.Join(output, "releases", release)
			for _, path := range []string{entryPath, releasePath} {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					return err
				}
			}
			if err := os.WriteFile(entryPath, append(encoded, '\n'), 0o644); err != nil {
				return err
			}
			if err := copyAppPackageFile(args[0], releasePath); err != nil {
				return err
			}
			out := command.OutOrStdout()
			describeAppPackage(out, pkg)
			fmt.Fprintf(out, "wrote %s and %s\n", entryPath, releasePath)
			if iconLeftOut != "" {
				fmt.Fprintf(out, "the entry carries no icon: %s; lists show the app's first letter\n", iconLeftOut)
			}
			if len(older) > 0 {
				fmt.Fprintln(out, applisting.OlderSaid(older))
			}
			if packageURL == "" {
				fmt.Fprintln(out, "serve the package at an https address and put it in package.url, then sign the catalog: "+appTypedCommand("catalog", output)+" --key <your list key>")
			} else {
				fmt.Fprintln(out, "serve the package at that address, then sign the catalog: "+appTypedCommand("catalog", output)+" --key <your list key>")
			}
			fmt.Fprintln(out, "administrators add your catalog by the address of its catalog.json and its list key (Leafen signs its official catalog itself)")
			fmt.Fprintln(out, appPagePluginPlace)
			return nil
		},
	}
	command.Flags().StringVarP(&output, "output", "o", "catalog", "the folder to write into")
	command.Flags().StringVar(&packageURL, "package-url", "", "where the release will serve the package")
	listing.flags(command)
	return command
}

// appDevVersion marks the n-th upload of a version while trying an app.
func appDevVersion(version string, n int) string {
	base, _, _ := strings.Cut(version, "-")
	return fmt.Sprintf("%s-dev.%d", base, n)
}
