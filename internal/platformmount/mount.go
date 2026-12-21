//go:build !leafen_noapps

package platformmount

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/platform"
	"slices"
)

// enabled says whether the platform layer answers: installed apps standing
// as services beside the pages, the messenger and the drive. It is on in
// every build that has apps; nil would
// leave it unmounted, with no platform.db and nothing under /a/. A build
// without apps (leafen_noapps) has no platform at all (noapps.go).
var enabled = func(context.Context) bool { return true }

// worker is the argument the program runs the platform's engine child for
// (internal/appengine): an app's worker, shut in.
const worker = "platform-worker"

// WorkerCommand is the command that starts an engine child: the program
// itself, again, for worker. The hosted JavaScript the services run
// (internal/hostedjs) starts its children by it too, apart from the apps'.
func WorkerCommand() (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return exec.Command(self, worker), nil
}

// RunWorker runs the engine's child when the program is started for one.
func RunWorker(args []string, stdin io.Reader, stdout io.Writer) (int, bool) {
	if len(args) == 0 || args[0] != worker {
		return 0, false
	}
	return appengine.RunChild(stdin, stdout), true
}

// RunCommand runs the platform's package commands when the program is
// started for one: `leafen platform-app sign <package> --key <key file> -o
// <signed package>` signs an app's package with a signing key made by
// `leafen app key`, whose fingerprint the manifest's developer.keyFingerprint
// names. Nothing here needs the platform on or a server running. Every
// command line they print — a next step, a usage, an error's — names the
// program as program does.
func RunCommand(program Program, args []string, stdout, stderr io.Writer) (int, bool) {
	// New apps are the app platform's: leafen app init and leafen app build of one (appcli.go).
	if code, ran := runAppCommand(program, args, stdout, stderr); ran {
		return code, true
	}
	if len(args) == 0 || args[0] != "platform-app" {
		return 0, false
	}
	if len(args) < 2 || args[1] != "sign" {
		fmt.Fprintln(stderr, "usage: "+signUsage(program))
		return 2, true
	}
	return report(signApp(program, args[2:], stdout), stderr), true
}

func signUsage(program Program) string {
	return program.Command("platform-app sign <package.zip> --key <key file> -o <signed package.zip>")
}

// signApp signs an app's package with the key file --key names and writes it
// to -o's file, the package and the two in any order.
func signApp(program Program, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("sign", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	keyFile, out := "", ""
	flags.StringVar(&keyFile, "key", "", "")
	flags.StringVar(&out, "o", "", "")
	flags.StringVar(&out, "output", "", "")
	packages := []string{}
	for rest := args; len(rest) > 0; {
		if err := flags.Parse(rest); err != nil {
			return fmt.Errorf("%v — usage: %s", err, signUsage(program))
		}
		if rest = flags.Args(); len(rest) > 0 {
			packages, rest = append(packages, rest[0]), rest[1:]
		}
	}
	if len(packages) != 1 || keyFile == "" || out == "" {
		return errors.New("usage: " + signUsage(program))
	}
	pack, err := os.ReadFile(packages[0])
	if err != nil {
		return err
	}
	key, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}
	signed, fingerprint, err := platform.SignPackage(pack, key)
	if errors.Is(err, platform.ErrNotSigningKey) {
		return fmt.Errorf("%w (%s makes one)", err, program.Command("app key <file>"))
	}
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, signed, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "signed %s with the key %s\n", out, fingerprint)
	return nil
}

// Make makes the platform when it is on, for the program to register; false
// while it is off. Its file, platform.db, then joins the server's data
// files, and each installed app answers at /a/<slug>/.
// The program calls it once, before it makes its server.
func Make() (Service, bool) {
	if enabled == nil {
		return Service{}, false
	}
	// Each engine runs as many children as below on a server with the memory
	// for them, and fewer on one that plans for less (appengine.Children; the
	// platform sizes them as it is given the server's checks).
	// Four children, two calls of one app at a time (internal/platform): one
	// busy app leaves room for the others. Two at fewest, one of them kept
	// for the calls people wait for.
	engine := appengine.New(appengine.Config{Children: 4, Least: 2, Command: WorkerCommand})
	// Long runs — an app's action kept running — take children of their own, four at once.
	long := appengine.New(appengine.Config{Children: 4, Least: 1, Command: WorkerCommand})
	// Rooms' loops — a game's referee each — take children apart from those: one
	// for each loop the server runs at once, so rooms in play hold back no app's
	// long run, and each loop has its child.
	loops := appengine.New(appengine.Config{Children: approoms.LoopsMax, Least: 1, Command: WorkerCommand})
	service := platform.New(platform.Config{Enabled: enabled, Engine: engine, LongEngine: long, LoopEngine: loops})
	datafiles.Register(service.DataFile())
	// Each app's own file joins the server's data files wherever the data folder is known.
	datafiles.Discover(platform.Discover)
	return Service{Name: platform.Name, Title: "Apps", Prefix: platform.Prefix, Routes: service.Routes,
		AppPasswordPaths: []AppPasswordPath{{Path: platform.EndpointsPrefix, Name: "App endpoints"}},
		Methods:          slices.DeleteFunc(slices.Clone(outbound.EndpointMethods), func(method string) bool { return slices.Contains(browserMethods, method) }),
		OpenToAnyone:     service.OpenToAnyone,
		FrameRoutes:      platform.FrameRoutes,
		BuildFiles:       platform.BuildFiles, Guest: service.Guest,
		Answers: service.Answers, Changes: service.Changes, AgentAsks: service.AgentAsks, AppQuestion: service.AgentQuestion,
		ToolGroups: service.AgentTools(), Delivery: service.UseDelivery, Departure: service.Departure(), AppsInstalled: service.AppsInstalled, AppNames: service.AppNames,
		AppSlugs: service.AppSlugs,
		Shutdown: service.Shutdown,
		Lines: func(ctx context.Context, userID string) []Line {
			lines := []Line{}
			for _, line := range service.Lines(ctx, userID) {
				lines = append(lines, Line(line))
			}
			return lines
		},
		PagesApps: func(ctx context.Context, userID string, all bool) []PagesApp {
			apps := []PagesApp{}
			for _, each := range service.PagesListed(ctx, userID, all) {
				apps = append(apps, PagesApp(each))
			}
			return apps
		},
		StartApps: func(ctx context.Context, userID string) []StartApp {
			apps := []StartApp{}
			for _, each := range service.StartApps(ctx, userID) {
				apps = append(apps, StartApp(each))
			}
			return apps
		},
		DriveApps: func(ctx context.Context, userID string, all bool) ([]DriveApp, error) {
			found, err := service.DriveApps(ctx, userID, all)
			apps := []DriveApp{}
			for _, each := range found {
				makes := []DriveAppMake{}
				for _, made := range each.Makes {
					makes = append(makes, DriveAppMake(made))
				}
				apps = append(apps, DriveApp{ID: each.ID, Slug: each.Slug, Name: each.Name, Description: each.Description, Icon: each.Icon, Open: each.Open,
					PrimaryMimeTypes: each.PrimaryMimeTypes, SecondaryMimeTypes: each.SecondaryMimeTypes,
					PrimaryFileExtensions: each.PrimaryFileExtensions, SecondaryFileExtensions: each.SecondaryFileExtensions,
					Makes: makes, SharedDrives: each.SharedDrives, May: each.May, Allowed: each.Allowed})
			}
			return apps, err
		}}, true
}

// browserMethods are those a service takes without naming them.
var browserMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
