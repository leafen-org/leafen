package datafiles

import "path/filepath"

// ScratchFolder is the data folder's folder for what the server and its
// services keep only for a while — a request's body kept for its run, a file
// on its way, a cache made again when asked for. No backup, snapshot or
// replica carries it, a reset and a restore leave it where it is, and a
// start clears what has lain in it a day. A service keeps such files in a
// folder of its own there (Scratch), never beside the data under a name of
// its own, which every backup would carry.
const ScratchFolder = ".leafen_temp"

// Scratch is a service's own folder, by its name, in the data folder's
// scratch folder.
func Scratch(dataDir, name string) string {
	return filepath.Join(dataDir, ScratchFolder, name)
}
