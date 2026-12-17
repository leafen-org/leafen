// Command leafen-korean-table checks the table of the Korean dictionary's
// words made of others the search engine reads (internal/searchengine/
// korean_made.go): that it says, word for word, what this build's
// dictionary says.
//
//	go run ./cmd/leafen-korean-table
//
// After the dictionary module is updated, make the table again from it:
//
//	go run ./cmd/leafen-korean-table -write
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"leafen.org/leafen/internal/searchengine"
)

func main() {
	path := flag.String("table", "internal/searchengine/korean_made.table", "the table's file")
	write := flag.Bool("write", false, "make the table again from the dictionary")
	flag.Parse()
	if !*write {
		if err := searchengine.CheckKoreanMadeTable(); err != nil {
			log.Fatalf("%s: %v; make it again: go run ./cmd/leafen-korean-table -write", *path, err)
		}
		fmt.Printf("%s is the dictionary's\n", *path)
		return
	}
	table, err := searchengine.KoreanMadeTable()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*path, table, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %s, %d bytes; build again to embed it\n", *path, len(table))
}
