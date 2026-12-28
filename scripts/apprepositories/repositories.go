// Package apprepositories says where the messenger, the drive and the office
// are, each a repository of its own that Leafen is built with, in the folder
// of its name at Leafen's top: the checks in Go read their code beside
// Leafen's own. scripts/app-repositories.json names them, for these and, by
// scripts/app-repositories.mjs, for the checks in node.
package apprepositories

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
)

// Repository is one app's repository, what Leafen reads of it by the paths
// from Leafen's top.
type Repository struct {
	// Folder is the repository, a Go module of its own.
	Folder string `json:"folder"`
	// Server is its server's code, empty for one that has none.
	Server string `json:"server"`
	// Contracts are its wire contracts.
	Contracts string `json:"contracts"`
}

// Read gives the repositories, from Leafen's top, the folder every check runs
// in. One that isn't here is an error that says how to bring it in: a check
// that went on would find nothing wrong in what it didn't read.
func Read() ([]Repository, error) {
	text, err := os.ReadFile(filepath.Join("scripts", "app-repositories.json"))
	if err != nil {
		return nil, err
	}
	var listed struct {
		Repositories []Repository `json:"repositories"`
	}
	if err := json.Unmarshal(text, &listed); err != nil {
		return nil, fmt.Errorf("scripts/app-repositories.json: %w", err)
	}
	if len(listed.Repositories) == 0 {
		return nil, fmt.Errorf("scripts/app-repositories.json names no repository")
	}
	for index := range listed.Repositories {
		repository := &listed.Repositories[index]
		if repository.Server != "" {
			repository.Server = path.Join(repository.Folder, repository.Server)
		}
		repository.Contracts = path.Join(repository.Folder, repository.Contracts)
		for _, folder := range []string{repository.Folder, repository.Folder + "/go.mod", repository.Server, repository.Contracts} {
			if folder == "" {
				continue
			}
			if _, err := os.Stat(filepath.FromSlash(folder)); err != nil {
				return nil, fmt.Errorf("Leafen is built with the messenger, the drive and the office, and %s isn't here: run sh scripts/apps.sh, which brings them in", folder)
			}
		}
	}
	return listed.Repositories, nil
}
