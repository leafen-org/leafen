package huddle

// Theme is the picture everyone in a huddle sees behind its people ("" the
// plain one), as one of them chose it; it lasts as the huddle does.
func (relay *Relay) Theme(huddle string) string {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	if in := relay.rooms[huddle]; in != nil {
		return in.theme
	}
	return ""
}

// SetTheme has everyone in a huddle see a theme; false when the huddle has
// no one in it here.
func (relay *Relay) SetTheme(huddle, theme string) bool {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	in := relay.rooms[huddle]
	if in == nil {
		return false
	}
	in.theme = theme
	return true
}
