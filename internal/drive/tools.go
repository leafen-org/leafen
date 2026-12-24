package drive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/drive/v3"
)

// ToolsAbout is the line the drive's own group of tools is listed with on
// the map of leafen_operations: what a person sets out to do with them.
const ToolsAbout = "Leafen Drive: find, read, write, move, copy and trash files and folders, their versions, workspaces, the organization's templates, drive settings and the storage they take."

// The fields a file is answered with when a tool lists or makes one: what an
// agent needs to tell files apart and go on with one.
const toolFileFields = "id,name,mimeType,parents,driveId,size,modifiedTime,createdTime,starred,trashed,trashedTime,owners(displayName,emailAddress),webViewLink"

// ToolGroups are what the drive offers a person's agent on their connection
// to the server, in the groups leafen_operations lists them by: each one a
// request to the drive's own API (Google Drive API v3's shape, under
// /drive/v3/ and /drive/upload/v3/, and the admin console's), so the drive
// decides on its routes who may do what, for an agent as for its person.
// The fifteen of the first list are a person's common work in the drive;
// the rest wait in their groups.
func ToolGroups() []agenttools.Group {
	return []agenttools.Group{
		{Name: Name, About: ToolsAbout, Tools: Tools()},
		{Name: Name + "-sharing", Tools: slices.Concat(sharingTools(), reviewTools(), signatureTools()),
			About: "Leafen Drive: share files and folders, see and answer who asks for access, comment, ask for approvals and electronic signatures, follow activity, and manage shared drives and their members."},
		{Name: Name + "-templates", Tools: slices.Concat(templateTools(), templateCategoryTools(), defaultTemplateTools()),
			About: "Leafen Drive: the organization's template gallery — list its templates, submit a file as one, approve or take one out, its categories —, and the default templates new presentations show."},
		{Name: Name + "-import", Tools: slices.Concat(importTools(), migrationTools()),
			About: "Leafen Drive: move files in from Google Drive, Dropbox, OneDrive or SharePoint, start to end, and bring what changed since — a person's own, or, for an administrator, a whole organization's."},
		{Name: Name + "-labels", Tools: slices.Concat(labelTools(), labelAdminTools()),
			About: "Leafen Drive: the organization's labels — classify files by a label and its fields' values, read those on a file, and, for administrators, make, change, publish and delete the labels."},
		{Name: Name + "-admin", Tools: slices.Concat(adminTools(), outsideEditorTools(), installedAppAdminTools()),
			About: "Leafen Drive's admin console: people's org units and the settings on them, giving a person's files to another, bringing deleted files back, shared drives, outside editors and which installed apps reach the drive."},
		{Name: Name + "-directory", Tools: directoryTools(),
			About: "Leafen Drive's admin console, whom files are shared with and whom people find: target audiences, custom directories, the allowlisted domains, and who is hidden from others."},
		{Name: Name + "-compliance", Tools: complianceTools(),
			About: "Leafen Drive's admin console, data protection and legal matters: the rules that keep sensitive files in, with their detectors, alerts and log; trust rules for who shares with whom; retention rules; and matters' holds, searches and exports."},
	}
}

// Tools are the drive's own group of tools, files and folders and a
// person's ground (ToolGroups).
func Tools() []agenttools.Tool {
	return slices.Concat(fileTools(), rewindTools(), workspaceTools(), appTools())
}

// fileTools are the tools on files and folders themselves.
func fileTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-list-files", Title: "List or search files", Top: true, Reads: true,
			Description: "Lists the person's files and folders in Leafen Drive, newest first, or those a query finds, a fullText search's " +
				"best match first. query is a Google Drive search query, such as `'FOLDER_ID' in parents and trashed = false`, `name contains 'plan'`, `fullText contains 'budget'` " +
				"or `mimeType = 'application/vnd.google-apps.folder'`; without one, everything not in the trash. An Obsidian " +
				"vault synced here is the folder that holds one named .obsidian, its notes Markdown files. `trashed = true` " +
				"lists the trash, each item with its trashedTime. Besides Google's terms: `'FOLDER_ID' in ancestors` is everything in a " +
				"folder at any depth, `'ADDRESS' in sharedTo` what the person themself shared straight with someone and `'ADDRESS' in sharedFrom` what someone " +
				"shared with them, `awaitingMyApproval = true` and `approvalRequestedByMe = true` the approvals still open, " +
				"`assignedToMe = true` the comments given to the person as tasks, `sharedOutside = true` what people outside the organization open, " +
				"`suggestions = true` the files with suggested edits (tracked changes) the person may take or turn down, " +
				"`unorganized = true` what went to its owner's My Drive as someone else took it out of their folder or deleted the folder, " +
				"and what the person owns in a folder they no longer see. Shared " +
				"drives' items come with sharedDrives true. Pass " +
				"nextPageToken back as pageToken for more. incompleteSearch true means the search found more than it lists, or that files " +
				"changed just now aren't in it yet: add words, or ask again.",
			Input: schema(map[string]any{
				"query":        text("A Google Drive search query (the q of files.list)."),
				"orderBy":      text("Such as `modifiedTime desc`, `name` or `folder,name`."),
				"pageSize":     number("How many to answer, 1 to 100 (100 by default): more come by pageToken."),
				"pageToken":    text("The nextPageToken of the answer before, for its next page."),
				"sharedDrives": boolean("Include the shared drives' items as well as the person's own."),
			}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					Query, OrderBy, PageToken string
					PageSize                  int
					SharedDrives              bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{"fields": {"nextPageToken,incompleteSearch,files(" + toolFileFields + ")"}, "q": {in.Query}}
				if in.Query == "" {
					query.Set("q", "trashed = false")
				}
				set(query, "orderBy", in.OrderBy)
				set(query, "pageToken", in.PageToken)
				// A hundred files are what an agent reads in one answer: two
				// hundred ran past what its client takes in at once.
				if in.PageSize > 0 {
					query.Set("pageSize", fmt.Sprint(min(in.PageSize, 100)))
				}
				if in.SharedDrives {
					query.Set("corpora", "allDrives")
					query.Set("includeItemsFromAllDrives", "true")
					query.Set("supportsAllDrives", "true")
				}
				return toolRequest(ctx, filesListHTTPMethod, filesListPath, query, nil, "")
			},
		},
		{
			Name: "drive-get-file", Title: "Get a file's details", Top: true, Reads: true,
			Description: "Gets one file's or folder's details in Leafen Drive: its name, kind, folder, size, owner, times, link and what " +
				"the person may do with it (capabilities).",
			Input: schema(map[string]any{"fileId": text("The file's or folder's id.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, filesGetHTTPMethod, routed(filesGetPath, id), url.Values{"fields": {"*"}, "supportsAllDrives": {"true"}}, nil, "")
			},
		},
		{
			Name: "drive-read-file", Title: "Read a file's content", Top: true, Reads: true,
			Description: "Reads a file's content in Leafen Drive. asText true gives its words as text: a Word, Excel, PowerPoint, " +
				"Hangul or PDF file's as the drive reads them for search, a text file's as they are. Otherwise its bytes as they " +
				"are (a large file as an address to download it from). With revisionId (drive-list-versions) an earlier version's, " +
				"as text or as bytes, for the file's editors. A folder has no content: list it with drive-list-files.",
			Input: schema(map[string]any{
				"fileId":     text("The file's id."),
				"asText":     boolean("Give the file's words as text."),
				"revisionId": text("An earlier version's id, to read it in place of the file as it is now."),
			}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					FileID, RevisionID string
					AsText             bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				switch {
				case in.FileID == "":
					return nil, errors.New("give fileId, the file's id")
				case in.AsText:
					query := url.Values{"mimeType": {"text/plain"}, "leafenCutNote": {"true"}}
					set(query, "leafenRevisionId", in.RevisionID)
					return toolRequest(ctx, filesExportHTTPMethod, routed(filesExportPath, in.FileID), query, nil, "")
				}
				method, path := filesGetHTTPMethod, routed(filesGetPath, in.FileID)
				if in.RevisionID != "" {
					method, path = revisionsGetHTTPMethod, routed(revisionsGetPath, in.FileID, in.RevisionID)
				}
				return toolRequest(ctx, method, path, url.Values{"alt": {"media"}, "supportsAllDrives": {"true"}}, nil, "")
			},
		},
		{
			Name: "drive-create-folder", Title: "Make a folder", Top: true,
			Description: "Makes a folder in Leafen Drive, in the folder parentId names (a shared drive's id for its top), or at the " +
				"top of the person's My Drive. To gather files without moving them, as the drive's workspaces do, make a " +
				"workspace instead: drive-create-workspace, then drive-add-to-workspace.",
			Input: schema(map[string]any{"name": text("The folder's name."), "parentId": text("The folder to make it in.")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Name, ParentID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Name) == "" {
					return nil, errors.New("give the folder a name")
				}
				folder := v3.FolderType
				body := fileChangeWire{Name: &in.Name, MimeType: &folder}
				if in.ParentID != "" {
					body.Parents = []string{in.ParentID}
				}
				return toolRequest(ctx, filesCreateHTTPMethod, filesCreatePath, url.Values{"fields": {toolFileFields}, "supportsAllDrives": {"true"}}, inOrder{body}, "")
			},
		},
		{
			Name: "drive-create-file", Title: "Make a file", Top: true,
			Description: "Makes a text file in Leafen Drive with the text given as its content (plain text unless mimeType says otherwise, " +
				"such as text/markdown or text/csv), in the folder parentId names or at the top of My Drive. Text makes no Word, Excel, " +
				"PowerPoint, Hangul or PDF file, picture or archive: one named or typed so is refused.",
			Input: schema(map[string]any{
				"name":     text("The file's name, with its ending, such as notes.md."),
				"content":  text("The file's content, as text."),
				"mimeType": text("The content's type, a text one; text/plain by default."),
				"parentId": text("The folder to make it in."),
			}, "name", "content"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Name, Content, MimeType, ParentID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Name) == "" {
					return nil, errors.New("give the file a name")
				}
				metadata := fileChangeWire{Name: &in.Name}
				if in.ParentID != "" {
					metadata.Parents = []string{in.ParentID}
				}
				body, kind, err := multipartBody(inOrder{metadata}, contentType(in.MimeType), in.Content)
				if err != nil {
					return nil, err
				}
				query := url.Values{"uploadType": {"multipart"}, "leafenWords": {"true"}, "fields": {toolFileFields}, "supportsAllDrives": {"true"}}
				return toolRequest(ctx, http.MethodPost, v3.UploadAlias+"files", query, body, kind)
			},
		},
		{
			Name: "drive-write-file", Title: "Replace a file's content", Top: true,
			Description: "Replaces a text file's content in Leafen Drive with the text given, as the file's new version (its earlier " +
				"versions stay in its version history). Only a text file takes it, such as plain text, Markdown, CSV, HTML, JSON or code: " +
				"a Word, Excel, PowerPoint, Hangul or PDF file, a picture or an archive would no longer open, so it is refused and stays " +
				"as it is. mimeType is the content's type; the file's own by default.",
			Input: schema(map[string]any{
				"fileId":   text("The file's id."),
				"content":  text("The file's new content, as text."),
				"mimeType": text("The content's type, a text one."),
			}, "fileId", "content"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, Content, MimeType string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" {
					return nil, errors.New("give fileId, the file's id")
				}
				query := url.Values{"uploadType": {"media"}, "leafenWords": {"true"}, "fields": {toolFileFields}, "supportsAllDrives": {"true"}}
				// Bytes of no given type keep the file's own.
				kind := in.MimeType
				if kind == "" {
					kind = "application/octet-stream"
				}
				return toolRequest(ctx, http.MethodPatch, v3.UploadAlias+"files/"+url.PathEscape(in.FileID), query, []byte(in.Content), kind)
			},
		},
		{
			Name: "drive-update-file", Title: "Rename, move or star a file", Top: true, RouteAsks: true,
			Description: "Changes a file's or folder's details in Leafen Drive: its name, description or star, or the folder it is " +
				"in: moveTo, a folder's id (a shared drive's for its top), with moveFrom, the folder it is in now (its parents " +
				"from drive-get-file; the person's own item that shows none moves with moveTo alone); moveFrom alone takes an item someone else put in a folder the person edits out of it, to its " +
				"owner's My Drive. Only a shared drive's managers move a folder into it, or anything out of it. removeFromView takes an item someone else shared out of the person's lists; it stays shared. " +
				"formattedDescription is a description with bold, italic, underline, links or a bulleted list, in place of description " +
				"and as drive-get-file's leafenDescription gives it. " +
				"Give only what changes.",
			Input: schema(map[string]any{
				"fileId":      text("The file's or folder's id."),
				"name":        text("Its new name."),
				"description": text("Its new description."),
				"formattedDescription": map[string]any{"type": "array", "description": "Its new description, line by line.",
					"items": map[string]any{"type": "object", "properties": map[string]any{
						"listed": boolean("The line is in a bulleted list."),
						"runs": map[string]any{"type": "array", "description": "The line's words, in runs of one formatting.", "items": map[string]any{
							"type": "object", "required": []string{"text"}, "properties": map[string]any{"text": text("The words."), "bold": boolean("Bold."),
								"italic": boolean("Italic."), "underline": boolean("Underlined."), "link": text("A web or mail address they link to.")}}}}}},
				"starred":        boolean("Star it, or take its star off."),
				"folderColor":    text("A folder's color as the person sees it, no one else, #rrggbb: the nearest of the drive's 24 is kept."),
				"removeFromView": boolean("Take an item someone else shared out of Shared with me, Recent and Home, or put it back."),
				"moveTo":         text("The folder to move it to."),
				"moveFrom":       text("The folder it is in now."),
			}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					FileID, Name, MoveTo, MoveFrom, FolderColor string
					Description                                 *string
					FormattedDescription                        json.RawMessage
					Starred, RemoveFromView                     *bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" {
					return nil, errors.New("give fileId, the file's or folder's id")
				}
				body := fileChangeWire{Description: in.Description, Starred: in.Starred, RemovedByMe: in.RemoveFromView}
				if in.Name != "" {
					body.Name = &in.Name
				}
				if len(in.FormattedDescription) > 0 {
					if err := json.Unmarshal(in.FormattedDescription, &body.LeafenDescription); err != nil {
						return nil, errors.New("give formattedDescription as its lines, each {listed, runs: [{text, bold, italic, underline, link}]}")
					}
				}
				if in.FolderColor != "" {
					body.FolderColorRgb = &in.FolderColor
				}
				query := url.Values{"fields": {toolFileFields}, "supportsAllDrives": {"true"}}
				if in.MoveTo != "" && in.MoveFrom == "" {
					return nil, errors.New("give moveFrom with moveTo: the folder it is in now")
				}
				// A move names the folder it leaves, as the Drive API asks: an
				// item is in one folder.
				set(query, "addParents", in.MoveTo)
				set(query, "removeParents", in.MoveFrom)
				return toolRequest(ctx, filesUpdateHTTPMethod, routed(filesUpdatePath, in.FileID), query, inOrder{body}, "")
			},
		},
		{
			Name: "drive-copy-file", Title: "Copy a file", Top: true,
			Description: "Copies a file in Leafen Drive, into the folder parentId names or beside the file, under name or " +
				"\"Copy of\" its name. A folder can't be copied.",
			Input: schema(map[string]any{"fileId": text("The file's id."), "name": text("The copy's name."), "parentId": text("The folder to put the copy in.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, Name, ParentID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" {
					return nil, errors.New("give fileId, the file's id")
				}
				body := fileChangeWire{}
				if in.Name != "" {
					body.Name = &in.Name
				}
				if in.ParentID != "" {
					body.Parents = []string{in.ParentID}
				}
				return toolRequest(ctx, filesCopyHTTPMethod, routed(filesCopyPath, in.FileID), url.Values{"fields": {toolFileFields}, "supportsAllDrives": {"true"}}, inOrder{body}, "")
			},
		},
		trashTool("drive-trash-file", "Move a file to the trash", true,
			"Moves a file or folder in Leafen Drive to the trash, a folder with everything in it but what others own, which goes "+
				"to their My Drive. It stays there 30 days, and drive-restore-file takes it back."),
		trashTool("drive-restore-file", "Take a file back from the trash", false,
			"Takes a file or folder in Leafen Drive back out of the trash, to where it was."),
		{
			Name: "drive-list-versions", Title: "List a file's versions", Reads: true,
			Description: "Lists a file's versions in Leafen Drive, oldest first, with who made each and when, its name where it has " +
				"one, and whether it is kept forever; read one with drive-read-file and its revisionId. The newest are on the last " +
				"page: pass nextPageToken back as pageToken for more.",
			Input: schema(map[string]any{"fileId": text("The file's id."), "pageToken": text("The nextPageToken of the answer before.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, token, err := filePage(arguments)
				if err != nil {
					return nil, err
				}
				query := url.Values{"fields": {"*"}, "pageSize": {"200"}}
				set(query, "pageToken", token)
				return toolRequest(ctx, revisionsListHTTPMethod, routed(revisionsListPath, id), query, nil, "")
			},
		},
		{
			// Its route asks of a version published to the web (v3.AgentAsks), and
			// says nothing to ask of a name or of keeping it: the tool leaves that
			// to the route, as drive-update-file does of a move.
			Name: "drive-update-version", Title: "Name or keep a file's version", RouteAsks: true,
			Description: "Gives a version of a file in Leafen Drive a name (name \"\" takes it away), or keeps it forever or not " +
				"(keepForever). Versions go by themselves thirty days after a newer one came, or past the hundred newest, but one " +
				"with a name or kept forever stays.",
			Input: schema(map[string]any{
				"fileId":      text("The file's id."),
				"revisionId":  text("The version's id (drive-list-versions)."),
				"name":        text("The version's name, or \"\" for none."),
				"keepForever": boolean("Keep the version forever."),
			}, "fileId", "revisionId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					FileID, RevisionID string
					Name               *string
					KeepForever        *bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || in.RevisionID == "" {
					return nil, errors.New("give fileId and revisionId, the version's id from drive-list-versions")
				}
				if in.Name == nil && in.KeepForever == nil {
					return nil, errors.New("give name or keepForever")
				}
				return toolRequest(ctx, revisionsUpdateHTTPMethod, routed(revisionsUpdatePath, in.FileID, in.RevisionID), url.Values{"fields": {"*"}},
					inOrder{revisionChangeWire{Name: in.Name, KeepForever: in.KeepForever}}, "")
			},
		},
		{
			Name: "drive-restore-version", Title: "Go back to a file's version",
			Description: "Makes an earlier version of a file in Leafen Drive its newest again; the versions before, the one it " +
				"was on too, stay in its version history.",
			Input: schema(map[string]any{"fileId": text("The file's id."), "revisionId": text("The version's id (drive-list-versions).")}, "fileId", "revisionId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, RevisionID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || in.RevisionID == "" {
					return nil, errors.New("give fileId and revisionId, the version's id from drive-list-versions")
				}
				return toolRequest(ctx, revisionsRestoreHTTPMethod, routed(revisionsRestorePath, in.FileID, in.RevisionID),
					url.Values{"fields": {toolFileFields}}, nil, "")
			},
		},
		{
			Name: "drive-delete-file", Title: "Delete a file for good", RouteAsks: true,
			Description: "Deletes a file or folder in Leafen Drive for good, skipping the trash: it can't be undone. Prefer " +
				"drive-trash-file.",
			Input: schema(map[string]any{"fileId": text("The file's or folder's id.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, filesDeleteHTTPMethod, routed(filesDeletePath, id), url.Values{"supportsAllDrives": {"true"}}, nil, "")
			},
		},
		{
			Name: "drive-empty-trash", Title: "Empty the trash", RouteAsks: true,
			Description: "Deletes everything in the person's trash in Leafen Drive for good, or a shared drive's trash (driveId) " +
				"where they manage it. It can't be undone.",
			Input: schema(map[string]any{"driveId": text("A shared drive's id, for its trash.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ DriveID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{}
				set(query, "driveId", in.DriveID)
				return toolRequest(ctx, filesDeleteHTTPMethod, routed(filesDeletePath, "trash"), query, nil, "")
			},
		},
	}
}

// trashTool moves a file to the trash, or takes it back out.
func trashTool(name, title string, trashed bool, description string) agenttools.Tool {
	return agenttools.Tool{
		Name: name, Title: title, Top: true, Description: description,
		Input: schema(map[string]any{"fileId": text("The file's or folder's id.")}, "fileId"),
		Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
			id, err := fileID(arguments)
			if err != nil {
				return nil, err
			}
			return toolRequest(ctx, filesUpdateHTTPMethod, routed(filesUpdatePath, id), url.Values{"fields": {toolFileFields}, "supportsAllDrives": {"true"}},
				inOrder{fileChangeWire{Trashed: &trashed}}, "")
		},
	}
}
