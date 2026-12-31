package app

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"

	"leafen.org/leafen/internal/bringin"
)

// A Leafen file's descriptor (leafen/archive.json) is read here, for the
// archive's preparation and its staging alike. All of it but the scope's top
// page ids fits the reader window a browser reads it in
// (workspaceExportReaderWindowBytes), a bundle's 200 losses at their longest
// included. The top page ids are read one at a time, however many there are:
// a whole workspace's file listed every top page there until its export
// stopped writing them (2,000 top pages took 80 KB, past the 64 KB this read
// once allowed, and such a file could not come back). Only the first two are
// kept — a page's file names its one page, and a whole workspace's import
// reads none of them.

var errWorkspaceImportArchiveDescriptorWindow = errors.New("the descriptor is larger than its reader window")

// Said twice, one reader takes the one and another the other (bringin.ReadJSON).
var errWorkspaceImportArchiveDescriptorTwice = errors.New("the descriptor says something of itself twice")

func readWorkspaceImportArchiveDescriptor(entries map[string]*zip.File) (workspaceExportArchiveDescriptor, error) {
	refused := workspaceImportInvalid(workspaceExportDescriptorPath +
		" isn't a descriptor this Leafen reads: its format, version, streams (records, bytes and SHA-256 of each entry) or counts")
	entry := entries[workspaceExportDescriptorPath]
	if entry == nil {
		return workspaceExportArchiveDescriptor{}, refused
	}
	reader, err := entry.Open()
	if err != nil {
		return workspaceExportArchiveDescriptor{}, refused
	}
	defer reader.Close()
	descriptor, err := decodeWorkspaceImportArchiveDescriptor(reader)
	if err == nil && descriptor.Format == workspaceExportArchiveFormat && descriptor.FormatVersion > workspaceExportArchiveFormatVersion {
		return workspaceExportArchiveDescriptor{}, workspaceImportArchiveNewer(descriptor.FormatVersion)
	}
	if err != nil || !validWorkspaceImportArchiveDescriptor(descriptor, entries) {
		return workspaceExportArchiveDescriptor{}, refused
	}
	return descriptor, nil
}

// workspaceImportArchiveDescriptorWindow hands the descriptor's decoder its
// bytes, never more than a reader window beyond those it took up in the top
// page ids, so the rest is held whole and the ids are not.
type workspaceImportArchiveDescriptorWindow struct {
	reader  io.Reader
	read    int64
	allowed int64
}

func (w *workspaceImportArchiveDescriptorWindow) Read(p []byte) (int, error) {
	room := w.allowed - w.read
	if room <= 0 {
		// One that ends just at its window still ends.
		var probe [1]byte
		if n, err := w.reader.Read(probe[:]); n == 0 && errors.Is(err, io.EOF) {
			return 0, io.EOF
		}
		return 0, errWorkspaceImportArchiveDescriptorWindow
	}
	if int64(len(p)) > room {
		p = p[:room]
	}
	n, err := w.reader.Read(p)
	w.read += int64(n)
	return n, err
}

// decodeWorkspaceImportArchiveDescriptor reads the descriptor to its end — the
// entry's own reader checks its length and CRC there — as bringin.ReadJSON
// would, but for the scope's top page ids.
func decodeWorkspaceImportArchiveDescriptor(reader io.Reader) (workspaceExportArchiveDescriptor, error) {
	window := &workspaceImportArchiveDescriptorWindow{reader: reader, allowed: workspaceExportReaderWindowBytes}
	decoder := json.NewDecoder(window)
	if err := expectWorkspaceImportArchiveDelim(decoder, '{'); err != nil {
		return workspaceExportArchiveDescriptor{}, err
	}
	rest := map[string]json.RawMessage{}
	scope, scoped := workspaceExportArchiveScope{}, false
	for decoder.More() {
		key, err := workspaceImportArchiveDescriptorKey(decoder)
		if err != nil {
			return workspaceExportArchiveDescriptor{}, err
		}
		if _, twice := rest[key]; twice || key == "scope" && scoped {
			return workspaceExportArchiveDescriptor{}, errWorkspaceImportArchiveDescriptorTwice
		}
		if key == "scope" {
			if scope, err = decodeWorkspaceImportArchiveScope(decoder, window); err != nil {
				return workspaceExportArchiveDescriptor{}, err
			}
			scoped = true
			continue
		}
		value := json.RawMessage{}
		if err := decoder.Decode(&value); err != nil {
			return workspaceExportArchiveDescriptor{}, err
		}
		rest[key] = value
	}
	if err := expectWorkspaceImportArchiveDelim(decoder, '}'); err != nil {
		return workspaceExportArchiveDescriptor{}, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return workspaceExportArchiveDescriptor{}, errors.New("the descriptor goes on after its object")
	}
	encoded, err := json.Marshal(rest)
	if err != nil {
		return workspaceExportArchiveDescriptor{}, err
	}
	descriptor := workspaceExportArchiveDescriptor{}
	if err := bringin.ReadJSON(encoded, &descriptor); err != nil {
		return workspaceExportArchiveDescriptor{}, err
	}
	if scoped {
		descriptor.Scope = scope
	}
	return descriptor, nil
}

func decodeWorkspaceImportArchiveScope(
	decoder *json.Decoder, window *workspaceImportArchiveDescriptorWindow,
) (workspaceExportArchiveScope, error) {
	scope, said := workspaceExportArchiveScope{}, map[string]bool{}
	if err := expectWorkspaceImportArchiveDelim(decoder, '{'); err != nil {
		return scope, err
	}
	for decoder.More() {
		key, err := workspaceImportArchiveDescriptorKey(decoder)
		if err != nil {
			return scope, err
		}
		if said[key] {
			return scope, errWorkspaceImportArchiveDescriptorTwice
		}
		said[key] = true
		switch key {
		case "kind":
			err = decoder.Decode(&scope.Kind)
		case "rootIds":
			scope.RootIDs, err = decodeWorkspaceImportArchiveRootIDs(decoder, window)
		default:
			err = decoder.Decode(&json.RawMessage{})
		}
		if err != nil {
			return scope, err
		}
	}
	return scope, expectWorkspaceImportArchiveDelim(decoder, '}')
}

// decodeWorkspaceImportArchiveRootIDs reads the top page ids one by one,
// widening the window by the bytes each took, and keeps the first two.
func decodeWorkspaceImportArchiveRootIDs(
	decoder *json.Decoder, window *workspaceImportArchiveDescriptorWindow,
) ([]string, error) {
	token, err := decoder.Token()
	if err != nil || token == nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '[' {
		return nil, errors.New("the scope's rootIds aren't a list")
	}
	ids := []string{}
	taken := decoder.InputOffset()
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		id, ok := token.(string)
		if !ok {
			return nil, errors.New("a scope's root id isn't a string")
		}
		if len(ids) < 2 {
			ids = append(ids, id)
		}
		window.allowed += decoder.InputOffset() - taken
		taken = decoder.InputOffset()
	}
	return ids, expectWorkspaceImportArchiveDelim(decoder, ']')
}

func workspaceImportArchiveDescriptorKey(decoder *json.Decoder) (string, error) {
	token, err := decoder.Token()
	if err != nil {
		return "", err
	}
	key, ok := token.(string)
	if !ok {
		return "", errors.New("the descriptor's key isn't a string")
	}
	return key, nil
}

func expectWorkspaceImportArchiveDelim(decoder *json.Decoder, want json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if delim, ok := token.(json.Delim); !ok || delim != want {
		return errors.New("the descriptor isn't shaped as one")
	}
	return nil
}
