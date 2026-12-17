// Command leafen-schema-baseline checks the two schema baselines
// (internal/app/schema_baseline.go, internal/app/schema_baseline_fresh.go):
// that a fresh database takes the schema baseline and the migrations after
// it one by one and passes their checks, that this build's PocketBase makes
// what that baseline was recorded over, and that another fresh database
// given the new data folders' baseline, as a new data folder takes it in one
// step, comes out the same — sqlite_master and every table, row for row:
//
//	go run ./cmd/leafen-schema-baseline
//
// A new migration has the new data folders' baseline stamped again, from
// the migrations run one by one on a fresh database, and checked as above
// before it's written (the web build fails until it is):
//
//	go run ./cmd/leafen-schema-baseline -stamp
//
// The schema baseline stays as it is. After a PocketBase update that changes
// its users table or collection, a new data folder's start stops; update the
// baseline's statements for it, then record what they are written over again
// and check it:
//
//	go run ./cmd/leafen-schema-baseline -write
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"leafen.org/leafen/internal/app"
)

func main() {
	path := flag.String("baseline", "internal/app/schema_baseline.json", "the schema baseline's file")
	freshPath := flag.String("fresh", "internal/app/schema_baseline_fresh.json", "the new data folders' baseline's file")
	write := flag.Bool("write", false, "record again what of PocketBase's own the schema baseline replaces")
	stamp := flag.Bool("stamp", false, "stamp the new data folders' baseline again from the migrations")
	flag.Parse()
	scratch, err := os.MkdirTemp("", "leafen-schema-baseline-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(scratch)
	switch {
	case *write:
		source, err := os.ReadFile(*path)
		if err != nil {
			log.Fatal(err)
		}
		encoded, err := app.RecordSchemaBaseline(scratch, source)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(*path, encoded, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("recorded %s; stamp the new data folders' baseline again (-stamp), then build again and check them\n", *path)
	case *stamp:
		encoded, err := app.StampSchemaFreshBaseline(scratch)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(*freshPath, encoded, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("stamped %s and checked it makes the database the migrations make\n", *freshPath)
	default:
		summary, err := app.CheckSchemaBaseline(scratch)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(summary)
	}
}
