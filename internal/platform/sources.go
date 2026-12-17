package platform

import "encoding/json"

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
	// Catalog and CatalogName are the catalog's id and name, Repo and Tag
	// the repository (owner/name) and its release.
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
