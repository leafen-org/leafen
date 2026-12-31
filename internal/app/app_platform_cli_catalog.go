//go:build !leafen_noapps

package app

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"leafen.org/leafen/internal/applisting"
	"leafen.org/leafen/internal/countwords"
)

// appCatalogCommand makes a catalog's signed index from the entries
// `leafen app publish` wrote (docs/apps.md "Distribution"): every
// apps/<id>/app.json under the folder, its featured.json and retired.json
// (app ids), revoked.json (id, packageHash, reason) and platform-revoked.json
// (the platform's apps: key or digest, reason) when it has them,
// into catalog.json and catalog.json.sig, signed by the catalog's list
// key. Of an entry's older versions, those revoked are left out, and any no
// server would be given refuse the entry (internal/applisting). It reads the result back as a server would, so a catalog it writes
// is one Leafen accepts. The official catalog is made this way at each
// release.
func appCatalogCommand() *cobra.Command {
	keyPath, name := "", ""
	command := &cobra.Command{
		Use: "catalog <folder> --key <file>", Short: "Make a catalog's signed index from the entries the app publish command wrote", Args: appArguments("catalog folder", true),
		RunE: func(command *cobra.Command, args []string) error {
			if err := appKeyMissing(keyPath, appTypedCommand("catalog", args[0])); err != nil {
				return err
			}
			private, _, err := readAppKeyFile(keyPath)
			if err != nil {
				return err
			}
			folder := args[0]
			if info, err := os.Stat(folder); err != nil || !info.IsDir() {
				return errors.New("there's no catalog folder " + folder + ": give the one `" + leafenCommand("app publish <package> -o <folder>") + "` wrote an app's entry into")
			}
			paths, err := filepath.Glob(filepath.Join(folder, "apps", "*", "app.json"))
			if err != nil {
				return err
			}
			if len(paths) == 0 {
				return errors.New("no apps/<id>/app.json under " + folder + " (write them with `" + leafenCommand("app publish <package.leafenapp> -o "+typedDirWord(folder)) + "`)")
			}
			sort.Strings(paths)
			apps, schema := make([]json.RawMessage, 0, len(paths)), 1
			for _, path := range paths {
				raw, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				kind := struct {
					Kind string `json:"kind"`
				}{}
				if json.Unmarshal(raw, &kind) != nil {
					return errors.New(path + " isn't JSON")
				}
				// An app on the app platform's entry makes a schema 2 index, which a server older than it refuses
				// (app_platform_catalog_service_apps.go); page plugins alone stay schema 1 for those.
				if kind.Kind == appCatalogKindServiceApp {
					schema = 2
				}
				// An older version revoked since is offered to no one.
				raw, left, err := applisting.OlderWithoutRevoked(folder, raw)
				if err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				if problem := applisting.OlderProblem(raw, appVersionChange); problem != "" {
					return fmt.Errorf("%s %s", path, problem)
				}
				if len(left) > 0 {
					fmt.Fprintf(command.OutOrStdout(), "left out of %s, revoked: %s\n", path, strings.Join(left, ", "))
				}
				apps = append(apps, json.RawMessage(raw))
			}
			index := map[string]any{"schema": schema, "catalog": name, "apps": apps}
			for _, part := range []string{"featured", "retired", "revoked", "platform-revoked"} {
				raw, err := os.ReadFile(filepath.Join(folder, part+".json"))
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return err
				}
				if !json.Valid(raw) {
					return errors.New(part + ".json isn't JSON")
				}
				if part == "platform-revoked" {
					part = "platformRevoked"
				}
				index[part] = json.RawMessage(raw)
			}
			encoded, err := json.MarshalIndent(index, "", "  ")
			if err != nil {
				return err
			}
			encoded = append(encoded, '\n')
			// A server reads an index up to a size; the entries' icons count.
			if len(encoded) > appCatalogIndexMaxBytes {
				return fmt.Errorf("the index is %d bytes, over the %d a server reads", len(encoded), appCatalogIndexMaxBytes)
			}
			signature := ed25519.Sign(private, append([]byte(appCatalogSignatureMessage), encoded...))
			public := base64.StdEncoding.EncodeToString(private.Public().(ed25519.PublicKey))
			sig := base64.StdEncoding.EncodeToString(signature)
			// Read back as a server reads a catalog it trusts: a bad entry stops here, not on every server.
			parsed, err := verifyAppCatalog(public, encoded, []byte(sig))
			if err != nil {
				return fmt.Errorf("the catalog wouldn't read: %w", err)
			}
			for _, entry := range append(slices.Clone(parsed.Apps), parsed.ServiceApps...) {
				for position, older := range entry.Older {
					// A server passes over an older version it can't read: said here, where it is mended.
					if problem := appCatalogEntryProblem(entry.at(older)); problem != "" {
						return fmt.Errorf("the catalog's %q older[%d] %s", entry.ID, position, problem)
					}
				}
			}
			// A retired id no entry has retires nothing: a misspelt one would leave the app offered.
			for _, id := range parsed.Retired {
				if !slices.ContainsFunc(append(parsed.Apps, parsed.ServiceApps...), func(entry appCatalogApp) bool { return entry.ID == id }) {
					return fmt.Errorf("retired.json names %q, which no apps/<id>/app.json lists", id)
				}
			}
			indexPath, sigPath := filepath.Join(folder, "catalog.json"), filepath.Join(folder, "catalog.json.sig")
			if err := os.WriteFile(indexPath, encoded, 0o644); err != nil {
				return err
			}
			if err := os.WriteFile(sigPath, []byte(sig+"\n"), 0o644); err != nil {
				return err
			}
			out := command.OutOrStdout()
			digest := sha256.Sum256(encoded)
			fmt.Fprint(out, countwords.Sprintf("wrote %s (%d apps, sha256 %s) and %s\n", indexPath, len(parsed.Apps)+len(parsed.ServiceApps), hex.EncodeToString(digest[:]), sigPath))
			fmt.Fprintf(out, "list key (a catalog's address is trusted with it):\n%s\n", public)
			fmt.Fprintf(out, "attach both to the release; a server reads <address of catalog.json> and that address with .sig\n")
			return nil
		},
	}
	command.Flags().StringVar(&keyPath, "key", "", "the catalog's list key, a `file` made by the app key command")
	command.Flags().StringVar(&name, "name", "", "the catalog's name in its index")
	return command
}
