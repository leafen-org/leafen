package app

import (
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"
)

// `leafen setup link` prints the one thing a person needs to get into a
// server installed with no screen of its own (almost nobody who must dig a
// code out of a log goes on, and the setup link and the administrator's code
// had been only in the server's log). Before the
// first administrator it is the setup link with its code, as the server
// prints it; once there is one and none of them has the server open on a
// device, the administrator's one-time code (administrator_sign_in_code.go).
// The one-line Docker install ends with it, so the window the command was
// typed in shows the link once the server answers (`docker compose up -d &&
// docker compose exec leafen leafen setup link`); the setup screens opened
// from outside and the login's way back for an administrator name it, and an
// agent asked for the link runs it. It waits for a server just started: its
// data appears in the folder, then the server answers the request it
// leaves there (first_run_state.go), and it makes nothing in a folder no
// server ever comes up in.

const (
	setupLinkWait     = 3 * time.Minute
	setupLinkWaitWord = 3 * time.Second
)

func setupLinkCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var wait time.Duration
	command := &cobra.Command{Use: "link", Args: cobra.NoArgs, SilenceUsage: true,
		Short: "Print the address that sets Leafen up, or, once it is, an administrator's one-time login code",
		Long: "Waits for the server, then prints its setup link before the first administrator, the one the server prints as it starts; " +
			"once Leafen is set up and no administrator has it open on a device, a one-time code that logs one device in as one. " +
			"With Docker: docker compose exec leafen leafen setup link",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSetupLink(cmd.OutOrStdout(), cmd.ErrOrStderr(), pb.DataDir(), wait)
		}}
	command.Flags().DurationVar(&wait, "wait", setupLinkWait, "how long to wait for a server that is starting")
	return command
}

func runSetupLink(out, notes io.Writer, dir string, wait time.Duration) error {
	if appFirstScreen(out) {
		return nil
	}
	deadline, said := time.Now().Add(wait), false
	// Once, when the server isn't up within a moment: the person sees it is waited for.
	waiting := func() {
		if !said {
			fmt.Fprintln(notes, "Waiting for Leafen to start…")
			said = true
		}
	}
	// A server just started makes its data first: the request waits for it.
	for setupApp == nil && !holdsServerData(dir) {
		if time.Now().After(deadline) {
			return noServerDataError(dir)
		}
		if time.Until(deadline) < wait-setupLinkWaitWord {
			waiting()
		}
		time.Sleep(500 * time.Millisecond)
	}
	for span := setupLinkWaitWord; ; span = setupAnswerWait {
		state, answered, err := askSetupWaiting(dir, &setupRequest{AdministratorCode: true}, min(span, max(time.Until(deadline), time.Second)))
		if err != nil {
			return err
		}
		if answered {
			writeSetupLink(out, state.Facts)
			return nil
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(out, setupNoServer(dir))
			return nil
		}
		waiting()
	}
}

// writeSetupLink says the link, or the code, and the one line that goes with it.
func writeSetupLink(out io.Writer, facts setupFacts) {
	switch {
	case facts.SetupLink != "":
		fmt.Fprintf(out, "Open this address in a browser to set Leafen up:\n\n  %s\n\n", facts.SetupLink)
		coded := strings.Contains(facts.SetupLink, "#code=")
		if setupLinkOnThisComputer(facts.SetupLink) {
			fmt.Fprint(out, "From another computer, put this server's name or IP address in place of "+setupLinkHost(facts.SetupLink)+".")
			// In a container, a visitor of its network comes as its gateway, which sets it up with no code only at first (setup_same_network.go).
			if coded && !runningInContainer() {
				fmt.Fprint(out, " From the same network it opens with no code.")
			}
			fmt.Fprintln(out)
		}
		if coded {
			fmt.Fprintln(out, "Whoever opens it with its code becomes the administrator: give it to no one else.")
		} else {
			fmt.Fprintln(out, "Whoever opens it first becomes the administrator.")
		}
	case !facts.Configured:
		fmt.Fprintln(out, "Leafen's window sets this one up. From a conversation: "+leafenCommand("setup start --name \"<their name>\" --language <code>"))
	case facts.AdministratorCode != "":
		fmt.Fprintf(out, "Leafen is set up, and no administrator has it open on a device now. This one-time code logs one device in as "+
			"%s, once, within %s:\n\n  %s\n\nOn the login page, choose \"Log in with a code\" and type it.\n",
			facts.Administrator, codeTimeLeft(facts.AdministratorCodeUntil), facts.AdministratorCode)
	default:
		address := facts.Outside
		if address == "" {
			address = facts.Here
		}
		fmt.Fprintf(out, "Leafen is set up: log in at %s. A device logged in there adds another (the workspace name in the sidebar › "+
			"Add a device), and an administrator makes a one-time code for anyone (%s).\n", address, leafenCommand("account device-code"))
	}
}

// setupLinkOnThisComputer says whether the link names this computer, which another computer opens by the server's own name.
func setupLinkOnThisComputer(link string) bool {
	ip := net.ParseIP(setupLinkHost(link))
	return ip != nil && ip.IsLoopback()
}

func setupLinkHost(link string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

// codeTimeLeft says how long a code lasts from now, in minutes: a clock time
// would be the server's, which in a container is UTC, not the person's.
func codeTimeLeft(until int64) string {
	minutes := max(int((time.Until(time.UnixMilli(until))+time.Minute-1)/time.Minute), 1)
	if minutes == 1 {
		return "a minute"
	}
	return fmt.Sprintf("%d minutes", minutes)
}
