package app

import (
	"fmt"
	"io"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
)

// `leafen account belongings` shows the accounts only an administrator can
// say it of (account_belongings_choices.go), as Server admin › Users does,
// and keeps what whoever runs the server's program on its data folder
// chooses. The services' files are the running server's: whom a service has
// among its own people, or its guests, is listed here too, and what is chosen
// changes nothing of that.
func accountBelongingsCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var emails, ids []string
	var belongs string
	command := &cobra.Command{
		Use:   "belongings",
		Short: "List the accounts taken for outsiders only because a page was shared with them, and say whose they are",
		Long: "Lists the accounts the drive, the messenger and the apps take for people from outside the organization only because a page was " +
			"shared with them, after those they still take for its people though only someone who is from outside now, or left, made them members: first those the server's records show the organization let in, then those they say nothing of, who may well be from " +
			"outside. With --as and one or more --email or --id it says of them: company makes them the organization's people, who may open what " +
			"is open to all of it; outside keeps them out and lists them no more; undecided takes the choice back. Works while the server runs.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			services, err := serviceInvitedStandings(pb)
			if err != nil {
				return err
			}
			unplaced, _, err := accountsUnplacedBy(cmd.Context(), pb, services)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if belongs == "" {
				listAccountsUnplaced(out, unplaced)
				return nil
			}
			names := map[string]string{}
			for _, email := range emails {
				user, err := accountForCommand(pb, email, "", "")
				if err != nil {
					return err
				}
				names[user.Id], ids = accountLabel(user), append(ids, user.Id)
			}
			for _, id := range ids {
				if names[id] == "" {
					user, err := accountForCommand(pb, "", "", id)
					if err != nil {
						return err
					}
					names[id] = accountLabel(user)
				}
			}
			var changed []string
			if err := pb.RunInTransaction(func(txApp core.App) (err error) {
				changed, err = chooseAccountBelongings(txApp, ids, belongs, "", unplaced)
				return err
			}); err != nil {
				return err
			}
			for _, id := range changed {
				fmt.Fprintf(out, "%s: %s\n", names[id], accountBelongingSaid[belongs])
				delete(names, id)
			}
			for _, id := range ids {
				name, left := names[id]
				if !left {
					continue
				}
				delete(names, id)
				fmt.Fprintf(out, "%s: left as it is; it isn't among the accounts to choose for, or is so already\n", name)
			}
			return nil
		},
	}
	command.Flags().StringSliceVar(&emails, "email", nil, "an account's email; give it again for another")
	command.Flags().StringSliceVar(&ids, "id", nil, "an account's ID; give it again for another")
	command.Flags().StringVar(&belongs, "as", "", "company, outside or undecided")
	command.PreRunE = func(*cobra.Command, []string) error {
		if named := len(emails)+len(ids) > 0; named != (belongs != "") {
			return fmt.Errorf("--as goes with the accounts it is of: --email or --id")
		}
		return nil
	}
	return command
}

// accountBelongingSaid is what became of an account, by what was chosen.
var accountBelongingSaid = map[string]string{
	accountOfCompany:   "one of the organization's people now",
	accountFromOutside: "from outside the organization",
	accountUndecided:   "not decided any more",
}

// accountCameSaid is how the records show an account came.
var accountCameSaid = map[string]string{
	accountCameByAdministrator: "made by an administrator",
	accountCameByCompanyLogin:  "made by the organization's login",
	accountCameByWorkspace:     "invited to a workspace",
	accountCameByAllowedDomain: "signed up with an address a workspace allows",
	accountCameByTeamspaceLink: "came by a teamspace's link",
	accountCameBySignUp:        "signed up",
	accountCameByProvider:      "came by a login provider",
	accountCameAlone:           "came into an open messenger workspace by themselves",
	"":                         "nothing says how it came",
}

func listAccountsUnplaced(out io.Writer, unplaced []accountUnplaced) {
	if len(unplaced) == 0 {
		fmt.Fprintln(out, "No account is waiting for you to say whether it is the organization's.")
		return
	}
	heldTitled := false
	for _, one := range unplaced {
		if !one.meanwhile() {
			continue
		}
		if !heldTitled {
			fmt.Fprintln(out, "Taken for the organization's people so far, though only someone who is from outside now, or left, made them members:")
			heldTitled = true
		}
		how, _ := one.came()
		fmt.Fprintf(out, "  %s (%s): %s\n", nameWithEmail(one.Name, visibleAccountEmail(one.Email), " "), one.ID, accountCameSaid[how])
	}
	for _, group := range []struct {
		recorded bool
		title    string
	}{{true, "Let in by the organization, by the server's records:"}, {false, "The records don't settle it; they may be from outside, or have left:"}} {
		titled := false
		for _, one := range unplaced {
			how, recorded := one.came()
			if one.meanwhile() || recorded != group.recorded {
				continue
			}
			if !titled {
				fmt.Fprintln(out, group.title)
				titled = true
			}
			fmt.Fprintf(out, "  %s (%s): %s\n", nameWithEmail(one.Name, visibleAccountEmail(one.Email), " "), one.ID, accountCameSaid[how])
		}
	}
	fmt.Fprintln(out, "Say of them with --as company or --as outside and --email or --id. One a service has among its own people or guests stays that.")
}
