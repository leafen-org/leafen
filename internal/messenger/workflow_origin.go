package messenger

import "strings"

// origin is the server's address as links in what a workflow writes carry
// it, "" while none is known.
func (w *web) origin() string {
	w.service.mu.RLock()
	server := w.service.notices.server
	w.service.mu.RUnlock()
	if server != nil {
		if origin := server.LinkOrigin(); origin != "" {
			return strings.TrimRight(origin, "/")
		}
	}
	if origin, ok := w.seenOrigin.Load().(string); ok {
		return origin
	}
	return ""
}
