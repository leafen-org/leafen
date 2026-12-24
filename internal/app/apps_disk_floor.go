package app

import (
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The installed apps stop keeping what is new before people's uploads do. The
// floor people's stop at (data_disk_floor.go) is for the whole server: an app
// that went on until then — a room's document that grows, rows put in by a
// loop — would have taken the room of everyone's files first. So the apps'
// line stands above it by a share of the disk as the floor's headroom is one,
// and what they keep opens again only a little above the line, so that it
// doesn't open and shut around it.
const (
	appsDiskHeadroomMin   = uint64(64 << 20)
	appsDiskHeadroomMax   = uint64(10 << 30)
	appsDiskHeadroomShare = 20
)

// appsDiskLine is the free space under which apps keep nothing new.
func appsDiskLine(disk dataDiskReading) uint64 {
	return disk.floor + min(max(disk.total/appsDiskHeadroomShare, appsDiskHeadroomMin), appsDiskHeadroomMax)
}

// appsDisk is whether the apps are stopped, for the data folder's disk and for
// the one stored files are on.
type appsDisk struct {
	app core.App
	mu  sync.Mutex
	low map[*dataDiskWatch]bool
}

// lowNow says whether the apps keep nothing new on a disk. A disk that can't be read is room.
func (disk *appsDisk) lowNow(files bool) bool {
	watch := dataDisk
	if files {
		watch = diskOfStoredFiles(disk.app)
	}
	reading, known := watch.read(disk.app)
	disk.mu.Lock()
	defer disk.mu.Unlock()
	line := appsDiskLine(reading)
	switch {
	case !known:
		disk.low[watch] = false
	case reading.free < line:
		disk.low[watch] = true
	case reading.free >= line+line/10:
		disk.low[watch] = false
	}
	return disk.low[watch]
}
