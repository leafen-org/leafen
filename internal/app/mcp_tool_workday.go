package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A deadline counted on working days for an agent, the same count the
// formulas'
// nextWorkday and addWorkdays make (business_calendar.go): a date plus
// calendar days, moved to the next working day when it falls on a weekend
// or a public holiday, or plus working days. It names the days it skipped
// and says when a year it crossed isn't in the calendar, where weekends
// alone were counted. With no calendar named it counts on the workspace's,
// as the formulas do (business_calendar.go).

type leafenMCPWorkdayInput struct {
	Date     string `json:"date" jsonschema:"The day to count from, YYYY-MM-DD (a served or received date)."`
	Days     int    `json:"days,omitempty" jsonschema:"Calendar days to add (negative counts back); the last day moves to the next working day. Give days or workdays, not both."`
	Workdays int    `json:"workdays,omitzero" jsonschema:"Working days to add (negative counts back), skipping weekends and holidays."`
	Calendar string `json:"calendar,omitempty" jsonschema:"The calendar's code, KR for South Korea's public holidays; when empty, the workspace's: KR where its owner is in Seoul's time zone, else weekends alone."`
	// WorkspaceID names whose calendar counts when calendar is empty.
	WorkspaceID string `json:"workspace_id,omitempty" jsonschema:"The workspace whose calendar counts when calendar is empty, when the connection reaches more than one"`
}

type leafenMCPSkippedDay struct {
	Date    string `json:"date"`
	Holiday string `json:"holiday,omitempty"`
}

type leafenMCPWorkdayOutput struct {
	Date string `json:"date"`
	// Calendar is the code counted on, "" for weekends alone.
	Calendar string                `json:"calendar"`
	Skipped  []leafenMCPSkippedDay `json:"skipped"`
	// Covered is false when a year the count crossed isn't in the calendar.
	Covered bool   `json:"covered"`
	Note    string `json:"note,omitempty"`
}

// leafenMCPWorkday counts on the calendar named, else the workspace's code
// given ("" for weekends alone).
func leafenMCPWorkday(input leafenMCPWorkdayInput, workspaceCode string) (leafenMCPWorkdayOutput, error) {
	start, err := time.Parse(time.DateOnly, strings.TrimSpace(input.Date))
	if err != nil {
		return leafenMCPWorkdayOutput{}, errors.New("date must be YYYY-MM-DD")
	}
	if input.Days != 0 && input.Workdays != 0 {
		return leafenMCPWorkdayOutput{}, errors.New("give days or workdays, not both")
	}
	if input.Days > 3660 || input.Days < -3660 || input.Workdays > 3660 || input.Workdays < -3660 {
		return leafenMCPWorkdayOutput{}, errors.New("count at most ten years")
	}
	calendar, found := businessCalendarNamed(input.Calendar, workspaceCode)
	if !found {
		return leafenMCPWorkdayOutput{}, errors.New("Leafen has no calendar of that code; KR is South Korea's")
	}
	code := strings.ToUpper(strings.TrimSpace(input.Calendar))
	if code == "" {
		code = workspaceCode
	}
	end := start
	if input.Workdays != 0 {
		end = calendar.addWorkdays(start, input.Workdays)
	} else {
		end = calendar.nextWorkday(start.AddDate(0, 0, input.Days))
	}
	output := leafenMCPWorkdayOutput{Date: end.Format(time.DateOnly), Calendar: code, Skipped: []leafenMCPSkippedDay{}, Covered: true}
	nominal := start.AddDate(0, 0, input.Days)
	from, to := start, end
	for _, day := range []time.Time{nominal, end} {
		if day.Before(from) {
			from = day
		}
		if day.After(to) {
			to = day
		}
	}
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		output.Covered = output.Covered && calendar.covers(day.Year())
		if day.Equal(start) || calendar.workday(day) {
			continue
		}
		// What counting stepped over: every closed day for working days, the
		// closed days the last day moved past for calendar days.
		if input.Workdays != 0 || !day.Before(nominal) && day.Before(end) {
			output.Skipped = append(output.Skipped, leafenMCPSkippedDay{Date: day.Format(time.DateOnly), Holiday: calendar.holiday(day)})
		}
	}
	if !output.Covered {
		output.Note = "A year this count crossed isn't in Leafen's calendar yet, so only its weekends were skipped: check its holidays before relying on the date."
	}
	if code == "" {
		output.Note = "The workspace counts weekends alone, its owner being outside Seoul's time zone: give calendar KR for South Korea's public holidays."
	}
	return output, nil
}

func registerMCPWorkdayTool(server *mcp.Server, app core.App, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "leafen_workday", Title: "Count a deadline on working days",
		Description: "Counts a deadline: a date plus calendar days, moved to the next working day when the last day is a weekend or public holiday (as a served date + 14 days), or a date plus working days. " +
			"The calendar named (KR: South Korea's holidays, substitute and temporary ones included), else the workspace's: KR where its owner is in Seoul's time zone, else weekends alone. " +
			"The same count as the formulas nextWorkday() and addWorkdays(). Put the result in the item's date and turn on its can't-miss deadline.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input leafenMCPWorkdayInput) (*mcp.CallToolResult, leafenMCPWorkdayOutput, error) {
		workspaceCode := ""
		if strings.TrimSpace(input.Calendar) == "" {
			code, err := mcpWorkdayWorkspaceCalendar(ctx, app, input.WorkspaceID)
			if err != nil {
				return nil, leafenMCPWorkdayOutput{}, err
			}
			workspaceCode = code
		}
		output, err := leafenMCPWorkday(input, workspaceCode)
		return nil, output, err
	})
}

// mcpWorkdayWorkspaceCalendar is the calendar of the workspace a call names,
// or of the connection's one; where it reaches several that count alike,
// theirs, else the call names one (selectMCPWorkspace).
func mcpWorkdayWorkspaceCalendar(ctx context.Context, app core.App, workspaceID string) (string, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return "", err
	}
	if own := authority.ownWorkspaceIDs(); strings.TrimSpace(workspaceID) == "" && len(own) > 1 {
		codes := map[string]bool{}
		for _, reached := range own {
			code, err := workspaceWorkdayCalendar(app, reached)
			if err != nil {
				return "", failedBecause(errMCPToolFailed, err)
			}
			codes[code] = true
		}
		if len(codes) == 1 {
			for code := range codes {
				return code, nil
			}
		}
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{WorkspaceID: workspaceID, AllowImplicit: true}, permissionWorkspaceRead)
	if err != nil {
		return "", err
	}
	code, err := workspaceWorkdayCalendar(app, workspace.WorkspaceID)
	if err != nil {
		return "", failedBecause(errMCPToolFailed, err)
	}
	return code, nil
}
