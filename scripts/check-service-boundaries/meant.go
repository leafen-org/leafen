package main

import "fmt"

// meantLines are the lines a person is asked in by what each means
// (internal/meant), which the account package's questions carry, the
// documents and every service ask in and the page a login comes back to
// says a name by: internal/app may depend on it, and it imports nothing but
// the standard library, so what is built on it carries nothing of the
// documents' code or their framework.
const meantLines = modulePath + "/internal/meant"

// sharedWebWords are the shared layer's catalogs the server draws a page of
// its own with (shared-web/words.go): words alone, and no code.
const sharedWebWords = modulePath + "/shared-web"

func init() {
	shared[meantLines], shared[sharedWebWords] = true, true
}

// meantLinesProblems are the package's imports outside the standard library.
func meantLinesProblems(packages map[string]*source) []string {
	lines, ok := packages[meantLines]
	if !ok {
		return nil
	}
	problems := []string{}
	// The module's own packages are outside the standard library too.
	for _, imported := range sorted(lines.outside) {
		problems = append(problems, fmt.Sprintf("internal/meant imports %s: it keeps to the standard library", short(imported)))
	}
	return problems
}
