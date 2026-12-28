// Package servicemount puts the services beside the pages into the server a
// program runs: the messenger, Leafen Drive with its office editors, and the
// app platform's installed apps. The server alone (cmd/leafen), as the
// Docker image and Linux run it, and the desktop app (desktop/), its own
// server and its command line alike, mount the same services by calling
// Mount, so a server runs the same services whichever program runs it.
//
// It is the programs' part that wires each service into the documents'
// server (internal/app), as a program's entry would: no service depends on
// it, and it depends on the documents only for that wiring.
package servicemount

// Mount mounts every service, in the order the start screen lists them after
// the pages: the messenger, the drive and its office, then the platform's
// installed apps. Every build carries the messenger, the drive and the
// office, in early access, as the start screen says; only a build without
// apps (leafen_noapps) leaves the platform out. Each of them then has its
// own data file among the server's (internal/datafiles): opened as the
// server starts, made from empty on a new server or one that never ran it,
// and in every backup, restore, replica and upgrade. A program calls it
// once, before it makes its server.
//
// The server's administrators turn the messenger, the drive and the office
// off (internal/app's service_switches.go), which each start of the server
// reads: a service that is off stays mounted here, its file kept in every
// backup, but the server answers as one without it and never opens its file,
// so nothing of it runs.
func Mount() {
	mountPagesPeople()
	mountMessenger()
	mountDrive()
	mountPlatform()
}
