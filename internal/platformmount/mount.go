//go:build !leafen_noapps

package platformmount

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/coderun"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/platform"
	"leafen.org/leafen/internal/tryapps"
)

// enabled says whether the platform layer answers: installed apps standing
// as services beside the pages, the messenger and the drive. It is on in
// every build that has apps; nil would
// leave it unmounted, with no platform.db and nothing under /a/. A build
// without apps (leafen_noapps) has no platform at all (noapps.go).
var enabled = func(context.Context) bool { return true }

// FindsPeople names the platform among the services the server's directory of
// people is open for (datafiles.File's For): its apps are told whom it lets
// people find, whichever of the others are off.
var FindsPeople = []string{platform.Name}

// worker is the argument the program runs the platform's engine child for
// (internal/appengine): an app's worker, shut in.
const worker = "platform-worker"

// codeWorker is the argument the program runs the child of others' code for
// (internal/coderun): a module an app was given, shut in.
const codeWorker = "platform-code"

// WorkerCommand is the command that starts an engine child: the program
// itself, again, for worker. The hosted JavaScript the services run
// (internal/hostedjs) starts its children by it too, apart from the apps'.
func WorkerCommand() (*exec.Cmd, error) { return itself(worker) }

func itself(role string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return exec.Command(self, role), nil
}

// RunWorker runs a child, the engine's or that of others' code, when the
// program is started for one.
func RunWorker(args []string, stdin io.Reader, stdout io.Writer) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case worker:
		return appengine.RunChild(stdin, stdout), true
	case codeWorker:
		return coderun.RunChild(stdin, stdout), true
	}
	return 0, false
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
	pack, err := readPackage(packages[0])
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

// appsAhead is how far ahead of the wall's the apps' clock is: not at all, but
// on a server started to try apps (internal/tryapps).
func appsAhead() time.Duration {
	if here := tryapps.Here(); here != nil {
		return here.Ahead()
	}
	return 0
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
	// for the calls people wait for. Four more run the calls that only read,
	// three of one app at a time, on a server with the memory for them, and
	// four, one at fewest, the actions one app runs of another.
	// Where the memory leaves two children, one app's two calls hold them both:
	// another app's then has a spare.
	engine := appengine.New(appengine.Config{Children: 4, Least: 2, Readers: 4, Called: 4, Spare: 1, Command: WorkerCommand, Ahead: appsAhead})
	// Long runs — an app's action kept running — take children of their own, four at once.
	long := appengine.New(appengine.Config{Children: 4, Least: 1, Command: WorkerCommand, Ahead: appsAhead})
	// Rooms' loops — a game's referee each — take children apart from those: one
	// for each loop the server runs at once, so rooms in play hold back no app's
	// long run, and each loop has its child.
	loops := appengine.New(appengine.Config{Children: approoms.LoopsMax, Least: 1, Command: WorkerCommand, Ahead: appsAhead})
	// What others wrote for an app runs apart from every app's own runs, one at a time.
	code := coderun.New(coderun.Config{Command: func() (*exec.Cmd, error) { return itself(codeWorker) }, Ahead: appsAhead})
	service := platform.New(platform.Config{Enabled: enabled, Engine: engine, LongEngine: long, LoopEngine: loops, Code: code})
	datafiles.Register(service.DataFile())
	// Each app's own file joins the server's data files wherever the data folder is known.
	datafiles.Discover(platform.Discover)
	return Service{Name: platform.Name, Title: "Apps", Prefix: platform.Prefix, Routes: service.Routes,
		AppPasswordPaths: []AppPasswordPath{{Path: platform.EndpointsPrefix, Name: "App endpoints", Wanted: service.TakesAppPasswords}},
		Methods:          slices.DeleteFunc(slices.Clone(outbound.EndpointMethods), func(method string) bool { return slices.Contains(browserMethods, method) }),
		OpenToAnyone:     service.OpenToAnyone,
		ShortAddress:     service.ShortAddress,
		UseDirectory:     service.UseDirectory,
		FrameRoutes:      platform.FrameRoutes,
		BodyLimits:       platform.BodyLimits,
		BuildFiles:       platform.BuildFiles, Guest: service.Guest,
		Answers: service.Answers, Changes: service.Changes, AgentAsks: service.AgentAsks, AgentNames: service.AgentNames, AgentSends: service.AgentSends, AppQuestion: service.AgentQuestion,
		ToolGroups: service.AgentTools(), Delivery: service.UseDelivery, Departure: service.Departure(), AppsInstalled: service.AppsInstalled, OpenToCompany: service.OpenToCompany,
		UpdateApp: service.UpdateApp, UpdateWaits: service.UpdateWaits, ServerSet: service.ServerSet, AppNames: service.AppNames, AppOutgrown: service.Outgrown, AppPictures: service.PicturesOutside,
		AppsReported: service.AppsReported, AppSlugs: service.AppSlugs,
		AddressAtOutside: service.AddressAtOutside, CalledFromOutside: platform.CalledFromOutside,
		LargestApps: func(ctx context.Context, userID string, most int) []AppUse {
			uses := []AppUse{}
			for _, each := range service.LargestApps(ctx, userID, most) {
				uses = append(uses, AppUse(each))
			}
			return uses
		},
		UsesApp: service.UsesApp, ManagesApp: service.ManagesApp, HandedApps: service.HandedApps, AboutApp: service.AboutApp, TakesFiles: service.TakesFiles,
		UseDrive: func(drive AppDrive) { service.UseDrive(driveOf(drive)) },
		Shutdown: service.Shutdown, StoreTaken: service.StoreTaken,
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
		BringIn: service.BringIn(),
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

// driveOf is the drive as the platform takes it.
func driveOf(drive AppDrive) platform.AppDrive {
	return platform.AppDrive{On: drive.On, Route: drive.Route, Clear: drive.Clear, Restore: drive.Restore, Files: drive.Files,
		GuestBytes: drive.GuestBytes, ForgetGuests: drive.ForgetGuests,
		Keep: func(ctx context.Context, run platform.DriveRun, sent platform.DriveSent) (string, error) {
			id, err := drive.Keep(ctx, DriveRun(run), DriveSent(sent))
			if errors.Is(err, ErrDriveFull) {
				err = platform.ErrDriveFull
			}
			return id, err
		},
		Serve: func(response http.ResponseWriter, request *http.Request, run platform.DriveRun) {
			drive.Serve(response, request, DriveRun(run))
		},
		Uses: func(ctx context.Context) (map[string]platform.DriveUse, error) {
			found, err := drive.Uses(ctx)
			uses := make(map[string]platform.DriveUse, len(found))
			for app, use := range found {
				uses[app] = platform.DriveUse(use)
			}
			return uses, err
		},
		Take: func(ctx context.Context, appID, userID string, since time.Time) ([]platform.DriveFile, error) {
			found, err := drive.Take(ctx, appID, userID, since)
			taken := make([]platform.DriveFile, len(found))
			for at, file := range found {
				taken[at] = platform.DriveFile(file)
			}
			return taken, err
		}}
}
