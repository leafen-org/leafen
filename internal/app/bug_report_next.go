package app

import (
	"strings"

	"leafen.org/leafen/internal/bugreport"
)

// bugReportNext says what the agent does with the draft; unsaid are the apps
// its words name that nothing public is told of (bugReportSubject.unsaid).
func bugReportNext(draft bugreport.Draft, subject bugReportSubject, unsaid []string, administers bool) string {
	steps := []string{}
	switch {
	case subject.several:
		return "More than one app installed here is called that: ask the person which of apps it is, and call this again with its app. Post nothing yet."
	case subject.of == nil && len(subject.choose) > 0:
		steps = append(steps, "If the problem is in an installed app (apps) and not in Leafen itself, call this again naming it in app: its report doesn't go to Leafen.")
	case subject.of != nil && !subject.known && len(subject.choose) > 0:
		steps = append(steps, "No app this connection reaches is called that: if it is one of apps, call this again with its app.")
	}
	if len(unsaid) > 0 {
		steps = append(steps, "The report names "+strings.Join(unsaid, ", ")+", installed here from no known repository, perhaps the company's own, and it would be posted in public. "+
			"If the problem is in it, call this again naming it in app. If not, take the name out and call this again; go on only where the word means something else.")
	}
	if draft.Licensed != nil {
		steps = append(steps, "This server holds Leafen's commercial license: ask the person whether to send the report privately, by mail to "+
			draft.Licensed.Mail+" with the license number (the subject in licensed), or as a public issue below whose link they then mail there with the number. "+
			"By mail their own data may stay; company data (page content, names, addresses, personal data in logs) goes only by mail, never into a public issue.")
	}
	if len(draft.Personal) > 0 {
		steps = append(steps, "Replace with made-up data what looks like "+strings.Join(draft.Personal, ", ")+", then call this again.")
	}
	if len(draft.Missing) > 0 {
		steps = append(steps, "Ask the person, one thing at a time, for what is missing: "+strings.Join(draft.Missing, ", ")+".")
	}
	if draft.Repository == "" {
		steps = append(steps, bugReportToAdministrator(administers))
	} else {
		steps = append(steps, bugReportToRepository(draft, subject)...)
	}
	steps = append(steps, "If they say no, drop it and don't offer this report again.")
	return strings.Join(steps, " ")
}

// bugReportToRepository is how a report goes to the repository it is for.
func bugReportToRepository(draft bugreport.Draft, subject bugReportSubject) []string {
	steps := []string{}
	if !subject.place.leafens() {
		steps = append(steps, "This report is of an installed app and goes to that app's repository, "+draft.Repository+", not to Leafen's.")
	}
	if len(draft.Similar) > 0 {
		steps = append(steps, "Look at the similar issues with the person: if one is the same problem, suggest adding to it (a comment with what is new) instead of a new issue.")
	} else if draft.SimilarSearch != "" {
		steps = append(steps, "Before a new issue, look through similarSearch for the same symptom.")
	}
	steps = append(steps,
		"Show the person first which repository it goes to, "+draft.Repository+", then the title and body as they would be posted, in full, and ask whether to post it. Post nothing before their yes.",
		"On their yes: with a GitHub login (gh), run gh issue create --repo "+draft.Repository+" with the title and the body as it is; "+
			"without one, give them newIssueUrl to check and submit themselves.")
	if len(draft.NotInLink) > 0 {
		steps = append(steps, "The link leaves out "+strings.Join(draft.NotInLink, ", ")+": they paste it from the body into the form.")
	}
	if !subject.place.leafens() {
		steps = append(steps, "If GitHub opens a form of that repository's instead, the words go into it from the body. "+
			"If they have no GitHub account, or the repository can't be opened or takes no issues, post it nowhere else: the person tells the administrator who installed the app.")
	}
	return steps
}

// bugReportToAdministrator is how a report goes whose app's repository isn't
// known: nowhere public, but to who installed the app, and from them to its maker.
func bugReportToAdministrator(administers bool) string {
	step := "Where this app's source is isn't known here, so post the report nowhere public: not in Leafen's repository, and not in one you find. " +
		"Show the person the title and body in full"
	if administers {
		return step + ". They administer this server: on their yes, they send it to the app's maker, or whoever gave them the app (maker and makerUrl in app are the app's own words)."
	}
	return step + ", and on their yes have them give it to this server's administrator, who installed the app."
}
