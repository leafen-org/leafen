//go:build !unix

package containerstart

// FolderRefusal adds nothing where folders have no unix owners (Windows): the
// system's own words say it.
func FolderRefusal(error) string {
	return ""
}
