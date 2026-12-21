package main

import "fmt"

// fileNames is the one rule a file's name is kept by (internal/filenames),
// which the documents, the drive and the messenger keep their files' names
// by alike: internal/app may depend on it, and it imports nothing but the
// standard library, so a service built on it carries nothing of the
// documents' code or their framework.
const fileNames = modulePath + "/internal/filenames"

func init() {
	shared[fileNames] = true
}

// fileNamesProblems are the file names package's imports outside the
// standard library.
func fileNamesProblems(packages map[string]*source) []string {
	names, ok := packages[fileNames]
	if !ok {
		return nil
	}
	problems := []string{}
	// The module's own packages are outside the standard library too.
	for _, imported := range sorted(names.outside) {
		problems = append(problems, fmt.Sprintf("internal/filenames imports %s: it keeps to the standard library", short(imported)))
	}
	return problems
}
