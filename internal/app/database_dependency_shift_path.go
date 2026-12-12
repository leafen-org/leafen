package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// "Only when dates overlap" moves tasks along their links in the direction
// it moves them: the edited task looks
// both ways — its successors it now overlaps go later and its predecessors
// it now overlaps go earlier, an overlap it already had included — while a
// task pushed later goes on only to its own successors and one pulled
// earlier only to its own predecessors, so a predecessor that already
// overlapped a pushed task stays where it was. When those moves come back
// around a cycle of links — a task on the way, or the edited one, would have
// to move again — no task moves at all, and the edited one alone takes its
// new dates (a cycle further on that the moves never reach into moves
// nothing and stops none, and a task in a cycle moves when the moves reach
// it and stop there).
// Spacing kept moves every linked task once, both ways from each, around a
// cycle too (a two-task cycle moves its other task, and a moved task's
// other predecessor moves with it). Tasks
// two ways of the moves meet at (one a successor of two moved tasks) still
// move once, as the first way reaches them.

// databaseDependencyShiftPath keeps where each task the moves reached is
// now and the task each was moved from, to tell a cycle from two ways
// meeting.
type databaseDependencyShiftPath struct {
	spans map[string]databaseTaskSpan
	from  map[string]string
}

func newDatabaseDependencyShiftPath() databaseDependencyShiftPath {
	return databaseDependencyShiftPath{spans: map[string]databaseTaskSpan{}, from: map[string]string{}}
}

// place notes a task's dates as the change leaves them, moved from `from`
// ("" for a task the change edits).
func (path databaseDependencyShiftPath) place(id, from string, span databaseTaskSpan) {
	path.spans[id] = span
	if from != "" {
		path.from[id] = from
	}
}

// returns tells whether a task already placed, reached again from
// `current` as its predecessor or successor, is one the moves came from —
// `current` itself or a task it was moved from, back to the edited one —
// and would have to move again: a cycle.
func (path databaseDependencyShiftPath) returns(
	settings databaseDependencyShiftSettings, current databaseDependencyDateChange, id string, predecessor bool,
) bool {
	span, placed := path.spans[id]
	if !placed || settings.ShiftMode != "overlap" {
		return false
	}
	behind := false
	for step, seen := current.ID, map[string]bool{}; step != "" && !seen[step]; step = path.from[step] {
		seen[step] = true
		if step == id {
			behind = true
			break
		}
	}
	if !behind {
		return false
	}
	if predecessor {
		_, shifted := shiftDatabasePredecessorSpan(settings, current.before, current.after, span)
		return shifted
	}
	_, shifted := shiftDatabaseTaskSpan(settings, current.before, current.after, span)
	return shifted
}

// onward is a moved task's change, read on only the way it was moved when
// tasks move only where dates overlap: a predecessor pulled earlier toward
// its own predecessors, a successor pushed later toward its own successors.
func (change databaseDependencyDateChange) onward(settings databaseDependencyShiftSettings, pulled bool) databaseDependencyDateChange {
	if settings.ShiftMode != "overlap" {
		return change
	}
	if pulled {
		change.EndChanged = false
	} else {
		change.StartChanged = false
	}
	return change
}

// followDatabaseDependencyShifts moves the tasks the queue's changes reach
// along their links, a window of them at a time, or tells of a cycle the
// moves came back around, when none of them is made.
func followDatabaseDependencyShifts(
	app core.App,
	owner, pageID, dataSourceID, dataKey string,
	settings databaseDependencyShiftSettings,
	queue []databaseDependencyDateChange,
	edited, visited map[string]bool,
	path databaseDependencyShiftPath,
	admit func(graphOperation) (bool, error),
	change func(id string, before, after databaseTaskSpan) databaseDependencyDateChange,
) ([]graphOperation, bool, error) {
	derived := []graphOperation{}
	for len(queue) > 0 {
		count := min(len(queue), databaseDependencyDateReadWindow)
		frontier := queue[:count]
		queue = queue[count:]
		cursor := databaseDependencyDateRow{Sequence: -1}
		for {
			neighbors, err := loadDatabaseDependencyDateNeighbors(app, owner, pageID, dataSourceID, dataKey, settings, frontier, cursor)
			if err != nil {
				return nil, false, err
			}
			for _, neighbor := range neighbors {
				current := frontier[neighbor.Sequence]
				if edited[neighbor.ID] || visited[neighbor.ID] {
					if path.returns(settings, current, neighbor.ID, neighbor.Predecessor) {
						return nil, true, nil
					}
					continue
				}
				if neighbor.Position == "" {
					continue
				}
				value := func(propertyID string) (any, bool) { return neighbor.value(settings, propertyID) }
				relatedDates, dated := databaseTaskSpanFromValues(settings, value)
				if !dated {
					continue
				}
				var moved databaseTaskSpan
				var shifted bool
				if neighbor.Predecessor {
					moved, shifted = shiftDatabasePredecessorSpan(settings, current.before, current.after, relatedDates)
				} else {
					moved, shifted = shiftDatabaseTaskSpan(settings, current.before, current.after, relatedDates)
				}
				if !shifted {
					continue
				}
				visited[neighbor.ID] = true
				operation, err := databaseDependencyShiftOperation(settings, dataSourceID, neighbor, moved)
				if err != nil {
					return nil, false, err
				}
				if allowed, err := admit(operation); err != nil {
					return nil, false, err
				} else if !allowed {
					continue
				}
				derived = append(derived, operation)
				path.place(neighbor.ID, current.ID, moved)
				queue = append(queue, change(neighbor.ID, relatedDates, moved).onward(settings, neighbor.Predecessor))
			}
			if len(neighbors) < databaseDependencyDateReadWindow {
				break
			}
			cursor = neighbors[len(neighbors)-1]
		}
		clear(frontier)
	}
	return derived, false, nil
}
