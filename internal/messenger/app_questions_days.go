package messenger

import (
	"fmt"
	"strconv"

	"leafen.org/leafen/internal/meant"
)

// addDays is add for a line that says so many days: the Korean one holds the
// number (%d), the English one the number with its word (%s), "1 day".
func (asked *question) addDays(ko, en string, days int) {
	said := fmt.Sprintf("%d days", days)
	if days == 1 {
		said = "1 day"
	}
	asked.add(ko, en, map[bool]any{true: days, false: said}[asked.ko])
}

// history says what a conversation's messages are to be kept for.
func (asked *question) history() error {
	switch days := arg(asked.call, "duration_days"); {
	case arg(asked.call, "use_default") == "true":
		asked.tell(meant.MessengerKeepsAsWorkspace)
	case days == "0":
		asked.tell(meant.MessengerKeepsAll)
	default:
		if count, err := strconv.Atoi(days); err == nil {
			asked.tell(meant.MessengerDeletedAfter(count))
		} else {
			asked.add("%s일 후 메시지 삭제", "Messages deleted after %s days", short(days, 8))
		}
	}
	return asked.channel()
}
