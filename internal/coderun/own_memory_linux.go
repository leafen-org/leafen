package coderun

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
)

// ownMemory is what a process holds of its own, in bytes — the memory it has
// but for files' it shares, its own program among them —, 0 where that can't
// be told.
func ownMemory(pid int) uint64 {
	read, err := os.ReadFile(fmt.Sprintf("/proc/%d/statm", pid))
	fields := bytes.Fields(read)
	if err != nil || len(fields) < 3 {
		return 0
	}
	resident, _ := strconv.ParseUint(string(fields[1]), 10, 64)
	shared, _ := strconv.ParseUint(string(fields[2]), 10, 64)
	if shared > resident {
		return 0
	}
	return (resident - shared) * uint64(os.Getpagesize())
}
