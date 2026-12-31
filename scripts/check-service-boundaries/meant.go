package main

import "fmt"

// meantLines are the lines a person is asked in by what each means
// (internal/meant), which the account package's questions carry, the
// documents and every service ask in and the page a login comes back to
// says a name by: internal/app may depend on it, and it imports nothing but
// the standard library and the particles a Korean line is written with, so
// what is built on it carries nothing of the documents' code or their
// framework.
const meantLines = modulePath + "/internal/meant"

// koreanParticles fits a Korean particle to the name before it, wherever the
// server writes a line with a name in it (internal/koreanparticles); it
// imports nothing but the standard library.
const koreanParticles = modulePath + "/internal/koreanparticles"

// sharedWebWords are the shared layer's catalogs the server draws a page of
// its own with (shared-web/words.go): words alone, and no code.
const sharedWebWords = modulePath + "/shared-web"

func init() {
	shared[meantLines], shared[sharedWebWords], shared[koreanParticles] = true, true, true
}

// meantLinesProblems are the two packages' imports they don't keep to.
func meantLinesProblems(packages map[string]*source) []string {
	problems := []string{}
	// The module's own packages are outside the standard library too.
	if lines, ok := packages[meantLines]; ok {
		for _, imported := range sorted(lines.outside) {
			if imported != koreanParticles {
				problems = append(problems, fmt.Sprintf("internal/meant imports %s: it keeps to the standard library and internal/koreanparticles", short(imported)))
			}
		}
	}
	if particles, ok := packages[koreanParticles]; ok {
		for _, imported := range sorted(particles.outside) {
			problems = append(problems, fmt.Sprintf("internal/koreanparticles imports %s: it keeps to the standard library", short(imported)))
		}
	}
	return problems
}
