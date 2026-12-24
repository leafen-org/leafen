package platform

import (
	"time"

	"leafen.org/leafen/internal/tryapps"
)

// appNow is the time the apps go by, and whatever the platform keeps of what
// they do: when something is due, what a day's number counts, how long a link
// holds. It is the wall's, but on a server started to try apps (internal/tryapps),
// where it may be put ahead. time.Now is for what is measured or waited for as
// it passes, and for what the world outside goes by: another service's token, a
// catalog's age.
func appNow() time.Time { return tryapps.Now() }

// appTime is a moment the server knows by the wall's clock, as the apps' said it.
func appTime(wall time.Time) time.Time {
	if here := tryapps.Here(); here != nil && !wall.IsZero() {
		return here.At(wall)
	}
	return wall
}

// wallTime is a moment as the apps' clock said it, by the wall's, which the
// rest of the server goes by: the drive, for one.
func wallTime(said time.Time) time.Time {
	if here := tryapps.Here(); here != nil && !said.IsZero() {
		return here.Wall(said)
	}
	return said
}
