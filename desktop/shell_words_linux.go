//go:build linux && !android

package main

import (
	"os"
	"strings"
)

// systemLanguage is the first language the person's desktop is set to
// ("ko-KR"), as the locale variables say it, in the order gettext reads
// them; "" for none.
func systemLanguage() string {
	for _, name := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		first, _, _ := strings.Cut(os.Getenv(name), ":")
		first, _, _ = strings.Cut(first, ".")
		language, script, _ := strings.Cut(first, "@")
		if language == "" || language == "C" || language == "POSIX" {
			continue
		}
		language = strings.ReplaceAll(language, "_", "-")
		if strings.EqualFold(script, "latin") {
			language += "-Latn"
		}
		return language
	}
	return ""
}
