//go:build !unix

package main

import "math"

// freeGiB is the free room of the disk a folder is on, which this system's
// build doesn't read: make then stops only when it has made what it was
// asked for.
func freeGiB(string) (float64, error) {
	return math.Inf(1), nil
}
