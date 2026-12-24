package main

import (
	"fmt"
	"strings"
)

// composedText is the one rule for the form text is kept in and compared by
// (internal/composed), which the documents and the drive keep names and words
// by alike: internal/app may depend on it, and outside the standard library
// it imports only golang.org/x/text, so a service built on it carries nothing
// of the documents' code or their framework.
const composedText = modulePath + "/internal/composed"

func init() {
	shared[composedText] = true
}

// composedTextProblems are the composed text package's imports outside the
// standard library and golang.org/x/text; none when there is no such package.
func composedTextProblems(packages map[string]*source) []string {
	text, ok := packages[composedText]
	if !ok {
		return nil
	}
	problems := []string{}
	// The module's own packages are outside the standard library too.
	for _, imported := range sorted(text.outside) {
		if !strings.HasPrefix(imported, "golang.org/x/text/") {
			problems = append(problems, fmt.Sprintf("internal/composed imports %s: outside the standard library it imports only golang.org/x/text", short(imported)))
		}
	}
	return problems
}
