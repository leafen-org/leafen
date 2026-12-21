package platform

import "leafen.org/leafen/internal/account"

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
	if engine := service.config.Engine; engine != nil {
		service.setUnattended(max(engine.Plan(planned)-1, 1))
	}
	if engine := service.config.LongEngine; engine != nil {
		engine.Plan(planned)
	}
	if engine := service.config.LoopEngine; engine != nil {
		service.rooms.SetLoops(engine.Plan(planned))
	}
}

// setUnattended sets how many runs no one waits for go at once; those under
// way keep their places.
func (service *Service) setUnattended(most int) {
	if places := service.unattended.Load(); places != nil && cap(*places) == most {
		return
	}
	places := make(chan struct{}, most)
	service.unattended.Store(&places)
}
