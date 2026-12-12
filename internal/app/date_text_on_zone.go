package app

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A time kept on a named time zone carries that zone's offset at its own wall
// time ("2026-07-15T10:00:00-04:00" on America/New_York), as the screen writes
// one (the web's writerClock.ts), so a reader of the moment alone reads it
// right. A time moved to another day takes that day's offset (a New York
// time moved from November to July reads back through the API at -04:00).
// A time on an offset the zone
// uses neither in winter nor in summer keeps it as a clock of its own, and a
// time with no offset stays a wall time read on the zone.
var zonedDateTimeText = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2})(?::\d{2}(?:\.\d+)?)?([Zz]|[+-]\d{2}:?\d{2})$`)

// dateTextOnZone is one end of a date kept on `zone` with the zone's offset
// at its wall time, or the end as it is.
func dateTextOnZone(text, zone string) string {
	match := zonedDateTimeText.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil || zone == "" || zone == "Local" {
		return text
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return text
	}
	wall, err := time.ParseInLocation("2006-01-02T15:04", match[1]+"T"+match[2], location)
	if err != nil {
		return text
	}
	written := 0
	if offset := strings.ReplaceAll(match[3], ":", ""); len(offset) == 5 {
		hours, _ := strconv.Atoi(offset[1:3])
		minutes, _ := strconv.Atoi(offset[3:5])
		if written = hours*3600 + minutes*60; offset[0] == '-' {
			written = -written
		}
	}
	_, at := wall.Zone()
	_, winter := time.Date(wall.Year(), time.January, 1, 12, 0, 0, 0, location).Zone()
	_, summer := time.Date(wall.Year(), time.July, 1, 12, 0, 0, 0, location).Zone()
	if written != at && written != winter && written != summer {
		return text
	}
	return wall.Format("2006-01-02T15:04:05-07:00")
}
