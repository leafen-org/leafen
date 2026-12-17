// Command messenger makes a synthetic company's messenger file and measures
// what people wait for in it: opening a conversation, scrolling up to old
// messages, searching, and their unread counts. It writes and reads through
// the messenger's own store (internal/messenger/store), so what it measures is
// what the server does.
//
//	go run ./bench/messenger make -file bench-run/messenger.db -people 300 -days 1825 -per-day 100
//	go run ./bench/messenger measure -file bench-run/messenger.db
//
// make stops early, keeping what it made, when the file's disk would have
// less free than -keep-free; measure reads only. Both use synthetic people
// and words only.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "make":
		err = makeCommand(os.Args[2:])
	case "measure":
		err = measureCommand(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "messenger bench:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: messenger make|measure -file <messenger.db> [flags]")
	os.Exit(2)
}
