package app

import (
	"fmt"
	"os"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"
)

// addressCommand makes an https address the server's own from the command
// line — the "do it yourself" way when Tailscale can't be used (a closed
// network with a company certificate, port forwarding, a proxy of one's
// own). The running server takes it within seconds; the command then checks
// the address as the server does — with the certificate the server gets
// itself, once that has come (server_address_acme.go).
func addressCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var address, certificate, key string
	var automatic bool
	port := 0
	command := &cobra.Command{
		Use:   "address",
		Short: "Make an https address this server's own, with a certificate it gets or serves, or behind your proxy",
		Long: "Sets the address everything uses (links, invitations, agents, login providers). With --automatic-certificate the server " +
			"gets and renews the address's certificate itself from Let's Encrypt and takes HTTPS on --port: the name's DNS record must point " +
			"here and outside port 443 reach that port (your router's port forwarding), which the server changes neither of. With --cert and " +
			"--key it takes HTTPS itself with that certificate; with neither your own reverse proxy does.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			certificatePEM, keyPEM := "", ""
			if certificate != "" || key != "" {
				read := func(path string) (string, error) {
					data, err := os.ReadFile(path)
					return string(data), err
				}
				var err error
				if certificatePEM, err = read(certificate); err != nil {
					return fmt.Errorf("the certificate couldn't be read: %w", err)
				}
				if keyPEM, err = read(key); err != nil {
					return fmt.Errorf("the key couldn't be read: %w", err)
				}
			}
			settings, err := setOwnAddress(pb, address, ownAddressHTTPS{Automatic: automatic, CertificatePEM: certificatePEM, KeyPEM: keyPEM, Port: port})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s is this server's address now; the running server takes it within seconds.\n", settings.Address)
			// The running server's data, to know it answers there (checkOwnAddress).
			epoch, _ := loadDataEpoch(pb) // dropped read: unread, the check leaves out only whether this server answers there
			check := checkOwnAddress(cmd.Context(), settings.Address, epoch)
			if automatic {
				kept, _ := addressAutomaticPort(pb, settings.Address)
				fmt.Fprintf(out, "The server gets its certificate from %s now, once outside port 443 reaches port %d of this computer.\n",
					acmeIssuerShown(), addressForwardPort(kept))
				// Getting it takes a minute or so; nothing answers HTTPS till then.
				for wait := 0; wait < 30 && check.Problem == "unreachable"; wait++ {
					time.Sleep(3 * time.Second)
					check = checkOwnAddress(cmd.Context(), settings.Address, epoch)
				}
			} else {
				time.Sleep(5 * time.Second)
				check = checkOwnAddress(cmd.Context(), settings.Address, epoch)
			}
			if len(check.Resolves) > 0 {
				fmt.Fprintf(out, "Resolves to %s.\n", strings.Join(check.Resolves, ", "))
			}
			if check.NotAfter > 0 {
				fmt.Fprintf(out, "Certificate for %s until %s.\n", strings.Join(check.Names, ", "), time.UnixMilli(check.NotAfter).Format("2006-01-02"))
			}
			switch check.Problem {
			case "":
				fmt.Fprintln(out, "Checked: open it on a phone to see it from outside.")
			case "dns":
				fmt.Fprintln(out, "Its name doesn't resolve yet: add the DNS record, then run this again.")
			case "unreachable":
				if automatic {
					fmt.Fprintln(out, "Nothing answers HTTPS there yet: the server hasn't got the certificate. Check that the DNS record points at "+
						"this server's public address and the router sends outside port 443 here; the server asks again by itself, and "+
						"Server admin › Access from outside (or an agent's leafen_remote_access) says why it hasn't.")
					break
				}
				fmt.Fprintln(out, "Nothing answers HTTPS there yet: check the proxy, the port forwarding or the firewall.")
			case "name":
				fmt.Fprintln(out, "The certificate answering there is for another name.")
			case "expired":
				fmt.Fprintln(out, "The certificate answering there has expired.")
			case "untrusted":
				fmt.Fprintln(out, "This computer doesn't trust the certificate's issuer; devices that don't trust it will refuse it too.")
			case "elsewhere":
				fmt.Fprintln(out, "Something other than this server answers there: check that your proxy, port forwarding or Cloudflare tunnel "+
					"leads here (a Cloudflare tunnel that isn't connected answers its own error); the server checks again by itself.")
			}
			if check.answers() {
				way := liveConnectionsAt(cmd.Context(), settings.Address, epoch)
				if note := liveConnectionsNote(&serverLiveConnections{Address: settings.Address, Way: way}); note != "" {
					fmt.Fprintln(out, note)
				}
			}
			// What a Claude connector can't do there, if anything (connector_reach.go).
			if note := claudeConnectorPortNote(settings.Address); note != "" {
				fmt.Fprintln(out, note)
			}
			return nil
		},
	}
	command.Flags().StringVar(&address, "address", "", "the https address, such as https://wiki.example.com")
	command.Flags().StringVar(&certificate, "cert", "", "the certificate chain (PEM file) when the server takes HTTPS itself")
	command.Flags().StringVar(&key, "key", "", "the certificate's private key (PEM file)")
	command.Flags().BoolVar(&automatic, "automatic-certificate", false,
		"the server gets and renews the address's certificate itself (Let's Encrypt), with no certificate files")
	command.Flags().IntVar(&port, "port", 0, "the port the server takes HTTPS on with --cert or --automatic-certificate: 443 by default, "+
		"or in a container, for --automatic-certificate, the server's own published port")
	_ = command.MarkFlagRequired("address")
	return command
}
