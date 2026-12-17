package drive

import (
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// SearchTool is the tool that searches the person's files, which an agent
// searching Leafen's pages alone is pointed at (app.Service.SearchTool).
const SearchTool = "drive-list-files"

// Links are the drive's addresses a person copies — a file's (its
// webViewLink, …/edit, …/sign), a folder's or shared drive's, and a file's in
// its office editor (/office/<kind>/d/<id>/…) — each with the tool that reads
// what it names, as v3's linkTarget reads the same addresses for another
// service's links: an agent handed one for a page is told that call
// (app.Service.Links).
func Links() []agenttools.Link {
	file := func(wildcard func(string) string, _ url.Values) map[string]any {
		return map[string]any{"fileId": wildcard("fileId"), "asText": true}
	}
	return []agenttools.Link{
		{Path: "/drive/file/d/{fileId}", Tool: "drive-read-file", Arguments: file},
		{Path: "/drive/file/d/{fileId}/{rest...}", Tool: "drive-read-file", Arguments: file},
		{Path: "/office/{kind}/d/{fileId}/{rest...}", Tool: "drive-read-file", Arguments: file},
		{Path: "/drive/folders/{folderId}", Tool: SearchTool,
			Arguments: func(wildcard func(string) string, _ url.Values) map[string]any {
				return map[string]any{"query": "'" + wildcard("folderId") + "' in parents and trashed = false"}
			}},
	}
}
