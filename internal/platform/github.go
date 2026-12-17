package platform

import (
	"errors"
	"net/http"

	"leafen.org/leafen/internal/account"
)

// An app from a GitHub repository's release, outside any catalog: its
// administrator gives the repository's address (owner/name, its page, a
// release's or the package's own), the server downloads the release's
// package (account.Checks.GitHubPackage) and answers what it is, and installs
// it once they say yes — the package they read, by its SHA-256. Such an app
// isn't reviewed (sources.go), and takes a new version only as they install
// it: naming the app instead of an address reads its repository's newest
// release, with what it would change of the version installed.

// fromGitHubRoute reads, and installs, an app from a GitHub release.
const fromGitHubRoute = ownPrefix + "api/apps/from-github"

// githubAsked is what a GitHub install names: the address, or an app
// installed from GitHub for its repository's newest release; and the
// SHA-256 of the package read before, to install it.
type githubAsked struct {
	Address string `json:"address"`
	App     string `json:"app"`
	SHA256  string `json:"sha256"`
}

// fromGitHub answers what a GitHub release's package is, or installs it.
func (service *Service) fromGitHub(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := githubAsked{}
	if err := readJSON(request, &asked); err != nil || (asked.Address == "") == (asked.App == "") {
		refuse(response, http.StatusBadRequest, "github_address_unnamed",
			`Name the release as {"address": "owner/name"} — or its address on GitHub —, or an app installed from GitHub as {"app": "<slug>"}.`)
		return
	}
	address := asked.Address
	if asked.App != "" {
		app, held := service.app(asked.App)
		if !held || app.source.Kind != sourceGitHub || app.source.Repo == "" {
			refuse(response, http.StatusNotFound, "github_app_not_found", "No app installed here came from a GitHub repository by that slug.")
			return
		}
		address = app.source.Repo
	}
	if service.checks.GitHubPackage == nil {
		refuse(response, http.StatusNotImplemented, "github_unavailable", "This server installs no apps from GitHub.")
		return
	}
	got, err := service.checks.GitHubPackage(request.Context(), address, account.PackageKindServiceApp)
	refusal := (*account.GitHubRefusal)(nil)
	switch {
	case errors.Is(err, account.ErrOtherKind):
		refuse(response, http.StatusConflict, "page_plugin_release",
			"The release holds a page plugin, not an app on the app platform: install it as a page plugin.")
		return
	case errors.As(err, &refusal):
		refuse(response, http.StatusBadRequest, refusal.Reason, refusal.Message)
		return
	case err != nil:
		refuse(response, http.StatusBadRequest, "github_package_refused", err.Error())
		return
	}
	pack, err := readPackage(got.Data)
	if err != nil {
		refuse(response, http.StatusBadRequest, "package_invalid", err.Error())
		return
	}
	if asked.App != "" && pack.Manifest.Slug != asked.App {
		refuse(response, http.StatusConflict, "github_release_other_app", "The repository's newest release is another app's.")
		return
	}
	if err := service.follows(request.Context(), pack); err != nil {
		refuseInstall(response, pack, err)
		return
	}
	from := source{Kind: sourceGitHub, Repo: got.Repo, Tag: got.Tag}
	if asked.SHA256 == "" {
		about := service.packageAbout(request.Context(), pack, service.language(request.Context(), identity.UserID))
		about["source"], about["file"], about["sha256"] = from, got.File, got.SHA256
		answer(response, about)
		return
	}
	if asked.SHA256 != got.SHA256 {
		refuse(response, http.StatusConflict, "release_changed", "The release's package changed since it was read: read it again.")
		return
	}
	if pack.SignedBy == "" && request.URL.Query().Get("trust") != "unsigned" {
		refuse(response, http.StatusConflict, "unsigned_needs_trust", unsignedRefusal)
		return
	}
	if service.refusedRevoked(response, request.Context(), pack) {
		return
	}
	if err := service.install(request.Context(), pack, identity.UserID, from); err != nil {
		refuseInstall(response, pack, err)
		return
	}
	answer(response, map[string]any{"ok": true, "slug": pack.Manifest.Slug, "version": pack.Manifest.Version, "digest": pack.Digest,
		"signedBy": pack.SignedBy, "source": from})
}
