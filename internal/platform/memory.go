package platform

import "leafen.org/leafen/internal/account"

// How much memory a run of an app's worker may hold: what its manifest asks
// for (memoryMb), up to maxRunMB, or runMB without it — and no more than the
// server has for one (runMemory): a sixteenth of what it plans for, runMB at
// least, so that with every child at its most the apps hold about a third of
// the plan. The administrator reads what this server gives before they
// install the app. A room's loop goes by how many of them there are (plan).
const (
	runMB    = 64
	maxRunMB = 256
	// runShare is the share of the plan one run may hold.
	runShare = 16
	// loopsShare is the share of the plan every loop together may hold.
	loopsShare = 4
	// roomsShare is the share of the plan the documents of the kept rooms open
	// at once may hold together, and docWeighs how many times its stored size
	// one takes while it is open: 9.5 MB of shapes took 215 MB.
	roomsShare = 4
	docWeighs  = 24
)

// memoryMost is the most a run may hold on a server that plans for planned
// bytes, a share of it; a plan not known (0) gives maxRunMB.
func memoryMost(planned int64, share int) int {
	if planned <= 0 {
		return maxRunMB
	}
	return min(max(int(planned/int64(share)>>20), runMB), maxRunMB)
}

// memoryMB is what a run of the app's asks to hold.
func (manifest Manifest) memoryMB() int {
	if manifest.MemoryMB == 0 {
		return runMB
	}
	return manifest.MemoryMB
}

// runMemory is what a run of the app's may hold on this server, or a room's
// loop of it.
func (service *Service) runMemory(manifest Manifest, loop bool) int {
	most := service.memoryRuns.Load()
	if loop {
		most = service.memoryLoops.Load()
	}
	return min(manifest.memoryMB(), int(most))
}

// plan sizes what the platform runs at once to the memory the server plans
// for (account.Checks.Memory; appengine.Children): each engine's children;
// with the loops' children the rooms that keep a loop at once, one each; and
// with the calls' the runs no one waits for at a screen, one fewer, so the
// last is people's. A server with the memory for them keeps them all.
func (service *Service) plan(checks account.Checks) {
	if checks.Memory == nil {
		return
	}
	planned := checks.Memory()
	service.kept.openMost.Store(max(planned/roomsShare/docWeighs, keptDocBytes))
	service.memoryRuns.Store(int64(memoryMost(planned, runShare)))
	if engine := service.config.Engine; engine != nil {
		service.line.size(max(engine.Plan(planned)-1, 1))
	}
	if engine := service.config.LongEngine; engine != nil {
		engine.Plan(planned)
	}
	if engine := service.config.LoopEngine; engine != nil {
		loops := engine.Plan(planned)
		service.rooms.SetLoops(loops)
		service.memoryLoops.Store(int64(memoryMost(planned, loopsShare*loops)))
	}
}
