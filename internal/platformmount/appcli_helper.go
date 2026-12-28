//go:build !leafen_noapps

package platformmount

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"

	platformsdk "leafen.org/leafen/sdk/platform"
)

// helperApart says, of a worker that didn't build, that the SDK's helper in it
// is of two Leafens: it is host.go and the host_*.go it names, and all in one
// host.go in an app made before 1.0.0.
func helperApart(source string) string {
	helper, err := os.ReadFile(filepath.Join(source, "host.go"))
	if err != nil {
		return ""
	}
	have, missing := []string{}, []string{}
	for name := range platformsdk.Paths() {
		if file := strings.TrimPrefix(name, "worker/"); file == name || file == "host.go" {
			continue
		} else if exists(filepath.Join(source, file)) {
			have = append(have, file)
		} else {
			missing = append(missing, file)
		}
	}
	slices.Sort(have)
	slices.Sort(missing)
	const from = "from a Leafen server's /a/_platform/sdk/, or the folder a new `leafen app init` makes"
	switch whole := !bytes.Contains(helper, []byte("host_net.go")); {
	case whole && len(have) > 0:
		return "its host.go is the SDK's of a Leafen before 1.0.0, which has all that " + strings.Join(have, ", ") + " have too. Put the newer host.go in its place: " + from
	case !whole && len(missing) > 0:
		return "its host.go is the SDK's of Leafen 1.0.0 or newer, which goes with " + strings.Join(missing, ", ") + ". Put them beside it: " + from
	}
	return ""
}
