package drive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/drive/v3"
)

// NoticesTool is the tool that reads the person's notices in the drive,
// which the server's own inbox tool names to an agent that looked there
// first (app.Service.NoticesTool).
const NoticesTool = "drive-list-inbox"

// reviewTools are the drive's tools on what happens around a file: its
// activity, the person's notices of it, the requests for access to it and
// the approvals asked on it.
// Granting a request for access waits for the person's yes, as sharing does
// (tools.go).
func reviewTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-get-activity-dashboard", Title: "See who viewed a file", Reads: true,
			Description: "Answers a file's activity dashboard in Leafen Drive, as those who may edit it see it: who viewed it and when last, how many different people did each " +
				"day, how many comments and replies came each day, and whether the person's own views show (you). People may keep their views out of it.",
			Input: schema(map[string]any{"fileId": text("The file's id."), "utcOffset": number("The days' clock: minutes east of UTC, 540 for Korea.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					FileID    string
					UTCOffset json.Number
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{}
				set(query, "utcOffset", in.UTCOffset.String())
				return toolRequest(ctx, http.MethodGet, strings.Replace(v3.ViewHistoryPath, "{fileId}", url.PathEscape(in.FileID), 1), query, nil, "")
			},
		},
		{
			Name: "drive-list-activity", Title: "List what happened to files", Reads: true,
			Description: "Lists what happened in Leafen Drive, newest first: who made, edited, renamed, moved, shared, commented on " +
				"or trashed what. fileId keeps to one file, or to everything in a folder with inFolder true (fileId root is My " +
				"Drive); without it, everything the person may see. since and until keep to a span, actions to some kinds: DELETE " +
				"is trashing and deleting for good. An item deleted for good shows in the folder or the drive it was in, and to " +
				"whoever deleted it. A page may hold fewer than asked and still have a nextPageToken: more follows.",
			Input: schema(map[string]any{
				"fileId":   text("A file, or a folder with inFolder."),
				"inFolder": boolean("Everything inside the folder fileId names, not the folder itself."),
				"since":    text("Only what happened at or after this RFC 3339 time, such as 2026-12-13T00:00:00+09:00."),
				"until":    text("Only what happened at or before this RFC 3339 time."),
				"actions": map[string]any{"type": "array", "description": "Only these kinds of action.", "items": map[string]any{"type": "string",
					"enum": []string{"CREATE", "EDIT", "MOVE", "RENAME", "DELETE", "RESTORE", "PERMISSION_CHANGE", "COMMENT"}}},
				"pageToken": text("The nextPageToken of the answer before."),
			}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					FileID, PageToken, Since, Until string
					InFolder                        bool
					Actions                         []string
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				body := map[string]any{"pageSize": 50}
				switch {
				case in.FileID != "" && in.InFolder:
					body["ancestorName"] = "items/" + in.FileID
				case in.FileID != "":
					body["itemName"] = "items/" + in.FileID
				default:
					body["leafenEverywhere"] = true
				}
				if in.PageToken != "" {
					body["pageToken"] = in.PageToken
				}
				// The Activity API's filter, its times in milliseconds since
				// 1970 as it takes them, so a time given in any zone is one moment.
				filter := []string{}
				for _, bound := range []struct{ name, at, sign string }{{"since", in.Since, ">="}, {"until", in.Until, "<="}} {
					if bound.at == "" {
						continue
					}
					at, err := time.Parse(time.RFC3339, bound.at)
					if err != nil {
						return nil, fmt.Errorf("give %s as an RFC 3339 time, such as 2026-12-13T00:00:00+09:00", bound.name)
					}
					filter = append(filter, fmt.Sprintf("time %s %d", bound.sign, at.UnixMilli()))
				}
				if len(in.Actions) > 0 {
					filter = append(filter, "detail.action_detail_case:("+strings.Join(in.Actions, " ")+")")
				}
				if len(filter) > 0 {
					body["filter"] = strings.Join(filter, " AND ")
				}
				return toolRequest(ctx, http.MethodPost, v3.ActivityRoot+"activity:query", url.Values{}, body, "")
			},
		},
		{
			Name: NoticesTool, Title: "List what waits for the person", Reads: true,
			Description: "Lists the person's notices in Leafen Drive, newest first. The first page starts with every request still " +
				"open for them, however old: for access to their items (answer one with drive-list-access-requests on its file, " +
				"then drive-answer-access-request) and for their approval (drive-answer-approval). Then what was shared with " +
				"them and how the approvals they asked went. Pass nextPageToken back as pageToken for more.",
			Input: schema(map[string]any{"pageToken": text("The nextPageToken of the answer before.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				// Each notice carries its file whole: a short page keeps the
				// answer within what an agent reads at once.
				query := url.Values{"pageSize": {"10"}}
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, http.MethodGet, v3.Root+"inbox", query, nil, "")
			},
		},
		{
			Name: "drive-list-access-requests", Title: "List requests for access to a file", Reads: true,
			Description: "Lists the requests people made for access to a file or folder in Leafen Drive the person may share: who " +
				"asked, for what role, with what words, and each request's id for drive-answer-access-request. Which files " +
				"have one open: drive-list-inbox.",
			Input: schema(map[string]any{"fileId": text("The file's or folder's id.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, http.MethodGet, v3.Root+"files/"+url.PathEscape(id)+"/accessproposals", url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-request-access", Title: "Ask for access to a file",
			Description: "Asks a file's or folder's owner in Leafen Drive for access the person doesn't have yet — as a reader, " +
				"commenter or writer — with words if given; the owner is told and answers it.",
			Input: schema(map[string]any{
				"fileId":  text("The file's or folder's id, as its link has it."),
				"role":    map[string]any{"type": "string", "enum": []string{"reader", "commenter", "writer"}, "description": "The access asked for; reader by default."},
				"message": text("Words to the owner."),
			}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, Role, Message string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" {
					return nil, errors.New("give fileId, the file's id")
				}
				body := map[string]any{}
				if in.Role != "" {
					body["role"] = in.Role
				}
				if in.Message != "" {
					body["message"] = in.Message
				}
				return toolRequest(ctx, http.MethodPost, v3.Root+"files/"+url.PathEscape(in.FileID)+"/accessproposals", url.Values{}, body, "")
			},
		},
		{
			Name: "drive-answer-access-request", Title: "Grant or deny a request for access", RouteAsks: true,
			Description: "Answers a request for access to a file or folder in Leafen Drive: accept grants the role asked, or role " +
				"instead; deny turns it down. The person who asked is told.",
			Input: schema(map[string]any{
				"fileId":     text("The file's or folder's id."),
				"proposalId": text("The request's id, from drive-list-access-requests."),
				"action":     map[string]any{"type": "string", "enum": []string{"accept", "deny"}, "description": "Grant it, or turn it down."},
				"role":       map[string]any{"type": "string", "enum": []string{"reader", "commenter", "writer"}, "description": "With accept: the role to grant instead of the one asked."},
			}, "fileId", "proposalId", "action"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, ProposalID, Action, Role string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || in.ProposalID == "" {
					return nil, errors.New("give fileId and proposalId")
				}
				body := map[string]any{"action": strings.ToUpper(in.Action)}
				if in.Role != "" {
					body["role"] = []string{in.Role}
				}
				return toolRequest(ctx, http.MethodPost, v3.Root+"files/"+url.PathEscape(in.FileID)+"/accessproposals/"+url.PathEscape(in.ProposalID)+":resolve",
					url.Values{}, body, "")
			},
		},
		{
			Name: "drive-list-approvals", Title: "List a file's approvals", Reads: true,
			Description: "Lists the approvals asked on a file in Leafen Drive: who asked whom, their answers, the due time and " +
				"whether each is in progress, approved, declined or canceled, with ids for drive-answer-approval. Pass nextPageToken " +
				"back as pageToken for more.",
			Input: schema(map[string]any{"fileId": text("The file's id."), "pageToken": text("The nextPageToken of the answer before.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, token, err := filePage(arguments)
				if err != nil {
					return nil, err
				}
				query := url.Values{}
				set(query, "pageToken", token)
				return toolRequest(ctx, http.MethodGet, v3.Root+"files/"+url.PathEscape(id)+"/approvals", query, nil, "")
			},
		},
		{
			Name: "drive-request-approval", Title: "Ask people to approve a file",
			Description: "Asks people in Leafen Drive to approve a file (reviewerEmails; drive-find-people finds their ids and addresses by " +
				"name), with words and a due time if given; lockFile keeps it from changing while they review. Each reviewer " +
				"has to be able to open the file.",
			Input: schema(map[string]any{
				"fileId":         text("The file's id."),
				"reviewerEmails": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "The reviewers' email addresses, or their ids from drive-find-people."},
				"message":        text("Words to them."),
				"dueTime":        text("When it is due, as an RFC 3339 time."),
				"lockFile":       boolean("Lock the file while it is reviewed."),
			}, "fileId", "reviewerEmails"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					FileID, Message, DueTime string
					ReviewerEmails           []string
					LockFile                 bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || len(in.ReviewerEmails) == 0 {
					return nil, errors.New("give fileId and at least one of reviewerEmails")
				}
				body := map[string]any{"reviewerEmails": in.ReviewerEmails, "lockFile": in.LockFile}
				if in.Message != "" {
					body["message"] = in.Message
				}
				if in.DueTime != "" {
					body["dueTime"] = in.DueTime
				}
				return toolRequest(ctx, http.MethodPost, v3.Root+"files/"+url.PathEscape(in.FileID)+"/approvals:start", url.Values{}, body, "")
			},
		},
		{
			Name: "drive-answer-approval", Title: "Approve, decline or cancel an approval", RouteAsks: true,
			Description: "Answers an approval on a file in Leafen Drive: approve or decline it as one of its reviewers, cancel one " +
				"the person asked, or comment on it, with words if given.",
			Input: schema(map[string]any{
				"fileId":     text("The file's id."),
				"approvalId": text("The approval's id, from drive-list-approvals."),
				"action":     map[string]any{"type": "string", "enum": []string{"approve", "decline", "cancel", "comment"}, "description": "What to do."},
				"message":    text("Words with it."),
			}, "fileId", "approvalId", "action"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, ApprovalID, Action, Message string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || in.ApprovalID == "" || in.Action == "" {
					return nil, errors.New("give fileId, approvalId and action")
				}
				body := map[string]any{}
				if in.Message != "" {
					body["message"] = in.Message
				}
				return toolRequest(ctx, http.MethodPost, v3.Root+"files/"+url.PathEscape(in.FileID)+"/approvals/"+url.PathEscape(in.ApprovalID)+":"+in.Action,
					url.Values{}, body, "")
			},
		},
	}
}
