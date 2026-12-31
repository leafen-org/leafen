package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"
	pocketbasecmd "ganigeorgiev.com/pocketbase/pocketbase/cmd"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func registerCommands(pb *pocketbase.PocketBase) {
	leafen := []*cobra.Command{
		dataFree(mcpCommand()),
		clearsWhenStopped(serverData(backupCommand(pb))),
		clearsWhenStopped(restoreCommand(pb)),
		clearsWhenStopped(restoreServiceCommand(pb)),
		lostSettingsKeyCommand(pb),
		dataFree(backupCodeCommand()),
		dataFree(memoryLimitCommand()),
		// The app commands work on an app's own files, and dev starts its
		// own throwaway server, wherever --dir stands on the line.
		dataFree(appCommand()),
		serverData(tailscaleCommand(pb)),
		serverData(addressCommand(pb)),
		serverData(accountCommand(pb)),
		serverData(connectCommand(pb)),
		dataFree(setupCommand(pb)),
		dataFree(updateFailureCommand(pb)),
		dataFree(&cobra.Command{
			Use:   "doctor",
			Short: "Inspect the native Leafen runtime",
			Run: func(cmd *cobra.Command, _ []string) {
				slots, limit, source := plannedSQLiteLookaside()
				report := map[string]any{
					"status":     "ok",
					"generation": 2,
					"database":   "data.db",
					"processes":  1,
					// What a server here sets at its start (sqlite_lookaside.go).
					"sqliteLookaside": map[string]any{"slot": sqliteLookasideSlot, "slots": slots,
						"memoryLimitMiB": limit / memoryMiB, "limitFrom": source},
					// What the memory plan gives (memory_plan.go).
					"memoryPlan": serverMemoryPlan(),
					// Settings given that the server could not use (setting_refusals.go).
					"settingsNotUsed": settingRefusals(),
				}
				// A data folder the server's start refuses is said so, with
				// its reason (data_folder_doctor.go).
				if err := dataFolderRefusal(pb.DataDir()); err != nil {
					report["status"], report["reason"] = "refused", err.Error()
				}
				_ = json.NewEncoder(cmd.OutOrStdout()).Encode(report)
			},
		}),
	}
	// PocketBase silences its root's error output, since the program writes
	// the error a command returns itself (cmd/leafen); a line a Leafen
	// command writes to the person there — a notice that couldn't be mailed,
	// an app folder's warnings — goes to standard error (2026-11-17: the
	// reset-password command's "couldn't be mailed" line never showed).
	for _, command := range leafen {
		command.SetErr(os.Stderr)
		// One that works on the data beside a running server is told of by its file's time (workspace_change_heard.go).
		if !isDataFree(command) {
			notesDataWritten(command, pb.DataDir)
		}
	}
	describeRootCommand(pb.RootCmd)
	pb.RootCmd.AddCommand(servesUntilRestarted(pb, takesTryApps(pocketbasecmd.NewServeCommand(pb, false))))
	pb.RootCmd.AddCommand(leafen...)
}

// describeRootCommand makes the program's own help and version Leafen's.
// PocketBase hides cobra's help command, so `help` was an unknown command
// (2026-11-19: `leafen help` and `leafen-desktop help`), and names itself:
// its root read "<program> CLI", --dir "the PocketBase data directory" and
// --version PocketBase's own, "(untracked)". The version is the build the
// server's start line names (server_build_start_line.go). The desktop app's
// program says what it does without a command (desktop/server_command.go).
func describeRootCommand(root *cobra.Command) {
	root.Short = "Leafen's server and its commands"
	root.Long = "Leafen's server: `serve` runs it, and the commands below set it up, back it up, restore it and connect agents to it, " +
		"working on the data folder --dir names."
	root.Version = serverBuildName(serverBuildStampOf())
	// nil gives back cobra's own `help [command]`, listed with the rest.
	root.SetHelpCommand(nil)
	if dir := root.PersistentFlags().Lookup("dir"); dir != nil {
		dir.Usage = "the folder Leafen keeps its data in"
	}
}

const dataFreeAnnotation = "leafenDataFree"

// dataFree marks a command that opens no data folder: it runs without the
// server's start, which makes one where it runs (2026-10-18: `leafen doctor`
// and the rest left data.db, auxiliary.db and .notify behind, and `leafen
// mcp` started beside a server opened that server's databases).
func dataFree(command *cobra.Command) *cobra.Command {
	if command.Annotations == nil {
		command.Annotations = map[string]string{}
	}
	command.Annotations[dataFreeAnnotation] = "true"
	return command
}

// isDataFree says whether a command, or the command it belongs to, is data-free.
func isDataFree(command *cobra.Command) bool {
	for ; command != nil; command = command.Parent() {
		if command.Annotations[dataFreeAnnotation] == "true" {
			return true
		}
	}
	return false
}

const serverDataAnnotation = "leafenServerData"

// serverData marks a command that works on a server's data folder as it is,
// beside the server or with it stopped: pointed at a folder that holds no
// Leafen data, it says which folder it looked in and makes nothing there,
// where the server's start would make a new, empty one (2026-11-17:
// `connect` given the wrong --dir made a database there and said the server
// wasn't set up yet).
func serverData(command *cobra.Command) *cobra.Command {
	if command.Annotations == nil {
		command.Annotations = map[string]string{}
	}
	command.Annotations[serverDataAnnotation] = "true"
	return command
}

// needsServerData says whether a command, or the command it belongs to, works on a server's data.
func needsServerData(command *cobra.Command) bool {
	for ; command != nil; command = command.Parent() {
		if command.Annotations[serverDataAnnotation] == "true" {
			return true
		}
	}
	return false
}

// holdsServerData says whether a folder holds a Leafen server's data.
func holdsServerData(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, dataDatabaseFile))
	return err == nil && info.Mode().IsRegular()
}

// NoServerDataError is a command on a server's data that found none in the
// folder it looked in, and made nothing there. The desktop app's program,
// which looks in the app's own data unless --dir names another, says it in
// its own words where it looked in the app's.
type NoServerDataError struct{ Dir string }

// Error says which folder the command looked in and how to name the server's
// own, in the words of the program that runs: the desktop app's program
// serves no container (2026-12-06: its `backup --dir` on an empty folder
// told the person about `leafen serve` and Docker).
func (failure *NoServerDataError) Error() string {
	if program := typedDesktopProgram; program != "" {
		return fmt.Sprintf("no Leafen data in %s, and nothing was made there: name a folder that holds Leafen data with --dir, "+
			"the one `%s serve --dir` serves, or leave --dir out for the app's own data", failure.Dir, program)
	}
	return fmt.Sprintf("no Leafen data in %s, and nothing was made there: name the folder the server keeps its data in "+
		"with --dir, the one its `leafen serve --dir` names (with Docker, run the command as `docker compose exec leafen leafen …`)", failure.Dir)
}

// typedDesktopProgram is the desktop app's program as a command it prints is
// typed to run it again, while it runs a command line or the window's own
// server (UseDesktopProgram); "" where the server's own program, leafen, runs.
var typedDesktopProgram string

// UseDesktopProgram says the desktop app's program runs, typed as typed:
// what its commands print names it, with --dir or without, and so does what
// the window's own server tells an agent on this computer to run.
func UseDesktopProgram(typed string) { typedDesktopProgram = typed }

// leafenTypedProgram is this program as a command an agent types to run it
// again: the desktop app's own, else leafen, with the --dir the command line
// named where that is another folder than its own (typedDataDir).
func leafenTypedProgram() string {
	program := "leafen"
	if typedDesktopProgram != "" {
		program = typedDesktopProgram
	}
	if typedDataDir != "" {
		program += " --dir " + typedDirWord(typedDataDir)
	}
	return program
}

// leafenCommand is a command line of this program as an agent types it to
// run it here: every command a command prints for the agent to run next
// names the program so (the desktop app's has no leafen on the terminal's
// path — on a Mac its full path, on Windows as PowerShell runs it), and the
// server's program, and its container's, stay leafen.
func leafenCommand(line string) string { return leafenTypedProgram() + " " + line }

// TypedCommand is a command line of this program as a person or an agent
// types it to run it here (leafenCommand), each of words — a file or a
// folder — one word of it, quoted as a terminal here takes it (TypedWord):
// a command another package of the program runs prints its next ones by
// this one rule (internal/platformmount's app platform commands), as the
// app commands here do.
func TypedCommand(line string, words ...string) string {
	for _, word := range words {
		line += " " + typedDirWord(word)
	}
	return leafenCommand(line)
}

// TypedWord is a file or a folder as one word of a command line a terminal
// here takes (typedDirWord), for a word TypedCommand's line can't end with.
func TypedWord(word string) string { return typedDirWord(word) }

// asServerProgram is a text as the server's own program gives it: the
// desktop app's program, typed as its path, and the data folder its --dir
// names, named leafen. The room a server checks its texts for as it starts —
// the MCP instructions', the tools' descriptions', the operations map's — is
// measured so, as no folder the app is installed in, nor the folder it
// serves, may stop its own server; the path takes from their spare.
func asServerProgram(text string) string {
	if program := leafenTypedProgram(); program != "leafen" {
		return strings.ReplaceAll(text, program+" ", "leafen ")
	}
	return text
}

// serverStartWords says how the server for the data a command looked in is
// started, in the words of the program that runs: the desktop app's program
// on the app's own data opens the app, and on a folder --dir names serves it
// itself, the command naming that folder; the server's own program, `leafen
// serve` or its container.
func serverStartWords() string {
	switch {
	case typedDesktopProgram == "":
		return "run `leafen serve`, or start the container"
	case setupApp != nil:
		return "open the Leafen app"
	default:
		return "run `" + leafenCommand("serve") + "`"
	}
}

func noServerDataError(dir string) error {
	if absolute, err := filepath.Abs(dir); err == nil {
		dir = absolute
	}
	return &NoServerDataError{Dir: dir}
}

// Execute runs the command line: a data-free command on its own, any other
// after the server's start. A line that doesn't read — an unknown command or
// flag, a flag without its value, words the command takes none of — ends
// with its error before the server's start, which makes the data folder
// (2026-10-29: `restore --file` left data.db, auxiliary.db and .notify in the
// empty folder it named; 2026-12-06: so did `restore` given its backup
// without --input), as does the program named alone, which says its help,
// and a command on a server's data pointed at a folder with none
// (serverData).
func Execute(pb *pocketbase.PocketBase) error {
	command, rest, err := pb.RootCmd.Find(os.Args[1:])
	// What the command prints next names the folder its --dir did.
	noteTypedDataDir(pb, command)
	// A restore into a folder with no database needs no start (restore_before_start_run.go).
	if err == nil && restoreRunsWithoutStart(pb, command) {
		return runFollowingStop(pb.RootCmd)
	}
	if err != nil || command == pb.RootCmd || isDataFree(command) || !commandLineReads(command, rest) {
		return pb.RootCmd.Execute()
	}
	if needsServerData(command) {
		if !holdsServerData(pb.DataDir()) {
			// Its data may be aside, a restore having stopped halfway.
			_, err := waitingStartWork(pb.DataDir())
			return cmp.Or(err, noServerDataError(pb.DataDir()))
		}
		// It may write beside the running server (sqlite_write_beside_server.go).
		besideServer = true
	}
	serveCommandLine = command.Name() == "serve"
	if serveCommandLine {
		if err := serveAddressesFree(command, rest); err != nil {
			return err
		}
		if err := readTryApps(command, rest); err != nil {
			return err
		}
		holdFailedUpdate = true
	}
	// A stop is the server's end and any other command's failure (command_stopped.go).
	end := func(err error) error { return err }
	if !serveCommandLine {
		end = followCommandStop(pb, command)
	}
	endOnConsoleStop(command)
	err = besideServerBusy(end(pb.Execute()))
	// A server whose program started anew beside it to finish a restore ends
	// as that one ends (server_restart_windows.go).
	if restarted, restartedErr := waitRestartedServer(); restarted {
		return restartedErr
	}
	// A serve whose update failed waits, saying so, rather than ending to be
	// started again into the same failure (schema_migration_failure.go).
	if failure := currentUpdateFailure(); err != nil && serveCommandLine && failure != nil {
		waitOnFailedUpdate(pb, failure)
	}
	return err
}

// serveAddressesFree says whether the addresses `serve` will listen on can be
// taken, before the server's start opens the data folder or brings it up to
// date: on one another program holds, the server used to bring old data up to
// date and only then stop, leaving it newer than the program it serves with
// (2026-11-06: "bind: address already in use" after the migration). The
// addresses are PocketBase's: --http and --https, or theirs by default.
func serveAddressesFree(command *cobra.Command, args []string) error {
	// Read as the command reads them (commandLineReads), so another flag's
	// value isn't taken for a domain.
	flags, err := commandLineFlags(command, args)
	if err != nil {
		return nil
	}
	domains := flags.NArg() > 0
	addresses := []string{commandLineValue(flags, "http"), commandLineValue(flags, "https")}
	if addresses[0] == "" {
		addresses[0] = map[bool]string{true: "0.0.0.0:80", false: "127.0.0.1:8090"}[domains]
	}
	if addresses[1] == "" && domains {
		addresses[1] = "0.0.0.0:443"
	}
	// Plain HTTP is answered at once while the data is brought up to date
	// (schema_migration_answer.go).
	if addresses[1] == "" {
		serveEarlyAddress = addresses[0]
	}
	for _, address := range addresses {
		if address == "" {
			continue
		}
		listener, err := net.Listen("tcp", address)
		if err != nil {
			return fmt.Errorf("%s can't be listened on (%w); the data folder is left as it is", address, err)
		}
		_ = listener.Close()
	}
	// A start that takes long says so there (start_opening_answer.go).
	tellLongStart()
	return nil
}

// commandLineReads says whether args name only flags the command has, each
// with the value it needs, and words it takes (its Args), reading them into
// stand-ins so the command's own flags stay unset for its run.
func commandLineReads(command *cobra.Command, args []string) bool {
	check, err := commandLineFlags(command, args)
	return err == nil && command.ValidateArgs(check.Args()) == nil
}

// commandLineFlags reads args as the command will, into stand-ins, so what
// a command was given can be looked at before its run without setting its
// own flags.
func commandLineFlags(command *cobra.Command, args []string) (*pflag.FlagSet, error) {
	flags := pflag.NewFlagSet(command.Name(), pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	add := func(flag *pflag.Flag) {
		if flags.Lookup(flag.Name) == nil {
			flags.AddFlag(&pflag.Flag{Name: flag.Name, Shorthand: flag.Shorthand, NoOptDefVal: flag.NoOptDefVal,
				Value: &standInFlagValue{kind: flag.Value.Type()}})
		}
	}
	command.Flags().VisitAll(add)
	command.InheritedFlags().VisitAll(add)
	return flags, flags.Parse(args)
}

// commandLineValue is a flag's value as commandLineFlags read it, "" for one
// not given.
func commandLineValue(flags *pflag.FlagSet, name string) string {
	if flag := flags.Lookup(name); flag != nil {
		return strings.TrimSpace(flag.Value.String())
	}
	return ""
}

// standInFlagValue takes any value for a flag of its kind.
type standInFlagValue struct{ kind, text string }

func (value *standInFlagValue) String() string        { return value.text }
func (value *standInFlagValue) Set(text string) error { value.text = text; return nil }
func (value *standInFlagValue) Type() string          { return value.kind }
