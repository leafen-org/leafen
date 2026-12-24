//go:build !leafen_noapps

package platformmount

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/tryapps"
)

// `leafen app try` asks the server `leafen app dev` started for an app, and
// says in words what its page of the tries shows: what the app is to do and
// did, the clock put ahead, the mail and notices it sent, and an action run as
// one of the made-up people or as someone with no account — by the routes a
// screen of theirs calls.

// tryApp is `leafen app try`.
func tryApp(program Program, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("app try", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	folder := flags.String("in", "", "")
	as := flags.String("as", devMaker, "")
	link := flags.String("link", "", "")
	allow := flags.Bool("allow", false, "")
	words, err := argumentsOf(flags, args)
	usage := errors.New("usage, each with --in <the app's folder> from elsewhere:\n  " + strings.ReplaceAll(tryapps.Usage, "\n", "\n  "))
	if err != nil {
		return usage
	}
	state, err := devServerOf(program, *folder)
	if err != nil {
		return err
	}
	if err := state.takenIn(stderr); err != nil {
		return err
	}
	words = append(words, "", "", "")
	switch words[0] {
	case "":
		return state.saysStands(stdout)
	case "time":
		if words[1] == "" {
			return usage
		}
		return state.movesClock(strings.TrimSpace(strings.Join(words[1:], " ")), stdout)
	case "run":
		if words[1] == "" {
			return usage
		}
		return state.runs(words[1], words[2], *as, *link, *allow, stdout)
	case "sent":
		return state.saysSent(words[1], stdout)
	case "runs":
		return state.saysRuns(stdout)
	case "language":
		if _, held := state.People[words[1]]; !held || words[2] == "" {
			return usage
		}
		if err := state.call(words[1], http.MethodPut, "/api/leafen/v1/account/language", map[string]string{"languagePreference": words[2]}, nil); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s reads %s now.\n", state.People[words[1]].Name, words[2])
		return nil
	}
	return usage
}

// devServerOf is the server of an app's folder, or of the one app that has one now.
func devServerOf(program Program, folder string) (*devState, error) {
	from, err := filepath.Abs(folder)
	if err != nil {
		return nil, err
	}
	note, err := devNote(from)
	if err != nil {
		return nil, err
	}
	kept, err := os.ReadFile(note)
	if err != nil && folder == "" {
		if notes, _ := filepath.Glob(filepath.Join(filepath.Dir(note), "*")); len(notes) == 1 {
			kept, err = os.ReadFile(notes[0])
		}
	}
	state := &devState{folder: string(kept)}
	if err == nil {
		err = state.read()
	}
	if err == nil {
		err = state.readTried()
	}
	if err != nil {
		return nil, fmt.Errorf("no server tries the app in %s now: `%s` starts one, and keeps on until it is stopped", from, program.Command("app dev", from))
	}
	return state, nil
}

type (
	tryRun struct {
		N                                           int
		At, App, Action, By, For, Which, Due, Error string
		Try                                         int
		Printed                                     string
		TookMS                                      int64
		// Last says it isn't tried again; On that it goes on beside the server, and Ended that such a one did.
		Last, On, Ended bool
	}
	tryStands struct {
		Now     time.Time
		AheadMS int64
		To      time.Time
		More    bool
		Ran     []tryRun
		// Last counts the runs since the server started.
		Last  int
		Waits []tryRun
		Apps  []struct {
			Slug, Name, Version string
			Runs                bool
		}
	}
	tryThing struct {
		ID, Kind, At, App, To, Person, Language, Title, Text string
		Links                                                []struct {
			Label, URL string
			Button     bool
		}
		Files []struct {
			Name, Type, Text string
			Size             int
		}
	}
)

const tryRoute = "/a/_platform/try/api"

func when(at string) string {
	read, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return read.Local().Format("2006-01-02 15:04:05")
}

// line is a run, or what is to run, in one line.
func (run tryRun) line() string {
	said := when(run.At) + "  " + run.App + " " + run.Action + "  by " + run.By
	if run.Which != "" {
		said += " " + run.Which
	}
	if run.For != "" {
		said += ", for " + run.For
	}
	if run.Try > 1 {
		said += ", try " + strconv.Itoa(run.Try)
	}
	if run.Due != "" && when(run.Due) != when(run.At) {
		said += ", due " + when(run.Due)
	}
	if run.On {
		said += ", going on"
	} else if run.Ended {
		said += ", ended"
	}
	if run.Printed != "" {
		said += "\n    printed: " + strings.ReplaceAll(run.Printed, "\n", "\n             ")
	}
	if run.Error != "" {
		said += "\n    failed: " + strings.ReplaceAll(run.Error, "\n", "\n    ")
		if run.Last {
			said += "\n    it isn't tried again"
		}
	}
	return said
}

func clockLine(stands tryStands) string {
	ahead := (time.Duration(stands.AheadMS) * time.Millisecond).Round(time.Second)
	if ahead == 0 {
		return "The apps' clock says " + stands.Now.Local().Format("2006-01-02 15:04:05") + ", as this computer's does."
	}
	return fmt.Sprintf("The apps' clock says %s, %s ahead of this computer's.", stands.Now.Local().Format("2006-01-02 15:04:05"), ahead)
}

// stands asks how the tries stand, with what ran since it was last said.
func (state *devState) stands() (tryStands, error) {
	stands := tryStands{}
	err := state.call(devMaker, http.MethodGet, tryRoute+"?after="+strconv.Itoa(state.tried.Seen), nil, &stands)
	if err == nil && stands.Last < state.tried.Seen {
		// The server started again since.
		state.tried.Seen = 0
		return state.stands()
	}
	return stands, err
}

// said keeps what was said, for the next to go on from.
func (state *devState) said(last int) error {
	if state.tried.Seen == last {
		return nil
	}
	state.tried.Seen = last
	return state.keepTried()
}

func (state *devState) saysStands(stdout io.Writer) error {
	stands, err := state.stands()
	if err != nil {
		return err
	}
	for _, app := range stands.Apps {
		fmt.Fprintf(stdout, "%s %s at %s/a/%s/\n", app.Name, app.Version, state.Address, app.Slug)
	}
	for _, each := range []string{devMaker, devColleague} {
		fmt.Fprintf(stdout, "  %-10s %s, whose ID is %s\n", each, state.People[each].Name, state.People[each].ID)
	}
	fmt.Fprintln(stdout, clockLine(stands))
	saysRan(stdout, stands.Ran)
	saysNext(stdout, stands.Waits)
	return state.said(stands.Last)
}

// saysRan says what ran since it was last asked.
func saysRan(stdout io.Writer, runs []tryRun) {
	if len(runs) == 0 {
		return
	}
	fmt.Fprintln(stdout, "Ran since you last asked:")
	if more := len(runs) - 100; more > 0 {
		fmt.Fprintf(stdout, "  … %d more before these\n", more)
		runs = runs[more:]
	}
	for _, each := range runs {
		fmt.Fprintln(stdout, "  "+each.line())
	}
}

func saysNext(stdout io.Writer, waits []tryRun) {
	if len(waits) == 0 {
		fmt.Fprintln(stdout, "Nothing is to run by itself.")
		return
	}
	fmt.Fprintln(stdout, "To run by itself:")
	for _, each := range waits {
		fmt.Fprintln(stdout, "  "+each.line())
	}
}

var aheadShape = regexp.MustCompile(`^\+?(\d+)\s*(w|d|h|m|s)$`)

// movesClock puts the clock ahead: by so much, or to a time on this computer's clock.
func (state *devState) movesClock(to string, stdout io.Writer) error {
	asked := map[string]string{}
	if parts := aheadShape.FindStringSubmatch(to); parts != nil {
		number, _ := strconv.Atoi(parts[1])
		unit := map[string]time.Duration{"w": 7 * 24 * time.Hour, "d": 24 * time.Hour, "h": time.Hour, "m": time.Minute, "s": time.Second}[parts[2]]
		asked["ahead"] = (time.Duration(number) * unit).String()
	} else {
		for _, shape := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
			if at, err := time.ParseInLocation(shape, to, time.Local); err == nil {
				asked["to"] = at.Format(time.RFC3339)
				break
			}
		}
	}
	if len(asked) == 0 {
		return fmt.Errorf("%q is no time: +3d, +2h, +90m, or 2026-12-24T09:00", to)
	}
	before, err := state.stands()
	if err != nil {
		return err
	}
	saysRan(stdout, before.Ran)
	ran, failed := 0, 0
	for {
		stands := tryStands{}
		if err := state.call(devMaker, http.MethodPost, tryRoute+"/time", asked, &stands); err != nil {
			return err
		}
		for _, each := range stands.Ran {
			fmt.Fprintln(stdout, each.line())
			if each.On {
				continue
			}
			if ran++; each.Error != "" {
				failed++
			}
		}
		if err := state.said(stands.Last); err != nil {
			return err
		}
		if !stands.More {
			fmt.Fprintf(stdout, "%d ran, %d of them failed. %s\n", ran, failed, clockLine(stands))
			saysNext(stdout, stands.Waits)
			return nil
		}
		if ran >= tryMostRan {
			fmt.Fprintf(stdout, "%d ran, %d of them failed, and there is more to come before %s: ask again to go on. %s\n", ran, failed,
				stands.To.Local().Format("2006-01-02 15:04:05"), clockLine(stands))
			return nil
		}
		asked = map[string]string{"to": stands.To.Format(time.RFC3339Nano)}
	}
}

// tryMostRan is how many runs one command waits for: an app that sets itself anew each second would never let it end.
const tryMostRan = 2000

// saysNew says what ran since it last did, as `leafen app dev` goes on.
func (state *devState) saysNew(stdout io.Writer) {
	kept := struct {
		Runs []tryRun
		Last int
	}{}
	// dropped read: the next look has them, and a server that is gone is said by its end
	if state.call(devMaker, http.MethodGet, tryRoute+"/runs?after="+strconv.Itoa(state.printed), nil, &kept) != nil {
		return
	}
	if kept.Last < state.printed {
		// The server started again since, as after a restore, and counts anew.
		state.printed = 0
		state.saysNew(stdout)
		return
	}
	for _, each := range kept.Runs {
		fmt.Fprintln(stdout, each.line())
	}
	state.printed = kept.Last
}

func (state *devState) saysRuns(stdout io.Writer) error {
	kept := struct{ Runs []tryRun }{}
	if err := state.call(devMaker, http.MethodGet, tryRoute+"/runs", nil, &kept); err != nil {
		return err
	}
	if len(kept.Runs) == 0 {
		fmt.Fprintln(stdout, "Nothing ran since the server started.")
	}
	for _, each := range kept.Runs[max(0, len(kept.Runs)-200):] {
		fmt.Fprintln(stdout, each.line())
	}
	return nil
}

// saysSent says what the server would have sent, or one of them whole.
func (state *devState) saysSent(id string, stdout io.Writer) error {
	if id != "" {
		one := struct{ Sent tryThing }{}
		if err := state.call(devMaker, http.MethodGet, tryRoute+"/sent/"+url.PathEscape(id), nil, &one); err != nil {
			return err
		}
		one.Sent.whole(stdout)
		return nil
	}
	all := struct{ Sent []tryThing }{}
	if err := state.call(devMaker, http.MethodGet, tryRoute+"/sent", nil, &all); err != nil {
		return err
	}
	if len(all.Sent) == 0 {
		fmt.Fprintln(stdout, "Nothing was sent.")
	}
	for _, each := range all.Sent {
		fmt.Fprintf(stdout, "%s  %s  %s  to %s  %s\n", each.ID, when(each.At), each.Kind, each.whom(), each.Title)
	}
	return nil
}

func (thing tryThing) whom() string {
	return strings.Join(slices.DeleteFunc([]string{thing.Person, thing.To}, func(each string) bool { return each == "" }), " ")
}

func (thing tryThing) whole(stdout io.Writer) {
	fmt.Fprintf(stdout, "%s, %s\nto:       %s\n", thing.Kind, when(thing.At), thing.whom())
	if thing.App != "" {
		fmt.Fprintf(stdout, "app:      %s\n", thing.App)
	}
	if thing.Language != "" {
		fmt.Fprintf(stdout, "language: %s\n", thing.Language)
	}
	fmt.Fprintf(stdout, "title:    %s\n", thing.Title)
	for _, link := range thing.Links {
		if link.Button || thing.Kind != "mail" {
			fmt.Fprintf(stdout, "button:   %s\n", strings.TrimSpace(link.Label+" "+link.URL))
		}
	}
	for _, file := range thing.Files {
		fmt.Fprintf(stdout, "file:     %s, %s, %d bytes\n", file.Name, file.Type, file.Size)
	}
	fmt.Fprintf(stdout, "\n%s\n", strings.TrimRight(thing.Text, "\n"))
	for _, file := range thing.Files {
		if file.Text != "" {
			fmt.Fprintf(stdout, "\n%s:\n%s\n", file.Name, strings.TrimRight(file.Text, "\r\n"))
		}
	}
}
