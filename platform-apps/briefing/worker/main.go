//go:build wasip1

// Daily Briefing: what is on a person's plate today — their open tasks
// overdue, due today and in the week ahead, and their unread mentions —
// gathered as the person from every workspace of theirs they let the app
// read. Its page, its panel, its block and, each morning at the hour the
// person chose, a notice say how much there is.
package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// task is one of the person's open tasks; PageID is the task's own page, the
// one pressing it opens.
type task struct {
	PageID    string `json:"pageId"`
	Title     string `json:"title"`
	Database  string `json:"database"`
	Due       string `json:"due"`
	Status    string `json:"status"`
	Workspace string `json:"workspace"`
}

type mention struct {
	PageID    string `json:"pageId"`
	Title     string `json:"title"`
	Preview   string `json:"preview"`
	At        string `json:"at"`
	Workspace string `json:"workspace"`
}

type briefing struct {
	Date     string    `json:"date"`
	Overdue  []task    `json:"overdue"`
	Today    []task    `json:"today"`
	Soon     []task    `json:"soon"`
	Undated  int       `json:"undated"`
	Mentions []mention `json:"mentions"`
	Unread   int       `json:"unread"`
	// Counts are how many tasks are overdue, due today and soon, as the
	// server counts them: the lists hold a window of each.
	Counts map[string]int `json:"counts"`
	// Missing counts the workspaces that didn't answer; Allowed is false
	// where the person hasn't let the app read their pages, and Workspaces
	// counts those it may read.
	Missing    int  `json:"missing"`
	Allowed    bool `json:"allowed"`
	Workspaces int  `json:"workspaces"`
}

// settings are when a person wants the morning's notice, and the language
// its words are in: the one they last opened the app in.
type settings struct {
	Enabled  bool   `json:"enabled"`
	Hour     int    `json:"hour"`
	Weekdays bool   `json:"weekdays"`
	Language string `json:"language"`
}

const (
	pagesAPI = "/api/leafen/v1"
	// most is how many tasks of a kind a screen is given; it counts them all.
	most = 200
)

func readSettings(person string) settings {
	chosen := settings{Enabled: true, Hour: 8, Weekdays: true}
	kept, err := rows(`SELECT enabled, hour, weekdays, language FROM settings WHERE person = ?`, person)
	if err != nil || len(kept) != 1 || len(kept[0]) != 4 {
		return chosen
	}
	enabled, weekdays := 1, 1
	_ = json.Unmarshal(kept[0][0], &enabled)
	_ = json.Unmarshal(kept[0][1], &chosen.Hour)
	_ = json.Unmarshal(kept[0][2], &weekdays)
	_ = json.Unmarshal(kept[0][3], &chosen.Language)
	chosen.Enabled, chosen.Weekdays = enabled != 0, weekdays != 0
	return chosen
}

func keepSettings(person string, chosen settings) error {
	flag := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	return exec(`INSERT INTO settings (person, enabled, hour, weekdays, language) VALUES (?, ?, ?, ?, ?) ON CONFLICT (person) DO UPDATE
		SET enabled = excluded.enabled, hour = excluded.hour, weekdays = excluded.weekdays, language = excluded.language`,
		person, flag(chosen.Enabled), chosen.Hour, flag(chosen.Weekdays), chosen.Language)
}

// gather reads the person's tasks and mentions in all of their workspaces
// the app reaches, on their own calendar day, in two requests however many
// workspaces there are: the server counts them — the tasks by when they are
// due, the unread mentions — and gives each kind's earliest first, so a
// person with thousands reads as fast as one with a few.
func gather(from told) briefing {
	now, err := time.Parse(time.RFC3339, from.Now)
	if err != nil {
		now = time.Now().UTC()
	}
	today, weekAhead := now.Format("2006-01-02"), now.AddDate(0, 0, 7).Format("2006-01-02")
	out := briefing{Date: today, Overdue: []task{}, Today: []task{}, Soon: []task{}, Mentions: []mention{}, Allowed: from.Allowed["pages"] != "",
		Workspaces: len(from.Workspaces), Counts: map[string]int{"overdue": 0, "today": 0, "soon": 0}}
	if len(from.Workspaces) == 0 {
		return out
	}
	// Every task assigned to the person, as the app says it reads, not only those of the task
	// databases My tasks shows them, which the read gives unless asked for all.
	tasks := url.Values{"counts": {"due"}, "today": {today}, "soonUntil": {weekAhead}, "due": {"overdue,today,soon"}, "limit": {strconv.Itoa(most)},
		"scope": {"all"}}
	if readTasks(pagesAPI+"/my-tasks?"+tasks.Encode(), &out) {
		out.Missing = len(from.Workspaces)
	}
	if readMentions(pagesAPI+"/notifications?state=unread&kind=mention&limit=10", &out) && out.Missing == 0 {
		out.Missing = len(from.Workspaces)
	}
	sort.SliceStable(out.Mentions, func(i, j int) bool { return out.Mentions[i].At > out.Mentions[j].At })
	return out
}

// workspaceNames are the workspaces an answer names, by id.
type workspaceNames []struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (named workspaceNames) of(id string) string {
	for _, each := range named {
		if each.ID == id {
			return each.Name
		}
	}
	return ""
}

// readTasks adds the person's due tasks and their counts to a briefing,
// each kind earliest first; true where it didn't answer. A workspace the
// server couldn't read for it is said not read.
func readTasks(path string, out *briefing) bool {
	answer, err := get(path)
	if err != nil || answer.Status >= 300 {
		return true
	}
	window := struct {
		// A task's own page is its row (rowId); pageId is its database's page.
		Tasks []struct {
			RowID     string `json:"rowId"`
			Database  string `json:"databaseTitle"`
			Title     string `json:"title"`
			Status    string `json:"statusName"`
			DueStart  string `json:"dueStart"`
			DueKind   string `json:"dueKind"`
			Workspace string `json:"workspaceId"`
		} `json:"tasks"`
		DueCounts struct {
			Overdue int `json:"overdue"`
			Today   int `json:"today"`
			Soon    int `json:"soon"`
			Undated int `json:"undated"`
		} `json:"dueCounts"`
		Workspaces workspaceNames `json:"workspaces"`
		Unreached  []string       `json:"unreached"`
	}{}
	if json.Unmarshal(answer.Body, &window) != nil {
		return true
	}
	out.Counts["overdue"], out.Counts["today"], out.Counts["soon"] = window.DueCounts.Overdue, window.DueCounts.Today, window.DueCounts.Soon
	out.Undated, out.Missing = window.DueCounts.Undated, len(window.Unreached)
	for _, item := range window.Tasks {
		entry := task{PageID: item.RowID, Title: item.Title, Database: item.Database, Due: item.DueStart, Status: item.Status,
			Workspace: window.Workspaces.of(item.Workspace)}
		switch item.DueKind {
		case "overdue":
			out.Overdue = append(out.Overdue, entry)
		case "today":
			out.Today = append(out.Today, entry)
		case "soon":
			out.Soon = append(out.Soon, entry)
		}
	}
	return false
}

// readMentions adds the person's newest unread mentions and how many there
// are to a briefing; true where it didn't answer.
func readMentions(path string, out *briefing) bool {
	answer, err := get(path)
	if err != nil || answer.Status >= 300 {
		return true
	}
	window := struct {
		Items []struct {
			PageID    string `json:"pageId"`
			Title     string `json:"title"`
			Preview   string `json:"preview"`
			At        string `json:"occurredAt"`
			Workspace string `json:"workspaceId"`
		} `json:"items"`
		Total      int            `json:"total"`
		Workspaces workspaceNames `json:"workspaces"`
	}{}
	if json.Unmarshal(answer.Body, &window) != nil {
		return true
	}
	out.Unread = window.Total
	for _, item := range window.Items {
		out.Mentions = append(out.Mentions, mention{PageID: item.PageID, Title: item.Title, Preview: item.Preview, At: item.At,
			Workspace: window.Workspaces.of(item.Workspace)})
	}
	return false
}

// shown is a briefing as a screen is given it: how many there are of each,
// and no more of them than it can draw.
func shown(found briefing) map[string]any {
	cut := func(list []task) []task { return list[:min(len(list), most)] }
	return map[string]any{"date": found.Date, "undated": found.Undated, "unread": found.Unread, "missing": found.Missing, "allowed": found.Allowed, "workspaces": found.Workspaces,
		"mentions": found.Mentions, "overdue": cut(found.Overdue), "today": cut(found.Today), "soon": cut(found.Soon),
		"counts": found.Counts}
}

// today answers the page, the panel and the block.
//
//go:wasmexport today
func today() int32 {
	from := readTold()
	if from.Person == nil {
		return fail("The briefing is a person's own.")
	}
	return output(shown(gather(from)))
}

// settled answers the person's settings, with the language they read in kept
// for the morning's notice.
//
//go:wasmexport settled
func settled() int32 {
	from := readTold()
	if from.Person == nil {
		return fail("The settings are a person's own.")
	}
	chosen, asked := readSettings(from.Person.ID), settings{}
	if json.Unmarshal(from.Input, &asked) == nil && asked.Language != "" && asked.Language != chosen.Language && len(asked.Language) <= 20 {
		chosen.Language = asked.Language
		if err := keepSettings(from.Person.ID, chosen); err != nil {
			return fail("The settings couldn't be read.")
		}
	}
	return output(chosen)
}

// keep keeps the person's settings.
//
//go:wasmexport keep
func keep() int32 {
	from, chosen := readTold(), settings{}
	if from.Person == nil || json.Unmarshal(from.Input, &chosen) != nil || chosen.Hour < 0 || chosen.Hour > 23 || len(chosen.Language) > 20 {
		return fail("The settings weren't kept: the hour is 0–23.")
	}
	if err := keepSettings(from.Person.ID, chosen); err != nil {
		return fail("The settings weren't kept.")
	}
	return output(chosen)
}

// morning runs each hour for each person and tells them, at the hour they
// chose on their clock, how much is on their plate.
//
//go:wasmexport morning
func morning() int32 {
	from := readTold()
	if from.Person == nil || from.Schedule == nil {
		return output(nil)
	}
	chosen := readSettings(from.Person.ID)
	due, err := time.Parse(time.RFC3339, from.Schedule.Due)
	weekend := due.Weekday() == time.Saturday || due.Weekday() == time.Sunday
	if err != nil || !chosen.Enabled || due.Hour() != chosen.Hour || chosen.Weekdays && weekend {
		return output(nil)
	}
	found := gather(from)
	korean := strings.HasPrefix(chosen.Language, "ko")
	parts := []string{}
	for _, each := range []struct {
		count       int
		korean, one string
		many        string
	}{
		{found.Counts["today"], "오늘 할 일 %d개", "%d task today", "%d tasks today"},
		{found.Counts["overdue"], "기한 지난 일 %d개", "%d overdue", "%d overdue"},
		{found.Unread, "읽지 않은 멘션 %d개", "%d unread mention", "%d unread mentions"},
	} {
		words := each.many
		switch {
		case each.count == 0:
			continue
		case korean:
			words = each.korean
		case each.count == 1:
			words = each.one
		}
		parts = append(parts, fmt.Sprintf(words, each.count))
	}
	if len(parts) > 0 {
		if err := notify(strings.Join(parts, " · "), ""); err != nil {
			return fail("The notice wasn't sent: " + err.Error())
		}
	}
	return output(len(parts))
}

func main() {}
