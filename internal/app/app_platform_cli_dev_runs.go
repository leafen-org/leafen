//go:build !leafen_noapps

package app

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// printRuns writes each run of the app the throwaway server finished since
// the last look, oldest first: when, what set it off, what ran and how it
// ended, with its failure and, under it, the lines its worker wrote to its
// log (leafen_log), so a developer reads them where `leafen app dev` runs —
// and, where its log reached the run's limit, that the lines after weren't
// kept. It reads the jobs' windows from the newest back to one it printed
// all of before, so a burst of runs between two looks shows whole.
func (dev *appDevServer) printRuns(out io.Writer) {
	if dev.installID == "" {
		return
	}
	if dev.printed == nil {
		dev.printed = map[string]bool{}
	}
	runs := "/admin/apps/installs/" + dev.installID + "/jobs/runs"
	unseen := []appRunWire{}
	for cursor := ""; ; {
		window := appRunsWindow{}
		path := runs
		if cursor != "" {
			path += "?cursor=" + url.QueryEscape(cursor)
		}
		// dropped read: the next tick reads again; a server going away is said by the loop
		if dev.call(http.MethodGet, path, nil, &window) != nil {
			return
		}
		// A window all printed before is where the last look got to; a run
		// still going stays unprinted, read again on each look.
		read := false
		for _, run := range window.Runs {
			if !dev.printed[run.ID] {
				unseen = append(unseen, run)
				read = true
			}
		}
		if !read || window.NextCursor == "" {
			break
		}
		cursor = window.NextCursor
	}
	for index := len(unseen) - 1; index >= 0; index-- {
		run := unseen[index]
		if run.Status == "running" {
			continue
		}
		dev.printed[run.ID] = true
		dev.printRun(out, runs, run)
	}
}

// printRun writes one finished run and its log.
func (dev *appDevServer) printRun(out io.Writer, runs string, run appRunWire) {
	name := appEnglish(run.Name)
	if name == "" {
		name = run.Ref
	}
	if name == "" {
		name = run.Function
	}
	fmt.Fprintf(out, "%s %s %s: %s in %d ms\n", time.UnixMilli(run.Created).Format("15:04:05"), run.Trigger, name, run.Status, run.DurationMs)
	if run.Error != "" {
		fmt.Fprintf(out, "  error: %s\n", run.Error)
	}
	if !run.HasLog {
		return
	}
	log := appRunLogWire{}
	if err := dev.call(http.MethodGet, runs+"/"+run.ID+"/log", nil, &log); err != nil {
		fmt.Fprintf(out, "  its log couldn't be read: %v\n", err)
		return
	}
	for _, line := range strings.Split(strings.TrimRight(log.Logs, "\n"), "\n") {
		fmt.Fprintf(out, "  log: %s\n", line)
	}
	if log.Cut {
		fmt.Fprintf(out, "  log cut: it reached %d KB, this run's limit; the lines written after weren't kept\n", appRunMaxLogBytes>>10)
	}
}
