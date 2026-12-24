package appengine

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
)

// A module that calls a host function its caller doesn't have doesn't load.
// One written for a later Leafen may, and go on without what it is refused, so
// a caller that answers for those too (Call.Unknown) has the child give the
// module each of the platform's functions it imports, known or not.

const (
	// hostModule is what a module imports host functions from, and
	// hostNames what the platform's names start with.
	hostModule = "extism:host/user"
	hostNames  = "leafen_"
	// maxImports bounds the names read of a module.
	maxImports = 200
)

// importedHosts are the platform's functions a module imports, by its import
// section; none for bytes that don't read, which the compiler then refuses.
func importedHosts(wasm []byte) []string {
	names := []string{}
	reader := bytes.NewReader(wasm)
	header := make([]byte, 8)
	if _, err := reader.Read(header); err != nil || !bytes.HasPrefix(header, []byte("\x00asm")) {
		return names
	}
	number := func() uint64 {
		value, err := binary.ReadUvarint(reader)
		if err != nil {
			return 0
		}
		return value
	}
	text := func() string {
		size := number()
		if size > uint64(reader.Len()) {
			return ""
		}
		read := make([]byte, size)
		_, _ = reader.Read(read)
		return string(read)
	}
	for reader.Len() > 0 {
		kind, err := reader.ReadByte()
		size := number()
		if err != nil || size > uint64(reader.Len()) {
			return names
		}
		if kind != 2 {
			_, _ = reader.Seek(int64(size), 1)
			continue
		}
		// The import section, which comes once: a module, a name and what is imported.
		for count := number(); count > 0 && reader.Len() > 0; count-- {
			module, name := text(), text()
			imported, err := reader.ReadByte()
			if err != nil || imported != 0 {
				// A table, a memory or a global, which no worker imports: what
				// follows it isn't read.
				return names
			}
			number()
			if module == hostModule && strings.HasPrefix(name, hostNames) && !slices.Contains(names, name) && len(names) < maxImports {
				names = append(names, name)
			}
		}
		return names
	}
	return names
}
