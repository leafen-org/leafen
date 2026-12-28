package app

import (
	"cmp"
	"fmt"
	"strings"
)

// A CSV's date column reads its days of two numbers ("05/11/2026") in one
// order, chosen once for the whole column. Read cell by cell — month first,
// and day first only where a cell can't be month first, as Notion's import
// reads each — one column put "05/11/2026" in May and "15/11/2026" in
// November, and the dates came in wrong without a word. A column's order is
// the one its cells allow: a cell only one order makes a day of settles the
// column. When every such cell fits both orders, the column's own date
// format decides (day/month/year or month/day/year: the property a merge
// fills, the format chosen in the import window), else the order the
// importer's screen writes a day in (csvDayFirst and dayFirst, which the
// import window sends), else month first, as Notion reads them. A column
// whose cells hold both orders reads each such cell the one way it can and
// the rest by the same tie.
//
// A year of two digits may come first too ("21/11/02"): in a column whose
// format is year/month/day, such a day is read year first. A cell that is a
// day no other way ("99/12/31") is read so in any column, and settles one
// whose other such cells can all be read so.
//
// A column of both orders, and one only the screen or that month-first
// default decided, is named in the import's answer, and the window's preview
// says so before the import (web/src/lib/csvImportModel.ts csvColumnDayOrder
// reads by the same rule).

// workspaceImportCSVDayOrderNote is a date column the cells didn't settle:
// its days fit both orders, or (Mixed) some are written day first and others
// month first; DayFirst is how those that fit both were read.
type workspaceImportCSVDayOrderNote struct {
	Column   string `json:"column"`
	DayFirst bool   `json:"dayFirst,omitzero"`
	Mixed    bool   `json:"mixed,omitzero"`
}

// workspaceImportCSVDayOrder is the order a date column's days of two numbers
// read in: day first or month first, and before either year first, the year
// two digits. A cell the column's order makes no day of is read in the others.
type workspaceImportCSVDayOrder struct{ dayFirst, yearFirst bool }

// workspaceImportCSVColumnDayOrder is how a date column's days of two numbers
// read, and whether the cells left it unsettled (a note to give, or nil).
func workspaceImportCSVColumnDayOrder(column string, cells []string, format string, screenDayFirst bool) (workspaceImportCSVDayOrder, *workspaceImportCSVDayOrderNote) {
	days, yearOnly, otherwise := []workspaceImportCSVNumberDay{}, false, false
	for _, cell := range cells {
		for _, end := range strings.Split(cell, "→") {
			if day, ok := workspaceImportCSVNumbersOfDay(end); ok {
				days = append(days, day)
				yearOnly = yearOnly || day.yearFirst() != "" && day.monthFirst() == "" && day.dayFirst() == ""
				otherwise = otherwise || day.yearFirst() == ""
			}
		}
	}
	order := workspaceImportCSVDayOrder{dayFirst: screenDayFirst, yearFirst: format == "year_month_day" || yearOnly && !otherwise}
	dayOnly, monthOnly, both := false, false, false
	for _, day := range days {
		monthFirst, dayFirst := day.monthFirst() != "", day.dayFirst() != ""
		switch {
		case order.yearFirst && day.yearFirst() != "":
		case monthFirst && dayFirst:
			both = true
		case dayFirst:
			dayOnly = true
		case monthFirst:
			monthOnly = true
		}
	}
	if dayOnly != monthOnly {
		order.dayFirst = dayOnly
		return order, nil
	}
	switch format {
	case "day_month_year":
		order.dayFirst = true
	case "month_day_year":
		order.dayFirst = false
	}
	mixed := dayOnly && monthOnly
	if mixed || both && format != "day_month_year" && format != "month_day_year" {
		return order, &workspaceImportCSVDayOrderNote{Column: column, DayFirst: order.dayFirst, Mixed: mixed}
	}
	return order, nil
}

// workspaceImportCSVNumberDay is a day written as two numbers and a year, one
// separator between them ("05/11/2026", "5.11.26"), and what follows it: its
// three numbers, and the day they are in each order, "" for one the calendar
// hasn't, a two-digit year in full (fullYear).
type workspaceImportCSVNumberDay struct{ first, second, third, rest string }

func workspaceImportCSVNumbersOfDay(text string) (workspaceImportCSVNumberDay, bool) {
	match := workspaceImportCSVDayMonthPattern.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil || match[2] != match[4] {
		return workspaceImportCSVNumberDay{}, false
	}
	return workspaceImportCSVNumberDay{first: match[1], second: match[3], third: match[5], rest: match[6]}, true
}

func (day workspaceImportCSVNumberDay) on(year, month, date string) string {
	written, _ := workspaceImportCSVDateFromParts(fullYear(year), workspaceImportCSVInt(month), workspaceImportCSVInt(date))
	return written
}

func (day workspaceImportCSVNumberDay) monthFirst() string {
	return day.on(day.third, day.first, day.second)
}

func (day workspaceImportCSVNumberDay) dayFirst() string {
	return day.on(day.third, day.second, day.first)
}

// yearFirst is the day of a year of two digits before its month and day
// ("99/12/31"); a four-digit last number is itself the year.
func (day workspaceImportCSVNumberDay) yearFirst() string {
	if len(day.first) != 2 || len(day.third) != 2 {
		return ""
	}
	return day.on(day.first, day.second, day.third)
}

// in is the day in a column's order, else in the others in turn.
func (day workspaceImportCSVNumberDay) in(order workspaceImportCSVDayOrder) string {
	written := ""
	if order.yearFirst {
		written = day.yearFirst()
	}
	if order.dayFirst {
		written = cmp.Or(written, day.dayFirst())
	}
	return cmp.Or(written, day.monthFirst(), day.dayFirst(), day.yearFirst())
}

// workspaceImportCSVColumnCells are a column's cells, row by row.
func workspaceImportCSVColumnCells(rows [][]string, column int) []string {
	cells := make([]string, 0, len(rows))
	for _, row := range rows {
		if column < len(row) {
			cells = append(cells, row[column])
		}
	}
	return cells
}

// dayOrder is how a date column reads its days of two numbers, kept with the
// reading's notes when its cells left it unsettled.
func (reading *workspaceImportCSVReading) dayOrder(column string, cells []string, format string) workspaceImportCSVDayOrder {
	screen := reading != nil && reading.screenDayFirst
	order, note := workspaceImportCSVColumnDayOrder(column, cells, format, screen)
	if note != nil && reading != nil && reading.dayOrders != nil {
		*reading.dayOrders = append(*reading.dayOrders, *note)
	}
	return order
}

// workspaceImportDayOrderWarning says, in an import's answer, which date
// columns their cells didn't settle the order of, and how they were read.
func workspaceImportDayOrderWarning(notes []workspaceImportCSVDayOrderNote) string {
	if len(notes) == 0 {
		return ""
	}
	order := func(dayFirst bool) string {
		if dayFirst {
			return "day first"
		}
		return "month first"
	}
	said := make([]string, 0, len(notes))
	for _, note := range notes {
		if note.Mixed {
			said = append(said, fmt.Sprintf("%q holds dates written day first and others month first: each was read the one way it fits, and those that fit both %s.", note.Column, order(note.DayFirst)))
		} else {
			said = append(said, fmt.Sprintf("The dates in %q fit both day/month and month/day and were read %s.", note.Column, order(note.DayFirst)))
		}
	}
	return strings.Join(said, " ") + " A date property's format (day_month_year or month_day_year) reads such dates in its order."
}
