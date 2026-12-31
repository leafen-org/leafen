// Command leafen is Leafen's server without the desktop app's window, as the
// Docker image runs it and as Leafen runs on Linux, which has no desktop app:
// `leafen serve --http=… --dir=…` and the server's other commands, and the
// app worker the app platform starts this executable again as. It links no
// window libraries, so the image carries none; the desktop app (desktop/)
// runs the same server beside its window.
package main

import (
	"os"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/commandline"
	"leafen.org/leafen/internal/containerstart"
	"leafen.org/leafen/internal/netproxy"
	"leafen.org/leafen/internal/platformmount"
	"leafen.org/leafen/internal/servicemount"
)

func main() {
	os.Exit(run())
}

// run runs the command line and says how it ended, once its output is all
// written (commandline.Prepare).
func run() int {
	// In Leafen's image, started as root, the folders mounted for it become
	// the data's owner's and the program that user, before anything opens
	// a file in them (internal/containerstart).
	containerstart.TakeFolders(os.Args[1:])
	// Requests out go by the environment's proxy, as the desktop app's do
	// where the person set none.
	netproxy.Install()
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "app-worker" {
		return app.RunAppWorker(os.Stdin, os.Stdout)
	}
	if code, ran := platformmount.RunWorker(args, os.Stdin, os.Stdout); ran {
		return code
	}
	// Typed in a terminal, it writes there as the desktop app's program
	// does: on Windows, PowerShell reads what it pipes in the console's code
	// page (internal/commandline).
	finish := commandline.Prepare(args)
	defer finish()
	// The app platform's commands first: a new app is one of its apps, and
	// the page plugins' own commands take the rest of leafen app. What they
	// print to run next names the program as the server's commands do. Both
	// read the line without the program's own flags (commandline.Words).
	words := commandline.Words(args)
	program := platformmount.Program{Command: app.TypedCommand, Word: app.TypedWord, VersionChange: app.VersionChange, StartServer: app.StartTryServer}
	if code, ran := platformmount.RunCommand(program, words, os.Stdout, os.Stderr); ran {
		return code
	}
	if len(words) > 0 && words[0] == "app" {
		return app.RunAppCommand("leafen", words[1:])
	}
	// The services beside the pages — the messenger, the drive and its
	// office, the platform's installed apps — as the desktop app mounts them
	// (internal/servicemount).
	servicemount.Mount()
	// What is checked for the reviewed list is looked through by the services that would bring it in.
	if len(words) > 0 && words[0] == "share" {
		return app.RunShareCommand("leafen", words[1:])
	}
	if err := app.Execute(app.New()); err != nil {
		return commandline.Failed(err)
	}
	return 0
}
