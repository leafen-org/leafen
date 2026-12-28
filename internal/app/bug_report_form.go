package app

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"leafen.org/leafen/internal/bugreport"
)

// The repository's bug form (.github/ISSUE_TEMPLATE/bug_report.yml) as a
// report is made for it: where a new issue is opened, the form's field ids
// and the headings GitHub gives their answers in an issue's body, where the
// issues are searched, and where security weaknesses go instead. One file
// for the app's Report issue (web/src/lib/errorReport.ts) and an agent's
// report (leafen_bug_report) alike. A report of an installed app goes to the
// app's own repository, under the same headings (bug_report_place.go).
//
//go:embed bug_report_form.json
var bugReportFormJSON []byte

type bugReportFormField struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

type bugReportFormSpec struct {
	Repository string `json:"repository"`
	NewIssue   string `json:"newIssue"`
	Form       string `json:"form"`
	Issues     string `json:"issues"`
	Search     string `json:"search"`
	Guide      string `json:"guide"`
	Security   string `json:"security"`
	// Parts are the form's choices for the part of Leafen a report is
	// about (bug_report_service.go).
	Parts  []string             `json:"parts"`
	Fields []bugReportFormField `json:"fields"`
}

var bugReportForm = func() bugReportFormSpec {
	spec := bugReportFormSpec{}
	if err := json.Unmarshal(bugReportFormJSON, &spec); err != nil {
		panic("bug_report_form.json: " + err.Error())
	}
	return spec
}()

const (
	// How long the search for the same symptom may take before the answer
	// goes without it.
	bugReportSearchLimit = 6 * time.Second
	bugReportSimilarMax  = 5
)

type bugReportIssue = bugreport.Issue

var bugReportSearchWord = regexp.MustCompile(`[\p{L}\p{N}][\p{L}\p{N}'._-]*`)

// bugReportSearchTerms are the title's words, as the issues are searched by.
func bugReportSearchTerms(title string) string {
	words := bugReportSearchWord.FindAllString(title, 12)
	return strings.Join(words, " ")
}

// searchPage is the repository's issues list searched for the title's words,
// for the person or an agent to look through.
func (place bugReportPlace) searchPage(title string) string {
	return place.issues() + "?" + url.Values{"q": {strings.TrimSpace("is:issue " + bugReportSearchTerms(title))}}.Encode()
}

// similar asks GitHub's issue search for the repository's issues with the
// title's words, open ones first. It is public and asks no sign-in; what it can't
// answer, the note says, and the search page is still there.
func (place bugReportPlace) similar(ctx context.Context, title string) ([]bugReportIssue, string) {
	terms := bugReportSearchTerms(title)
	if terms == "" {
		return []bugReportIssue{}, "No title to search the issues by."
	}
	ctx, cancel := context.WithTimeout(ctx, bugReportSearchLimit)
	defer cancel()
	query := url.Values{"q": {terms + " repo:" + string(place) + " is:issue"}, "per_page": {"20"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, bugReportForm.Search+"?"+query.Encode(), nil)
	if err != nil {
		return []bugReportIssue{}, "GitHub's issue search couldn't be asked."
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "Leafen bug report (+https://github.com/leafen-org/leafen)")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return []bugReportIssue{}, "GitHub's issue search didn't answer; look through similarSearch."
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusUnprocessableEntity:
		// GitHub can't search a repository it doesn't show: until the
		// repository is public, and its links open then too.
		return []bugReportIssue{}, "GitHub couldn't search " + string(place) + "'s issues (" + response.Status +
			"); look through similarSearch."
	case response.StatusCode != http.StatusOK:
		return []bugReportIssue{}, "GitHub's issue search answered " + response.Status + "; look through similarSearch."
	}
	found := struct {
		Items []struct {
			Number   int    `json:"number"`
			Title    string `json:"title"`
			HTMLURL  string `json:"html_url"`
			State    string `json:"state"`
			Comments int    `json:"comments"`
		} `json:"items"`
	}{}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&found); err != nil {
		return []bugReportIssue{}, "GitHub's issue search answered something unreadable; look through similarSearch."
	}
	open, closed := []bugReportIssue{}, []bugReportIssue{}
	for _, item := range found.Items {
		issue := bugReportIssue{Number: item.Number, Title: item.Title, URL: item.HTMLURL, State: item.State, Comments: item.Comments}
		if item.State == "open" {
			open = append(open, issue)
		} else {
			closed = append(closed, issue)
		}
	}
	similar := append(open, closed...)
	if len(similar) > bugReportSimilarMax {
		similar = similar[:bugReportSimilarMax]
	}
	return similar, ""
}
