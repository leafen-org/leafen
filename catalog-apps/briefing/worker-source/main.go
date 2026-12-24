// The built-in Daily Briefing app (docs/app-platform.md 16): what is on a
// person's plate today — their open tasks overdue, due today and in the
// week ahead, and their unread mentions — gathered as the person, from every
// workspace of theirs in the organization. The app's screen, its side panel,
// its block and agents ask for it; each morning, at the hour the person
// chose, a notice says how much there is.
package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"leafen.org/leafen/sdk/app/go/leafen"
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
	Date       string    `json:"date"`
	Overdue    []task    `json:"overdue"`
	Today      []task    `json:"today"`
	Soon       []task    `json:"soon"`
	Undated    int       `json:"undated"`
	Mentions   []mention `json:"mentions"`
	Unread     int       `json:"unread"`
	Workspaces int       `json:"workspaces"`
	// Counts are how many tasks are overdue, due today and soon, as the
	// server counts them: the lists hold a window of each. Missing counts the
	// workspaces not read this time.
	Counts  map[string]int `json:"counts"`
	Missing int            `json:"missing"`
}

// settings are the person's own, kept in their store for the app.
type settings struct {
	Enabled  bool `json:"enabled"`
	Hour     int  `json:"hour"`
	Weekdays bool `json:"weekdays"`
	// The person's offset from UTC in minutes, as their browser had it.
	Offset int `json:"offset"`
}

func api(tenancy, method, path, query string, body any, answer any) error {
	reply, err := leafen.API(leafen.APIRequest{Tenancy: tenancy, Method: method, Path: path, Query: query, Body: body})
	if err != nil {
		return err
	}
	if reply.Status >= 300 {
		return fmt.Errorf("%s %s answered %d: %s", method, path, reply.Status, string(reply.Body))
	}
	return json.Unmarshal(reply.Body, answer)
}

// windowQuery asks for a window of limit items, past cursor when there is one.
func windowQuery(limit int, cursor string) string {
	query := fmt.Sprintf("limit=%d", limit)
	if cursor != "" {
		query += "&cursor=" + url.QueryEscape(cursor)
	}
	return query
}

func readSettings(tenancy string) settings {
	stored := struct {
		Value *settings `json:"value"`
	}{}
	if err := api(tenancy, "POST", "/app-storage", "", map[string]any{"command": "get", "key": "settings"}, &stored); err != nil || stored.Value == nil {
		return settings{Enabled: true, Hour: 8, Weekdays: true, Offset: 0}
	}
	return *stored.Value
}

// gather reads the person's tasks and mentions in each of their workspaces,
// on their own calendar day.
func gather(tenancy string, offset int) (briefing, error) {
	now := time.Now().UTC().Add(time.Duration(offset) * time.Minute)
	today := now.Format("2006-01-02")
	weekAhead := now.AddDate(0, 0, 7).Format("2006-01-02")
	out := briefing{Date: today, Overdue: []task{}, Today: []task{}, Soon: []task{}, Mentions: []mention{}}
	reach := struct {
		Workspaces []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			App  bool   `json:"app"`
		} `json:"workspaces"`
	}{}
	if err := api(tenancy, "GET", "/app-workspaces", "", nil, &reach); err != nil {
		return out, err
	}
	out.Counts = map[string]int{"overdue": 0, "today": 0, "soon": 0}
	// The person's own workspaces, not the app's: the server counts in them
	// all — the tasks by when they are due, the unread mentions — and gives
	// each kind's earliest first, in two requests however many there are.
	named := url.Values{}
	names := map[string]string{}
	for _, workspace := range reach.Workspaces {
		if !workspace.App {
			out.Workspaces++
			named.Add("workspaceId", workspace.ID)
			names[workspace.ID] = workspace.Name
		}
	}
	if out.Workspaces == 0 {
		return out, nil
	}
	tasks := struct {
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
		Unreached []string `json:"unreached"`
	}{}
	// Every task assigned to the person, not only those of the task databases My tasks
	// shows them: until they pick some there it shows none.
	asked := url.Values{"counts": {"due"}, "today": {today}, "soonUntil": {weekAhead}, "due": {"overdue,today,soon"}, "limit": {"200"}, "scope": {"all"}}
	for _, id := range named["workspaceId"] {
		asked.Add("workspaceId", id)
	}
	if err := api(tenancy, "GET", "/my-tasks", asked.Encode(), nil, &tasks); err != nil {
		leafen.Log("tasks: " + err.Error())
		out.Missing = out.Workspaces
	} else {
		out.Counts["overdue"], out.Counts["today"], out.Counts["soon"] = tasks.DueCounts.Overdue, tasks.DueCounts.Today, tasks.DueCounts.Soon
		out.Undated, out.Missing = tasks.DueCounts.Undated, len(tasks.Unreached)
		for _, item := range tasks.Tasks {
			entry := task{PageID: item.RowID, Title: item.Title, Database: item.Database, Due: item.DueStart, Status: item.Status, Workspace: names[item.Workspace]}
			switch item.DueKind {
			case "overdue":
				out.Overdue = append(out.Overdue, entry)
			case "today":
				out.Today = append(out.Today, entry)
			case "soon":
				out.Soon = append(out.Soon, entry)
			}
		}
	}
	inbox := struct {
		Items []struct {
			PageID    string `json:"pageId"`
			Title     string `json:"title"`
			Preview   string `json:"preview"`
			At        string `json:"occurredAt"`
			Workspace string `json:"workspaceId"`
		} `json:"items"`
		Total int `json:"total"`
	}{}
	mentions := url.Values{"state": {"unread"}, "kind": {"mention"}, "limit": {"10"}}
	for _, id := range named["workspaceId"] {
		mentions.Add("workspaceId", id)
	}
	if err := api(tenancy, "GET", "/notifications", mentions.Encode(), nil, &inbox); err != nil {
		leafen.Log("inbox: " + err.Error())
		if out.Missing == 0 {
			out.Missing = out.Workspaces
		}
	} else {
		out.Unread = inbox.Total
		for _, item := range inbox.Items {
			out.Mentions = append(out.Mentions, mention{PageID: item.PageID, Title: item.Title, Preview: item.Preview, At: item.At, Workspace: names[item.Workspace]})
		}
	}
	sort.SliceStable(out.Mentions, func(i, j int) bool { return out.Mentions[i].At > out.Mentions[j].At })
	if len(out.Mentions) > 10 {
		out.Mentions = out.Mentions[:10]
	}
	return out, nil
}

// today answers the screen, the panel, the block and agents.
//
//go:wasmexport today
func today() int32 {
	input := struct {
		Offset *int `json:"offset"`
	}{}
	call, err := leafen.Action(&input)
	if err != nil {
		return leafen.Fail("the input isn't JSON")
	}
	offset := 0
	if input.Offset != nil {
		offset = *input.Offset
	} else {
		offset = readSettings(call.Tenancy).Offset
	}
	found, err := gather(call.Tenancy, offset)
	if err != nil {
		return leafen.Fail(err.Error())
	}
	_ = leafen.OutputJSON(found)
	return 0
}

// morning runs each hour for each person and tells them, at the hour they
// chose, how much is on their plate.
//
//go:wasmexport morning
func morning() int32 {
	call := leafen.ScheduleCall{}
	if err := leafen.InputJSON(&call); err != nil {
		return leafen.Fail("the input isn't JSON")
	}
	if call.Person == "" {
		return 0
	}
	chosen := readSettings(call.Tenancy)
	local := time.Now().UTC().Add(time.Duration(chosen.Offset) * time.Minute)
	if !chosen.Enabled || local.Hour() != chosen.Hour || chosen.Weekdays && (local.Weekday() == time.Saturday || local.Weekday() == time.Sunday) {
		return 0
	}
	found, err := gather(call.Tenancy, chosen.Offset)
	if err != nil {
		return leafen.Fail(err.Error())
	}
	parts := []string{}
	if count := found.Counts["today"]; count > 0 {
		parts = append(parts, fmt.Sprintf("오늘 할 일 %d개", count))
	}
	if count := found.Counts["overdue"]; count > 0 {
		parts = append(parts, fmt.Sprintf("기한 지난 일 %d개", count))
	}
	if found.Unread > 0 {
		parts = append(parts, fmt.Sprintf("읽지 않은 멘션 %d개", found.Unread))
	}
	if len(parts) == 0 {
		return 0
	}
	if err := leafen.Notify(leafen.NoticeRequest{Person: call.Person, Tenancy: call.Tenancy, Text: "하루 브리핑 · " + strings.Join(parts, " · ")}); err != nil {
		leafen.Log("notice not sent: " + err.Error())
	}
	return 0
}

func main() {}
