//go:build !leafen_noapps

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// An app installed from a GitHub repository's release, outside any catalog
// and so unreviewed (the rules of Leafen's list of apps: an administrator may
// install an app by its repository's address). The address is the
// repository's (owner/name, https://github.com/owner/name), a release's
// (…/releases/tag/<tag>, …/releases/latest) or a package's
// (…/releases/download/<tag>/<file>). The server asks GitHub for that
// release, the newest when none is named, and downloads its one package of
// the kind asked — a .zip for an app on the app platform, a .leafenapp for
// a page plugin —; a release holding several of a kind is installed by its
// package's address. GitHub answers a server without a token of its own some
// sixty times an hour.

// appGitHubRefusal is why a release's package wasn't brought, its kind and
// words as a refusal's (errAppInputInvalid, errAppCatalogUnreachable), with
// the code of its reason: both kinds' screens say it in the reader's words.
type appGitHubRefusal struct {
	code string
	error
}

func (refusal appGitHubRefusal) Unwrap() error { return refusal.error }

// appGitHubAPI is where GitHub answers what a repository's releases hold.
var appGitHubAPI = "https://api.github.com"

var appGitHubRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

func init() {
	serviceGitHubPackage = githubServicePackage
	serviceVersionChange = appVersionChange
}

// appGitHubAddress is a release an administrator named: its repository
// (owner/name), its tag ("" for the newest) and its package's file ("" for
// the release's one package of the kind asked).
type appGitHubAddress struct {
	Repo, Tag, File string
}

// readAppGitHubAddress reads a repository's, a release's or a package's
// address on GitHub, or owner/name.
func readAppGitHubAddress(text string) (appGitHubAddress, error) {
	rest := strings.TrimSpace(text)
	if cut := strings.IndexAny(rest, "?#"); cut >= 0 {
		rest = rest[:cut]
	}
	rest = strings.TrimSuffix(rest, "/")
	for _, prefix := range []string{"https://github.com/", "https://www.github.com/", "github.com/", "www.github.com/"} {
		if len(rest) >= len(prefix) && strings.EqualFold(rest[:len(prefix)], prefix) {
			rest = rest[len(prefix):]
			break
		}
	}
	parts := strings.Split(rest, "/")
	refused := appGitHubRefusal{errorCodeAppGitHubAddressInvalid, refuse(errAppInputInvalid, "give the repository as owner/name or its address on GitHub — a release's, or its package's (…/releases/download/<tag>/<file>), names that one")}
	if len(parts) < 2 {
		return appGitHubAddress{}, refused
	}
	address := appGitHubAddress{Repo: parts[0] + "/" + strings.TrimSuffix(parts[1], ".git")}
	if !appGitHubRepoPattern.MatchString(address.Repo) {
		return appGitHubAddress{}, refused
	}
	unescaped := func(part string) string {
		text, err := url.PathUnescape(part)
		if err != nil {
			return ""
		}
		return text
	}
	switch {
	case len(parts) == 2, len(parts) == 4 && parts[2] == "releases" && parts[3] == "latest":
	case len(parts) == 5 && parts[2] == "releases" && parts[3] == "tag":
		address.Tag = unescaped(parts[4])
	case len(parts) == 6 && parts[2] == "releases" && parts[3] == "download":
		address.Tag, address.File = unescaped(parts[4]), unescaped(parts[5])
	default:
		return appGitHubAddress{}, refused
	}
	if (len(parts) >= 5 && address.Tag == "") || (len(parts) == 6 && address.File == "") ||
		strings.ContainsAny(address.Tag+address.File, "/\\\x00") {
		return appGitHubAddress{}, refused
	}
	return address, nil
}

// appGitHubRelease is a release as GitHub answers it.
type appGitHubRelease struct {
	Tag    string           `json:"tag_name"`
	Assets []appGitHubAsset `json:"assets"`
}

type appGitHubAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// fetchAppGitHubRelease asks GitHub for a release: the one tagged, or the newest.
func fetchAppGitHubRelease(ctx context.Context, address appGitHubAddress) (appGitHubRelease, error) {
	endpoint := appGitHubAPI + "/repos/" + address.Repo + "/releases/latest"
	if address.Tag != "" {
		endpoint = appGitHubAPI + "/repos/" + address.Repo + "/releases/tags/" + url.PathEscape(address.Tag)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return appGitHubRelease{}, errAppCatalogAddressRefused
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := appCatalogClient.Do(request)
	silent := func(format string, args ...any) error {
		return appGitHubRefusal{errorCodeAppGitHubUnreachable, fmt.Errorf("%w: "+format, append([]any{errAppCatalogUnreachable}, args...)...)}
	}
	if err != nil {
		return appGitHubRelease{}, silent("GitHub didn't answer: %v", err)
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound:
		which := "no release"
		if address.Tag != "" {
			which = "no release tagged " + address.Tag
		}
		return appGitHubRelease{}, appGitHubRefusal{errorCodeAppGitHubReleaseNotFound,
			refuse(errAppInputInvalid, "%s has %s on GitHub, or isn't public", address.Repo, which)}
	case response.StatusCode == http.StatusForbidden, response.StatusCode == http.StatusTooManyRequests:
		return appGitHubRelease{}, appGitHubRefusal{errorCodeAppGitHubLimitReached, fmt.Errorf(
			"%w: GitHub refuses this server for now (its hourly limit for servers without a token): try again within the hour", errAppCatalogUnreachable)}
	case response.StatusCode != http.StatusOK:
		return appGitHubRelease{}, silent("GitHub answered %d", response.StatusCode)
	}
	release := appGitHubRelease{}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&release); err != nil || release.Tag == "" {
		return appGitHubRelease{}, silent("GitHub's answer didn't read")
	}
	return release, nil
}

// appGitHubPackageAsset is the release's package of a kind: the one named,
// its one of the kind, or the one of the kind named for the release's version.
func appGitHubPackageAsset(release appGitHubRelease, address appGitHubAddress, kind string) (appGitHubAsset, error) {
	suffix, other := ".zip", ".leafenapp"
	if kind == account.PackageKindPagePlugin {
		suffix, other = other, suffix
	}
	kinds := func(asset appGitHubAsset, end string) bool {
		return strings.HasSuffix(strings.ToLower(asset.Name), end)
	}
	candidates, others := []appGitHubAsset{}, 0
	for _, asset := range release.Assets {
		if address.File != "" && asset.Name != address.File {
			continue
		}
		switch {
		case kinds(asset, suffix):
			candidates = append(candidates, asset)
		case kinds(asset, other):
			others++
		}
	}
	several := len(candidates) > 1
	if several {
		version := strings.TrimPrefix(strings.TrimPrefix(release.Tag, "v"), "V")
		named := []appGitHubAsset{}
		for _, asset := range candidates {
			if strings.HasSuffix(strings.ToLower(asset.Name), "-"+strings.ToLower(version)+suffix) {
				named = append(named, asset)
			}
		}
		candidates = named
	}
	switch {
	case len(candidates) == 1:
		return candidates[0], nil
	case several:
		return appGitHubAsset{}, appGitHubRefusal{errorCodeAppGitHubSeveralPackages, refuse(errAppInputInvalid,
			"the release %s holds several packages: give one package's address (…/releases/download/%s/<file>)", release.Tag, release.Tag)}
	case others > 0:
		return appGitHubAsset{}, account.ErrOtherKind
	case address.File != "":
		return appGitHubAsset{}, appGitHubRefusal{errorCodeAppGitHubPackageNotFound,
			refuse(errAppInputInvalid, "the release %s has no package %s", release.Tag, address.File)}
	}
	return appGitHubAsset{}, appGitHubRefusal{errorCodeAppGitHubNoPackage, refuse(errAppInputInvalid,
		"the release %s holds no Leafen package: an app on the app platform's .zip, or a page plugin's .leafenapp", release.Tag)}
}

// downloadAppGitHubPackage downloads a release's package of a kind into
// a spool folder: its address read, its release asked of GitHub, the
// package written to path; it answers what it downloaded and its SHA-256.
func downloadAppGitHubPackage(ctx context.Context, text, kind, path string, limit int64) (appGitHubAddress, appGitHubRelease, appGitHubAsset, string, error) {
	address, err := readAppGitHubAddress(text)
	if err != nil {
		return address, appGitHubRelease{}, appGitHubAsset{}, "", err
	}
	release, err := fetchAppGitHubRelease(ctx, address)
	if err != nil {
		return address, release, appGitHubAsset{}, "", err
	}
	asset, err := appGitHubPackageAsset(release, address, kind)
	if err != nil {
		return address, release, asset, "", err
	}
	if asset.Size > limit {
		return address, release, asset, "", appGitHubRefusal{errorCodeAppGitHubPackageTooLarge,
			refuse(errAppInputInvalid, "the release's %s is larger than this server takes", asset.Name)}
	}
	digest, err := fetchAppCatalogFile(ctx, asset.URL, limit, path)
	if errors.Is(err, errAppCatalogUnreachable) {
		err = appGitHubRefusal{errorCodeAppGitHubUnreachable, err}
	}
	return address, release, asset, digest, err
}

// githubServicePackage is an app on the app platform a GitHub release holds,
// downloaded (account.Checks.GitHubPackage).
func githubServicePackage(ctx context.Context, app core.App, text, kind string) (account.GitHubPackage, error) {
	if kind != account.PackageKindServiceApp {
		return account.GitHubPackage{}, fmt.Errorf("the platform installs apps on the app platform from GitHub, not %s", kind)
	}
	spool, err := serverSpoolDir(app.DataDir(), "app-package")
	if err != nil {
		return account.GitHubPackage{}, err
	}
	defer os.RemoveAll(spool)
	path := filepath.Join(spool, "package.zip")
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	address, release, asset, digest, err := downloadAppGitHubPackage(ctx, text, kind, path, appCatalogServicePackageMaxBytes)
	if err != nil {
		return account.GitHubPackage{}, appGitHubSaid(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return account.GitHubPackage{}, err
	}
	return account.GitHubPackage{Data: data, Repo: address.Repo, Tag: release.Tag, File: asset.Name, SHA256: digest}, nil
}

// fetchAppGitHubPagePlugin brings a page plugin's package from a GitHub
// release and keeps it for the usual review, as an upload of its
// administrator's: signed or not, by what the package is. The download ends
// with ctx, and what came whole is kept (fetchAppCatalogPackage).
func fetchAppGitHubPagePlugin(ctx context.Context, app core.App, text, actorID string) (string, error) {
	limit := appPackageLimit(app)
	spool, err := serverSpoolDir(app.DataDir(), "app-package")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(spool)
	packagePath, files := filepath.Join(spool, "package.leafenapp"), filepath.Join(spool, "files")
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	address, _, _, _, err := downloadAppGitHubPackage(ctx, text, account.PackageKindPagePlugin, packagePath, limit)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(files, 0o700); err != nil {
		return "", err
	}
	pkg, err := readAppPackageFile(packagePath, files, limit)
	if err != nil {
		return "", err
	}
	trust := appTrustUnsigned
	if pkg.Signed {
		trust = appTrustSigned
	}
	if err := appTrustAllowed(app, trust); err != nil {
		return "", err
	}
	if err := storeAppPackage(app, pkg, trust, actorID); err != nil {
		return "", err
	}
	return pkg.Hash, keepAppPackageRepository(app, pkg.Hash, address.Repo)
}

// appGitHubSaid is a refusal as the platform says it to the administrator:
// its reason in the platform's words, the code's without Leafen's prefix, and
// a sentence of what went wrong, without the server's own code before it. One
// that begins with the repository keeps its name as GitHub has it.
func appGitHubSaid(err error) error {
	if errors.Is(err, account.ErrOtherKind) {
		return err
	}
	text := refusalReason(err)
	if text == "" {
		text = strings.TrimPrefix(err.Error(), errAppCatalogUnreachable.Error()+": ")
	}
	if text == "" {
		return err
	}
	text = strings.TrimSuffix(text, ".") + "."
	if first, _, _ := strings.Cut(text, " "); !strings.Contains(first, "/") {
		text = strings.ToUpper(text[:1]) + text[1:]
	}
	var refusal appGitHubRefusal
	if !errors.As(err, &refusal) {
		return errors.New(text)
	}
	return &account.GitHubRefusal{Reason: strings.ToLower(strings.TrimPrefix(refusal.code, "LEAFEN_APP_")), Message: text}
}
