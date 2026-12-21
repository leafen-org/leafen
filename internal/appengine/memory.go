package appengine

// What the engines' children take of the server's memory. Each child is a
// process of its own holding its runtime, its modules' compiled code and an
// instance's memory: a small app's child holds 50–80 MB of its own. A server
// runs as many at once as its engines let it — some dozens with apps' rooms
// in play, a few gigabytes —, more than a small server has: one planned for
// 512 MiB ran out of memory as a whole, and was ended, with four rooms'
// loops in play. So the engines take a share of the memory the server plans
// for (internal/account Checks.Memory): as many children as they may on a
// server planned for ChildrenPlanned or more, the children then holding
// under half of it, and as many fewer as it plans for less.

// ChildrenPlanned is the memory planned for from which a server runs every
// child its engines may.
const ChildrenPlanned = 8 << 30

// Children is how many of most children a server that plans for planned
// bytes of memory runs at once: most from ChildrenPlanned up, as many fewer
// as it plans for less, never fewer than least. A plan not known (0) runs
// most.
func Children(planned int64, most, least int) int {
	if planned <= 0 || planned >= ChildrenPlanned || most <= least {
		return most
	}
	return max(least, int(int64(most)*planned/ChildrenPlanned))
}
