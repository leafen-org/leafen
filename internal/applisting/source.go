package applisting

import (
	"fmt"
	"regexp"
	"strings"
)

// What else an entry may say of an app for the lists, both kinds' publish
// commands writing it and the servers reading it the same way: where its
// source is — a GitHub repository, owner/name, which the app's details link
// to — and whether it is a sample, made to show how an app on Leafen is
// built (`example`), which the lists mark beside its name.

// repoPattern is a repository's owner/name as GitHub allows them.
var repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// RepoName is an entry's repository as owner/name, or "" where it names
// none GitHub could have: the lists link only to a repository's own page.
func RepoName(repo string) string {
	if !repoPattern.MatchString(repo) || strings.HasSuffix(repo, "/.") || strings.HasSuffix(repo, "/..") {
		return ""
	}
	return repo
}

// Repo reads what publish was given for the repository — owner/name or the
// repository's address on GitHub — as the entry's owner/name.
func Repo(given string) (string, error) {
	name := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(given), "/"), ".git")
	for _, prefix := range []string{"https://github.com/", "https://www.github.com/", "github.com/"} {
		if len(name) >= len(prefix) && strings.EqualFold(name[:len(prefix)], prefix) {
			name = name[len(prefix):]
			break
		}
	}
	if RepoName(name) == "" {
		return "", fmt.Errorf("--repo takes the source's GitHub repository as owner/name, not %q", given)
	}
	return name, nil
}
