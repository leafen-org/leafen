package platformmount

// Program names the program in the command lines the platform's commands
// print for a person or an agent to run next — their next steps, their
// usage, their errors —, by the rule the program keeps in one place
// (internal/app's TypedCommand and TypedWord), handed in as this package
// never imports internal/app: the desktop app's program as it is typed
// (its full path on a Mac, which no terminal finds by its name), the
// server's leafen.
type Program struct {
	// Command is a command line of the program as it is typed to run it
	// here: line after the program, then each of words — a file or a
	// folder — as one word.
	Command func(line string, words ...string) string
	// Word is a file or a folder as one word of such a line, for one
	// that comes after words Command's line holds as they are.
	Word func(word string) string
}
