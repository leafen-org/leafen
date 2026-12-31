//go:build !leafen_noapps

package app

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What someone puts in a repository of their own, and in the list's, to have
// what a link of theirs gives reviewed for Leafen's list: the words of each
// file, the steps, and what the review's own check would keep it off for as it
// is. This server sends none of it anywhere and asks for no account of theirs:
// they put it there, or an agent they hand it to.
//
// It is of one file, the one the link gives as it is asked, named by its digest:
// what a link that follows its things gives later is another, which nobody reviewed.

const (
	// sharedListRepository is where the list is asked for.
	sharedListRepository = "leafen-org/apps"
	// submissionWhatMost is how many of what keeps it off are named, the rest counted.
	submissionWhatMost = 3
	submissionProblems = 20
)

// submissionLicenses are the words of the licenses offered first. One known by its SPDX name alone is named, for its words to be put there by its maker.
//
//go:embed submissionlicenses
var submissionLicenses embed.FS

// submissionTurn has one file looked through at a time: it is read whole.
var submissionTurn = make(chan struct{}, 1)

func submitTakeLinkRoute(event *core.RequestEvent) error {
	by, ok := accountIdentity(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := takeLinkSubmissionRequest{}
	if err := event.BindBody(&input); err != nil {
		return takeLinkError(event, bodyRefusal(errTakeLinkInvalid, "what to ask for the list with", err), "bind")
	}
	link, err := loadTakeLink(event.App, by.UserID, event.Request.PathValue("linkId"))
	if err != nil {
		return takeLinkError(event, err, "submission")
	}
	giveTurnsBack(event.Request)
	ctx := event.Request.Context()
	gift, err := takeLinkGiftOf(ctx, event.App, link, takeAskOf(event.Request))
	if err != nil {
		return takeLinkError(event, err, "submission")
	}
	line, err := submissionLine(event.App, gift, input)
	if err != nil {
		return takeLinkError(event, err, "submission")
	}
	report, err := checkSubmission(ctx, event.App, gift, line)
	if err != nil {
		return takeLinkError(event, err, "submission-check")
	}
	answer := takeLinkSubmissionResponse{Share: takeLinkSubmissionFile{Name: line.File, SHA256: gift.SHA256}, Problems: []bringInSaid{}}
	if answer.Files, err = submissionFiles(gift, line, input.Words, report.Readme); err != nil {
		return takeLinkError(event, err, "submission")
	}
	if _, how := readmeDiffers(answer.Files[0].Text, report.Readme); how != "" {
		return takeLinkError(event, refuse(errTakeLinkInvalid,
			"words are put before %q, which Leafen writes and the review holds the README to: leave that heading out of them, and close the code and comments in them", readmeInsideHeading), "submission")
	}
	language := requestTextLanguageIn(event.App, event.Request)
	says := func(code string, said meant.Line) bringInSaid {
		return bringInSaid{Code: code, Means: said.Means, Of: said.Of, Text: said.In(language)}
	}
	answer.Steps = []bringInSaid{
		says("repository", meant.SubmissionRepository(meant.Name("github.com/"+line.Repo))),
		says("files", meant.SubmissionFiles),
		says("release", meant.SubmissionRelease(meant.Name(line.File), meant.Name(line.Tag))),
		says("ask", meant.SubmissionAsk(meant.Name(sharedListRepository))),
	}
	if other := numberedInHeldList(event.App, line); other != "" {
		answer.Problems = append(answer.Problems, says("number", meant.SubmissionNumber(meant.Name(other))))
	}
	for _, problem := range submissionProblemsOf(report, gift.About) {
		answer.Problems = append(answer.Problems, says(problem.code, problem.said))
	}
	return event.JSON(http.StatusOK, answer)
}

// submissionLine is the line that asks for a link's file: its name in the list
// and the file's are the repository's, the tag the one after what is listed.
func submissionLine(app core.App, gift takeLinkGift, input takeLinkSubmissionRequest) (sharedListAsked, error) {
	repo := strings.Trim(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(input.Repo), "https://"), "github.com/"), ".git"), "/")
	owner, name, _ := strings.Cut(repo, "/")
	line := sharedListAsked{Share: gift.About.Share, ID: submissionWord(owner) + "." + submissionWord(name), Repo: repo, Tag: "v1",
		File: submissionWord(name) + bringin.Extension, SHA256: gift.SHA256, Uses: []string{strings.TrimSpace(input.Use)}, License: strings.TrimSpace(input.License)}
	if len([]rune(strings.TrimSpace(input.Words))) == 0 || len([]rune(input.Words)) > takeLinkSubmissionRunes {
		return line, refuse(errTakeLinkInvalid, "words say what it is, in at most %d letters", takeLinkSubmissionRunes)
	}
	if held, err := readHeldSharedList(app, time.Now()); err != nil {
		return line, err
	} else if entry := held.entries[line.ID]; entry != nil {
		line.Tag = tagAfter(entry.Version)
	}
	if problem := line.problem(); problem != "" {
		return line, refuse(errTakeLinkInvalid, "%s", problem)
	}
	return line, nil
}

// submissionWord is a name as an ID and a file's name may have it.
func submissionWord(name string) string {
	word := strings.Map(func(letter rune) rune {
		if letter < unicode.MaxASCII && (unicode.IsLetter(letter) || unicode.IsDigit(letter)) {
			return unicode.ToLower(letter)
		}
		return '-'
	}, name)
	return strings.Join(strings.FieldsFunc(word, func(letter rune) bool { return letter == '-' }), "-")
}

// tagAfter is the tag of what comes after a version: v2 after v1.
func tagAfter(version string) string {
	head := strings.TrimRightFunc(version, unicode.IsDigit)
	if number, err := strconv.Atoi(version[len(head):]); err == nil {
		return head + strconv.Itoa(number+1)
	}
	return version + "-2"
}

func numberedInHeldList(app core.App, line sharedListAsked) string {
	// dropped error: a list that can't be read says nothing of whose a number is, and the review asks again
	held, _ := readHeldSharedList(app, time.Now())
	if held == nil {
		return ""
	}
	entries := make([]sharedListEntry, 0, len(held.entries))
	for _, entry := range held.entries {
		entries = append(entries, *entry)
	}
	return line.numberedAlready(nil, entries)
}

// checkSubmission looks the file through as the review's machine does (`leafen share check`), keeping nothing of what it read.
func checkSubmission(ctx context.Context, app core.App, gift takeLinkGift, line sharedListAsked) (shareCheck, error) {
	select {
	case submissionTurn <- struct{}{}:
		defer func() { <-submissionTurn }()
	case <-ctx.Done():
		return shareCheck{}, ctx.Err()
	}
	file, err := openTakeLinkFile(app, gift)
	if err != nil {
		return shareCheck{}, err
	}
	defer file.Close()
	folder, err := os.MkdirTemp("", "leafen-share-check-")
	if err != nil {
		return shareCheck{}, err
	}
	defer os.RemoveAll(folder)
	return checkSharedFile(ctx, file.Name(), folder, &line, nil, "", "")
}

type submissionProblem struct {
	code string
	said meant.Line
}

// submissionProblemsOf tells what the check found, one line for each kind of it in a part.
func submissionProblemsOf(report shareCheck, about bringin.About) []submissionProblem {
	type kind struct {
		rule string
		part int
	}
	kinds, found := []kind{}, map[kind][]shareFinding{}
	for _, each := range report.Findings {
		of := kind{each.Rule, each.Part}
		if !slices.Contains(kinds, of) {
			kinds = append(kinds, of)
		}
		found[of] = append(found[of], each)
	}
	problems := []submissionProblem{}
	for _, of := range kinds[:min(len(kinds), submissionProblems)] {
		title := about.Title
		if at := slices.IndexFunc(about.Parts, func(part bringin.Part) bool { return part.N == of.part }); at >= 0 {
			title = about.Parts[at].Title
		}
		part, count := meant.Name(title), len(found[of])
		files := func() meant.Value {
			return submissionNames(found[of], func(each shareFinding) string { return path.Base(each.Where) })
		}
		quotes := func() meant.Value {
			return submissionNames(found[of], func(each shareFinding) string { return each.Quote })
		}
		said := meant.SubmissionUnread(part)
		switch of.rule {
		case shareFoundKind:
			said = meant.SubmissionKind(part)
		case shareFoundSends:
			said = meant.SubmissionSends(count, part)
		case shareFoundOutside:
			said = meant.SubmissionOutside(count, part, quotes())
		case shareFoundRuns:
			said = meant.SubmissionRuns(count, part, files())
		case shareFoundMacro:
			said = meant.SubmissionMacro(count, part, files())
		case shareFoundPacked:
			said = meant.SubmissionPacked(count, part, files())
		case shareFoundUnlisted:
			said = meant.SubmissionUnlisted(part)
		}
		problems = append(problems, submissionProblem{of.rule, said})
	}
	return problems
}

func submissionNames(found []shareFinding, name func(shareFinding) string) meant.Value {
	names := []string{}
	for _, each := range found {
		if called := name(each); !slices.Contains(names, called) {
			names = append(names, called)
		}
	}
	if len(names) > submissionWhatMost {
		return meant.Said(meant.AndMore(len(names)-submissionWhatMost, meant.Names(names[:submissionWhatMost])))
	}
	return meant.Names(names)
}

// submissionFiles are the words of what is put in their repository
// (repository/) and in the list's (list/): the line without pictures, which the
// window that has them adds. inside is what is in the file (share_readme.go).
func submissionFiles(gift takeLinkGift, line sharedListAsked, words, inside string) ([]takeLinkSubmissionText, error) {
	encoded, err := json.MarshalIndent(line, "", "  ")
	if err != nil {
		return nil, err
	}
	title, words := strings.TrimSpace(gift.About.Title), strings.TrimSpace(words)
	owner, _, _ := strings.Cut(line.Repo, "/")
	address := line.address()
	readme := fmt.Sprintf(`# %s

%s

%s
## Bring it into your Leafen

Paste this link into **Import from a link** on your Leafen's start screen:

%s

Or download [%s](%s) and drop it there.

The file asked for in Leafen's list has this SHA-256:

%s

## Try asking

To an agent connected to your Leafen, once it is in:

%s
## License

[%s](LICENSE)
`, title, words, inside, "    "+address, line.File, address, "    "+line.SHA256, submissionAsks(gift.About), line.License)
	license, err := submissionLicense(line.License, owner, time.Now().Year())
	if err != nil {
		return nil, err
	}
	pull := fmt.Sprintf(`Add %s to the shared list

%s

- File: %s
- SHA-256: %s
- For: %s
- License: %s

This is for the file with that SHA-256 alone. A changed one needs another request.
`, title, words, address, line.SHA256, line.Uses[0], line.License)
	return []takeLinkSubmissionText{
		{Path: "repository/README.md", Text: readme},
		{Path: "repository/LICENSE", Text: license},
		{Path: "list/shared.json", Text: string(encoded) + "\n"},
		{Path: "list/pull-request.md", Text: pull},
	}, nil
}

// submissionAsks are things to ask an agent for, by what is in it. They name
// nothing of the file, whose words would be read as the asker's own.
func submissionAsks(about bringin.About) string {
	asks := []string{"Look at what came in and tell me what each part of it is for."}
	for _, one := range []struct{ of, ask string }{
		{"databases", "Add three made-up entries, so that I see how it is used, and tell me which they are."},
		{"pages", "Change the words in it to fit what I do. Ask me first what that is."},
		{"channels", "Tell me what each list and canvas of this channel is for, and whom I should add to it."},
		{"folders", "Copy these files for this month, and leave the ones that came as they are."},
		{"automations", "Tell me what each automation does, and what starts it."},
		{"workflows", "Tell me what each workflow does, and what starts it."},
	} {
		if slices.ContainsFunc(about.Parts, func(part bringin.Part) bool {
			return slices.ContainsFunc(part.Holds.Counts, func(count bringin.Count) bool { return count.Of == one.of && count.N > 0 })
		}) {
			asks = append(asks, one.ask)
		}
	}
	return "- " + strings.Join(asks, "\n- ") + "\n"
}

// submissionLicense is a license's words, by whom and since when where it says; the name of one whose words aren't here, and where they are.
func submissionLicense(name, owner string, year int) (string, error) {
	text, err := submissionLicenses.ReadFile("submissionlicenses/" + name + ".txt")
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Sprintf("SPDX-License-Identifier: %s\n\nPut the words of the license here: https://spdx.org/licenses/%s.html\n", name, name), nil
	}
	if err != nil {
		return "", err
	}
	words := strings.NewReplacer("<year>", strconv.Itoa(year), "<copyright holders>", owner).Replace(string(text))
	return strings.TrimRight(words, "\n") + "\n", nil
}
