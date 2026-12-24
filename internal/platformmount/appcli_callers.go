//go:build !leafen_noapps

package platformmount

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"leafen.org/leafen/internal/platform"
)

// saysCallers prints who may run each of the app's actions (platform
// Manifest.Callers): one opened to more than its maker meant is seen as the
// package is made, and by whoever reviews it.
func saysCallers(manifest platform.Manifest, stdout io.Writer) {
	fmt.Fprintln(stdout, "\nWho runs each action:")
	table := tabwriter.NewWriter(stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(table, "  ACTION\tDOES\tPEOPLE\tAGENTS\tNO ACCOUNT\tBY ITSELF")
	or := func(said, none string) string {
		if said == "" {
			return none
		}
		return said
	}
	for _, each := range manifest.Callers() {
		does := "changes"
		if each.Reads {
			does = "reads"
		}
		fmt.Fprintf(table, "  %s\t%s\tyes\t%s\t%s\t%s\n", each.Action, does, or(each.Agents, "no"), or(each.Guests, "no"), or(strings.Join(each.Itself, ", "), "-"))
	}
	_ = table.Flush()
	fmt.Fprintln(stdout, "People are those the app is given to: they may run every action, also one no button of its screen does.")
	if manifest.Realtime != nil && manifest.TakesStrangers() {
		fmt.Fprintln(stdout, "Its rooms tell the worker no one's name (from and senders have none), as it takes people by its address or gives them actions.")
	}
	fmt.Fprintln(stdout)
}
