package account

// Caller is whom a request with no person counts as where a limit counts
// its callers: Own, where it comes from — an address, or behind one that
// hides who is behind it (a container's port mapping, a proxy that gives
// every visitor one address), the browser there —, and Place, where all of
// one place's callers count together too, at PlaceTimes times the limit:
// behind a hidden address, that address; past a hop that hands on whatever
// headers anyone wrote, that hop, as the address named there may be made up
// anew for each request. Place is "" for a caller counted alone. Hidden says
// Own is a browser behind such an address, told from the others there by its
// name and language alone: people with the same phone count as one, so what a
// caller holds for long is counted by the place's number instead.
type Caller struct {
	Own, Place string
	PlaceTimes int
	Hidden     bool
}

// Counts are the counts what a caller holds for long is in, by their names,
// each with how many times one caller's number it has: their own, but where
// others may count as them, and their place's.
func (caller Caller) Counts() map[string]int {
	counts := map[string]int{}
	if caller.Own != "" && !caller.Hidden {
		counts["own "+caller.Own] = 1
	}
	if caller.Place != "" {
		counts["place "+caller.Place] = max(caller.PlaceTimes, 1)
	}
	return counts
}
