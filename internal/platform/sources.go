package platform

import (
	"cmp"
	"encoding/json"

	"leafen.org/leafen/internal/outbound"
)

// Where each installed version came from, kept beside it: Leafen's list of
// apps, which takes only versions it reviewed, another catalog the server
// trusts, a GitHub repository's release (github.go), or a package its
// administrator sent. Only a version from Leafen's list is reviewed: the
// others say so to the administrator and to each person before they let the
// app, and take a new version only as the administrator installs it — a
// repository's newest release is read when they ask. What Leafen's list
// revokes reaches them only by a key or a package it names.

type source struct {
	// Kind is sourceCatalog, sourceGitHub or sourceFile; "" for a version
	// installed before sources were kept.
	Kind string `json:"kind"`
	// Catalog and CatalogName are the catalog's id and name; Repo the app's
	// repository (owner/name), as the catalog has it or as it was installed
	// from there, and Tag the release it was then.
	Catalog     string `json:"catalog,omitempty"`
	CatalogName string `json:"catalogName,omitempty"`
	Repo        string `json:"repo,omitempty"`
	Tag         string `json:"tag,omitempty"`
	// Reviewed says the version is one Leafen's list took after its review.
	Reviewed bool `json:"reviewed"`
}

const (
	sourceCatalog = "catalog"
	sourceGitHub  = "github"
	sourceFile    = "file"
)

// readSource reads what kept wrote; what it can't read is a source not known.
func readSource(text string) source {
	from := source{}
	_ = json.Unmarshal([]byte(text), &from)
	return from
}

func (from source) kept() string {
	raw, _ := json.Marshal(from)
	return string(raw)
}

// listRepo is the repository Leafen's own list of apps is kept in, for people to read.
const listRepo = "leafen-org/apps"

// agent is the name the app's calls outside go by. The owner of a site may ask
// what reads it, or turn one app away and no other: an app from Leafen's own list
// is named, with where its source is, or the list where it was installed before
// that was kept. Any other app goes by the relay's name alone: what a company
// calls an app it made may say whose server this is.
func (app *installed) agent() string {
	from := app.source
	if from.Kind != sourceCatalog || !from.Reviewed {
		return ""
	}
	return outbound.Agent(app.manifest.Slug, "https://github.com/"+cmp.Or(from.Repo, listRepo))
}
