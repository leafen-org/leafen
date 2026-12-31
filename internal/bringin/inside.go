package bringin

// Inside is what is in a part by its names: its tables, with their columns and
// views, and what runs by itself. Look gives it beside the counts where it is
// asked to (Looking.Names), for what is written of a file
// (internal/app/share_readme.go); it goes nowhere with a file
// or a link, as what those say of themselves isn't read.
//
// A Name is the file's own words, for whoever writes it out to keep from being
// read as anything but a name. A Type is a word of the service's own.
type Inside struct {
	Tables []Table
	// Runs are those of no table alone.
	Runs []Run
}

// Table is a database, or a channel's list.
type Table struct {
	Name    string
	Columns []Column
	Views   []View
	Runs    []Run
}

// Column is one of a table's, and Leads where it leads or what it reads, none
// for one that has its own values alone.
type Column struct {
	Name, Type string
	Leads      Told
}

// View is one of the ways a table is shown.
type View struct{ Name, Type string }

// Run is one thing that runs by itself: Starts is when it does, and Does each
// thing it does then, in order, but for the last More of them. Off says it was
// off where the file was made.
type Run struct {
	Name   string
	Starts Told
	Does   []Told
	More   int
	Off    bool
}

// Told is words of Leafen's, in English, with a name of the file's at each %s.
type Told struct {
	Words string
	Names []string
}
