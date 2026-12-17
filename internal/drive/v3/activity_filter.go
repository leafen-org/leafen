package v3

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The filter of an activity query, as the Drive Activity API writes one.

// actionCases are the Activity API's action kinds, as the drive records
// them: "" for one the drive never does, which finds nothing.
var actionCases = map[string]string{"CREATE": "create", "EDIT": "edit", "MOVE": "move", "RENAME": "rename",
	"DELETE": "delete", "RESTORE": "restore", "PERMISSION_CHANGE": "permissionChange", "COMMENT": "comment",
	"LEAFEN_LOCK": "leafenLock", "LEAFEN_APPROVAL": "leafenApproval",
	"DLP_CHANGE": "", "REFERENCE": "", "SETTINGS_CHANGE": "settingsChange", "APPLIED_LABEL_CHANGE": ""}

// activityFilter is a query's filter: between two times, and only some
// kinds of action, or all but some.
type activityFilter struct {
	from, until string // at or after from, before until; "" for no bound
	only, not   map[string]bool
}

// filterTerm is one term of a filter, read from its start: a time compared,
// or kinds of action, one or several in parentheses, a hyphen leaving them
// out. Terms are joined by AND or nothing.
var filterTerm = regexp.MustCompile(`^(?:AND\b)?\s*(?:time\s*(>=|<=|>|<|=)\s*(?:"([^"]*)"|([^\s"]+))|(-?)detail\.action_detail_case\s*:\s*(?:\(([A-Z_\s]*)\)|([A-Z_]+)))(?:\s+|$)`)

var errFilter = errors.New("invalid filter")

// parseActivityFilter reads a filter. Times are milliseconds since 1970 or
// RFC 3339 in any zone, each the same moment however it is written.
func parseActivityFilter(text string) (activityFilter, error) {
	var filter activityFilter
	for rest := strings.TrimSpace(text); rest != ""; {
		term := filterTerm.FindStringSubmatch(rest)
		if term == nil {
			return filter, errFilter
		}
		rest = strings.TrimSpace(rest[len(term[0]):])
		if term[1] != "" {
			at, err := filterTime(term[2] + term[3])
			if err != nil {
				return filter, err
			}
			filter.bound(term[1], at)
			continue
		}
		kinds := map[string]bool{}
		for _, kind := range strings.Fields(term[5] + term[6]) {
			action, known := actionCases[kind]
			if !known {
				return filter, errFilter
			}
			kinds[action] = true
		}
		if len(kinds) == 0 {
			return filter, errFilter
		}
		if term[4] == "-" {
			if filter.not == nil {
				filter.not = map[string]bool{}
			}
			for action := range kinds {
				filter.not[action] = true
			}
			continue
		}
		if filter.only != nil {
			for action := range filter.only {
				if !kinds[action] {
					delete(filter.only, action)
				}
			}
			continue
		}
		filter.only = kinds
	}
	return filter, nil
}

func filterTime(text string) (time.Time, error) {
	if millis, err := strconv.ParseInt(text, 10, 64); err == nil {
		return time.UnixMilli(millis), nil
	}
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return at, errFilter
	}
	return at, nil
}

// bound narrows the filter's times by one comparison. Actions' times are
// kept to the millisecond: at or after a moment is from the millisecond it
// falls in or the next, and after it from the one after.
func (filter *activityFilter) bound(sign string, at time.Time) {
	after := at.Truncate(time.Millisecond).Add(time.Millisecond)
	atOrAfter := after
	if at.Truncate(time.Millisecond).Equal(at) {
		atOrAfter = at
	}
	from, until := time.Time{}, time.Time{}
	switch sign {
	case ">=":
		from = atOrAfter
	case ">":
		from = after
	case "<":
		until = atOrAfter
	case "<=":
		until = after
	default:
		from, until = atOrAfter, after
	}
	if text := from.UTC().Format(timeLayout); !from.IsZero() && text > filter.from {
		filter.from = text
	}
	if text := until.UTC().Format(timeLayout); !until.IsZero() && (filter.until == "" || text < filter.until) {
		filter.until = text
	}
}

// nothing says whether the filter takes only actions the drive never does.
func (filter *activityFilter) nothing() bool {
	return filter.only != nil && len(filter.only) == 0 || len(filter.only) == 1 && filter.only[""]
}

func (filter *activityFilter) takes(action string) bool {
	return (filter.only == nil || filter.only[action]) && !filter.not[action]
}
