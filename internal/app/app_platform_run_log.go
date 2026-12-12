//go:build !leafen_noapps

package app

import (
	"strings"
	"unicode/utf8"
)

// A run's log (leafen_log): the lines its worker writes, kept with the run
// up to appRunMaxLogBytes, a safety limit on what one run stores. A log that
// reaches it is cut there plainly: the line that crosses it keeps what fits,
// ended at a whole character, the lines after aren't kept, and the run says
// its log was cut (log_cut), so the app's jobs window and `leafen app dev`
// never show the part as the whole — a failed run's cause is often its last
// line.

type appRunLog struct {
	text strings.Builder
	cut  bool
}

// write keeps a line of the run's log, or what of it fits.
func (log *appRunLog) write(line []byte) {
	if log.cut {
		return
	}
	room := appRunMaxLogBytes - log.text.Len()
	if len(line)+1 <= room {
		log.text.Write(line)
		log.text.WriteByte('\n')
		return
	}
	log.cut = true
	// Ended before the character the limit falls in, not inside it.
	end := max(room-1, 0)
	for end > 0 && !utf8.RuneStart(line[end]) {
		end--
	}
	if end > 0 {
		log.text.Write(line[:end])
		log.text.WriteByte('\n')
	}
}

func (log *appRunLog) String() string { return log.text.String() }
