package drive

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"

	"leafen.org/leafen/internal/agenttools"
	v3 "leafen.org/leafen/internal/drive/v3"
)

// complianceTools are the parts of the admin console that keep the
// organization's files in and from going for good: the data protection rules
// with their detectors, alerts and log, the retention rules, and the legal
// matters with their holds, searches and exports. Each is a request to the
// console's own routes, which answer the server's administrators alone.
func complianceTools() []agenttools.Tool {
	return slices.Concat(protectionTools(), trustTools(), vaultTools())
}

// sentAs is a request that puts a tool's arguments in the body as the
// contract's record T takes them (asGiven): to where they make something
// (made, a contract's route), or, with id, over the one it names (each, the
// route with its id last); with no such route, nothing is named by an id.
func sentAs[T any](ctx context.Context, made, each string, arguments json.RawMessage, leftOut ...string) (*http.Request, error) {
	given := map[string]json.RawMessage{}
	if err := decode(arguments, &given); err != nil {
		return nil, err
	}
	var id string
	_ = json.Unmarshal(given["id"], &id)
	for _, name := range append(leftOut, "id") {
		delete(given, name)
	}
	rest, err := json.Marshal(given)
	if err != nil {
		return nil, err
	}
	var record T
	if err := decodeRecord(rest, &record); err != nil {
		return nil, err
	}
	body := asGiven{record, rest}
	switch {
	case id == "":
		return toolRequest(ctx, http.MethodPost, made, url.Values{}, body, "")
	case each == "":
		return nil, errors.New("give no id: this makes a new one")
	}
	return toolRequest(ctx, http.MethodPut, routed(each, id), url.Values{}, body, "")
}

func object(about string, properties map[string]any) map[string]any {
	return map[string]any{"type": "object", "description": about, "properties": properties}
}

func texts(about string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": about}
}

func oneOf(about string, words ...string) map[string]any {
	return map[string]any{"type": "string", "enum": words, "description": about}
}

func protectionTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-list-protection-rules", Title: "List the data protection rules", Reads: true,
			Description: "Lists the data protection rules of Leafen Drive's admin console, each with its scope, its condition, what it does to the files it finds and how " +
				"many it finds something in now, with the names of the data types a condition can look for. For the server's administrators.",
			Request: func(ctx context.Context, _ json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, protectionRulesListHTTPMethod, protectionRulesListPath, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-save-protection-rule", Title: "Make or change a data protection rule", RouteAsks: true,
			Description: "Makes a data protection rule, or, with id, writes the whole of one. contentCondition is written as Google's Policy API writes it: " +
				"`all_content.matches_dlp_detector('KOREA_RRN', google.privacy.dlp.v2.Likelihood.LIKELY, {minimum_match_count: 1})`, `body.contains('…')`, " +
				"`title.ends_with('…')`, `body.matches_regex_detector('DETECTOR_ID')`, `body.matches_word_list('DETECTOR_ID')`, `file_extension.equals('xlsx')`, " +
				"`file_type.matches_mime_types(['spreadsheet','pdf'])`, `label.is('LABEL_ID/FIELD_ID/CHOICE_ID')`, joined by && and ||, denied by !; empty for every file. " +
				"A rule looks at every file in its scope at once. For the server's administrators.",
			Input: schema(map[string]any{"id": text("The rule to change; leave out to make one."), "displayName": text("Its name."), "description": text("What it is for."),
				"state": oneOf("Whether it runs; ACTIVE by default.", "ACTIVE", "INACTIVE"), "contentCondition": text("What it looks for."),
				"scope": object("Where it holds: everyone true, or units and groups, with those left out.", map[string]any{"everyone": boolean("The whole organization."),
					"orgUnitIds": texts("Org units' ids."), "groupIds": texts("Company groups' ids."), "exceptOrgUnitIds": texts("Units left out."), "exceptGroupIds": texts("Groups left out.")}),
				"action": object("What it does.", map[string]any{"type": oneOf("blockAccess keeps it from people outside; warnUser asks before it is shared outside; restrictCopyPrintDownload keeps it "+
					"from being downloaded, copied and printed; applyLabels labels it; auditOnly only logs.", "blockAccess", "warnUser", "restrictCopyPrintDownload", "applyLabels", "auditOnly"),
					"scope": oneOf("Whom restrictCopyPrintDownload is for.", "VIEWERS_AND_COMMENTERS", "ALL_COLLABORATORS"),
					"sharing": object("For blockAccess, whom it may be shared with instead of everyone inside.", map[string]any{"mode": oneOf("ALLOW only these, or DENY these.", "ALLOW", "DENY"),
						"orgUnitIds": texts("Org units' ids."), "groupIds": texts("Company groups' ids."), "domains": texts("Mail domains.")}),
					"labels": map[string]any{"type": "array", "description": "For applyLabels, the options to put on.", "items": object("An option of a label's list.",
						map[string]any{"labelId": text("The label's id."), "fieldId": text("The list's id."), "choiceId": text("The option's id.")})},
					"allowUserOverride": boolean("Whether people may change those labels.")}),
				"severity": oneOf("How grave it is.", "LOW", "MEDIUM", "HIGH"),
				"alerts": object("Who hears of it.", map[string]any{"alertCenter": boolean("Lists it in the alert center."), "everyAdministrator": boolean("Tells every administrator."),
					"userIds": texts("Others to tell.")})}, "displayName", "scope", "action"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return sentAs[protectionRuleWire](ctx, protectionRulesCreatePath, protectionRulesUpdatePath, arguments)
			},
		},
		{
			Name: "drive-delete-protection-rule", Title: "Delete a data protection rule", RouteAsks: true,
			Description: "Deletes a data protection rule: what it kept from being shared or downloaded no longer is, and the labels it put on go. For the server's administrators.",
			Input:       schema(map[string]any{"id": text("The rule's id.")}, "id"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return deleteFrom(ctx, protectionRulesDeletePath, arguments)
			},
		},
		{
			Name: "drive-list-detectors", Title: "List the organization's detectors", Reads: true,
			Description: "Lists the regular expressions and word lists of the organization's own that data protection rules look for. For the server's administrators.",
			Request: func(ctx context.Context, _ json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, protectionDetectorsListHTTPMethod, protectionDetectorsListPath, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-save-detector", Title: "Make or change a detector", RouteAsks: true,
			Description: "Makes a detector for the data protection rules, or, with id, writes the whole of one: a regular expression in RE2's words, or a list of words. " +
				"Every file is looked at again for the rules that use it. For the server's administrators.",
			Input: schema(map[string]any{"id": text("The detector to change; leave out to make one."), "displayName": text("Its name."), "description": text("What it is for."),
				"regularExpression": text("A regular expression."), "words": texts("Or the words to look for, each of two characters or more.")}, "displayName"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return sentAs[protectionDetector](ctx, protectionDetectorsCreatePath, protectionDetectorsUpdatePath, arguments)
			},
		},
		{
			Name: "drive-delete-detector", Title: "Delete a detector", RouteAsks: true,
			Description: "Deletes a detector no data protection rule uses. For the server's administrators.",
			Input:       schema(map[string]any{"id": text("The detector's id.")}, "id"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return deleteFrom(ctx, protectionDetectorsDeletePath, arguments)
			},
		},
		{
			Name: "drive-list-alerts", Title: "List the alert center's alerts", Reads: true,
			Description: "Lists what the data protection rules raised alerts of, the newest first: the rule, the file, who changed or shared it, and how far it is looked into. " +
				"For the server's administrators.",
			Input: schema(map[string]any{"status": oneOf("Only those of one status.", "NOT_STARTED", "IN_PROGRESS", "CLOSED"), "pageToken": text("The nextPageToken of the page before.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Status, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{}
				set(query, "status", in.Status)
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, alertsListHTTPMethod, alertsListPath, query, nil, "")
			},
		},
		{
			Name: "drive-list-rules-log", Title: "List what the data protection rules did", Reads: true,
			Description: "Lists the rule log events, the newest first: which data protection rule found what in which file (content_matched, content_unmatched), and what it kept " +
				"someone from or warned them of (action_complete, with outcome BLOCKED, WARNED or SHARED). For the server's administrators.",
			Input: schema(map[string]any{"ruleId": text("Only one rule's."), "eventName": text("Only one event's."), "startTime": text("From when, an RFC 3339 time."),
				"endTime": text("Until when, an RFC 3339 time."), "pageToken": text("The nextPageToken of the page before.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ RuleID, EventName, StartTime, EndTime, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{"maxResults": {"100"}}
				if in.RuleID != "" {
					set(query, "filters", "rule_id=="+in.RuleID)
				}
				for name, value := range map[string]string{"eventName": in.EventName, "startTime": in.StartTime, "endTime": in.EndTime, "pageToken": in.PageToken} {
					set(query, name, value)
				}
				return toolRequest(ctx, activitiesListHTTPMethod, routed(v3.RulesLogPath, "all"), query, nil, "")
			},
		},
	}
}

func vaultTools() []agenttools.Tool {
	// ofMatter is the matter's id, taken out of the arguments.
	ofMatter := func(arguments json.RawMessage) (matter string, rest json.RawMessage, err error) {
		in := map[string]any{}
		if err := decode(arguments, &in); err != nil {
			return "", nil, err
		}
		id, _ := in["matterId"].(string)
		if id == "" {
			return "", nil, errors.New("give matterId")
		}
		delete(in, "matterId")
		rest, err = json.Marshal(in)
		return id, rest, err
	}
	matterID := map[string]any{"matterId": text("The matter's id (drive-list-matters).")}
	with := func(more map[string]any) map[string]any {
		all := maps.Clone(matterID)
		maps.Copy(all, more)
		return all
	}
	search := object("What to search for.", map[string]any{"method": oneOf("Whose files.", "ACCOUNT", "ORG_UNIT", "SHARED_DRIVE"),
		"dataScope":   oneOf("All data, or only what the matter's holds keep.", "ALL_DATA", "HELD_DATA"),
		"accountInfo": object("For ACCOUNT.", map[string]any{"emails": texts("The people's addresses or ids.")}), "orgUnitInfo": object("For ORG_UNIT.", map[string]any{"orgUnitId": text("The unit's id.")}),
		"sharedDriveInfo": object("For SHARED_DRIVE.", map[string]any{"sharedDriveIds": texts("The shared drives' ids.")}),
		"terms":           text("Words of a name or text, with title:, type: and owner:, denied by a - before."), "startTime": text("Changed from then, an RFC 3339 time."), "endTime": text("Changed before then."),
		"driveOptions": object("", map[string]any{"sharedDrivesOption": oneOf("Whether with the shared drives they are members of.", "INCLUDED", "NOT_INCLUDED"),
			"versionDate": text("For an export: each file as it was then.")})})
	return []agenttools.Tool{
		{
			Name: "drive-list-retention-rules", Title: "List the retention rules", Reads: true,
			Description: "Lists the retention rules of Leafen Drive's admin console: whose files each keeps from going for good, for how many days from when, and what then. " +
				"For the server's administrators.",
			Request: func(ctx context.Context, _ json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, retentionRulesListHTTPMethod, retentionRulesListPath, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-save-retention-rule", Title: "Make or change a retention rule", RouteAsks: true,
			Description: "Makes a retention rule, or, with id, writes the whole of one. Without retentionDays files are kept without end. What is past the days of every rule that " +
				"keeps it goes for good once people delete it, and with purgeAll is deleted though no one did. For the server's administrators.",
			Input: schema(map[string]any{"id": text("The rule to change; leave out to make one."), "scope": oneOf("Whose files.", "DEFAULT", "ORG_UNIT", "ALL_SHARED_DRIVES", "SHARED_DRIVES"),
				"orgUnitId": text("For ORG_UNIT, the unit."), "sharedDriveIds": texts("For SHARED_DRIVES, which."), "includeSharedDrives": boolean("For ORG_UNIT, the files of the shared drives its people are members of, too."),
				"labelCondition": text("Only files with a label: label.is('LABEL_ID')."), "retentionDays": number("For how many days."),
				"startOfPeriod": oneOf("From when.", "MODIFIED", "CREATED", "TRASHED", "LABEL"), "labelDateField": text("For LABEL, the date, as LABEL_ID/FIELD_ID."),
				"purgeAll": boolean("Whether files are deleted once the days are over though no one deleted them.")}, "scope"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return sentAs[retentionRuleWire](ctx, retentionRulesCreatePath, retentionRulesUpdatePath, arguments)
			},
		},
		{
			Name: "drive-delete-retention-rule", Title: "Delete a retention rule", RouteAsks: true,
			Description: "Deletes a retention rule: what nothing else keeps may be gone for good at once. For the server's administrators.",
			Input:       schema(map[string]any{"id": text("The rule's id.")}, "id"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return deleteFrom(ctx, retentionRulesDeletePath, arguments)
			},
		},
		{
			Name: "drive-list-matters", Title: "List the legal matters", Reads: true,
			Description: "Lists the legal matters of Leafen Drive's admin console, or with matterId one's holds, saved searches or exports (what). For the server's administrators.",
			Input: schema(with(map[string]any{"state": oneOf("Only those of one state; all but deleted ones by default.", "OPEN", "CLOSED", "DELETED"),
				"what": oneOf("What of the matter to list.", "holds", "savedQueries", "exports")})),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ MatterID, State, What string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{}
				if in.MatterID == "" {
					set(query, "state", in.State)
					return toolRequest(ctx, mattersListHTTPMethod, mattersListPath, query, nil, "")
				}
				if in.What == "" {
					return toolRequest(ctx, mattersGetHTTPMethod, routed(mattersGetPath, in.MatterID), query, nil, "")
				}
				listed, ok := map[string]string{"holds": holdsListPath, "savedQueries": savedQueriesListPath, "exports": exportsListPath}[in.What]
				if !ok {
					return nil, errors.New("give what as holds, savedQueries or exports")
				}
				return toolRequest(ctx, http.MethodGet, routed(listed, in.MatterID), query, nil, "")
			},
		},
		{
			Name: "drive-save-matter", Title: "Make or change a legal matter",
			Description: "Makes a legal matter, or, with id, writes its name and description. For the server's administrators.",
			Input:       schema(map[string]any{"id": text("The matter to change; leave out to make one."), "name": text("Its name."), "description": text("What it is about.")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return sentAs[matterChangeWire](ctx, mattersCreatePath, mattersUpdatePath, arguments)
			},
		},
		{
			Name: "drive-turn-matter", Title: "Close, reopen, delete or restore a matter", RouteAsks: true,
			Description: "Closes a legal matter that has no holds left, reopens a closed one, deletes a closed one, or brings a deleted one back within thirty days. For the " +
				"server's administrators.",
			Input: schema(with(map[string]any{"to": oneOf("What to do.", "close", "reopen", "delete", "undelete")}), "matterId", "to"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ MatterID, To string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.To == "delete" {
					return toolRequest(ctx, mattersDeleteHTTPMethod, routed(mattersDeletePath, in.MatterID), url.Values{}, nil, "")
				}
				turned, ok := map[string]string{"close": mattersClosePath, "reopen": mattersReopenPath, "undelete": mattersUndeletePath}[in.To]
				if !ok {
					return nil, errors.New("give to as close, reopen, delete or undelete")
				}
				// Turning a matter takes nothing, as an empty object.
				return toolRequest(ctx, http.MethodPost, routed(turned, in.MatterID), url.Values{}, struct{}{}, "")
			},
		},
		{
			Name: "drive-save-hold", Title: "Place or change a hold", RouteAsks: true,
			Description: "Places a hold of a legal matter on people's files, or on a unit's, or, with id, writes the whole of one: while it stands nothing of theirs goes for good, nor " +
				"can their accounts be deleted. For the server's administrators.",
			Input: schema(with(map[string]any{"id": text("The hold to change; leave out to place one."), "name": text("Its name."),
				"accounts": map[string]any{"type": "array", "description": "The people it names.", "items": object("A person.", map[string]any{"email": text("Their address."), "accountId": text("Or their id.")})},
				"orgUnit":  object("Or the unit.", map[string]any{"orgUnitId": text("The unit's id.")}),
				"query":    object("", map[string]any{"driveQuery": object("", map[string]any{"includeSharedDriveFiles": boolean("The files of the shared drives they are members of, too.")})})}),
				"matterId", "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				matter, rest, err := ofMatter(arguments)
				if err != nil {
					return nil, err
				}
				return sentAs[holdOut](ctx, routed(holdsCreatePath, matter), routed(holdsUpdatePath, matter), rest)
			},
		},
		{
			Name: "drive-delete-hold", Title: "Take a hold off", RouteAsks: true,
			Description: "Takes a hold of a legal matter off: what nothing else keeps may be gone for good. For the server's administrators.",
			Input:       schema(with(map[string]any{"id": text("The hold's id.")}), "matterId", "id"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				matter, rest, err := ofMatter(arguments)
				if err != nil {
					return nil, err
				}
				return deleteFrom(ctx, routed(holdsDeletePath, matter), rest)
			},
		},
		{
			Name: "drive-search-matter", Title: "Search for a legal matter", Reads: true,
			Description: "Finds people's files for a legal matter wherever they are, those deleted for good too while they are kept, fifty at a time with how many there are. " +
				"The search stands in the administrators' log. For the server's administrators.",
			Input: schema(with(map[string]any{"query": search, "pageToken": text("The nextPageToken of the page before.")}), "matterId", "query"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				matter, rest, err := ofMatter(arguments)
				if err != nil {
					return nil, err
				}
				return sentAs[matterSearchWire](ctx, routed(mattersSearchPath, matter), "", rest)
			},
		},
		{
			Name: "drive-export-matter", Title: "Export what a matter's search finds", RouteAsks: true,
			Description: "Exports the files a legal matter's search finds, as they are or as they were at driveOptions.versionDate, with a list of them, kept for fifteen days: it is " +
				"downloaded from the matter's page in the admin console. For the server's administrators.",
			Input: schema(with(map[string]any{"name": text("The export's name."), "query": search}), "matterId", "name", "query"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				matter, rest, err := ofMatter(arguments)
				if err != nil {
					return nil, err
				}
				return sentAs[namedQueryWire](ctx, routed(exportsCreatePath, matter), "", rest)
			},
		},
	}
}
