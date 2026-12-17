package platform

import (
	"net/http"
	"slices"
)

// An app says which of its actions change nothing (its manifest's reads), so
// a person's key that only reads runs those and no other. The platform holds
// such an action to it, whoever runs it: the app's data only answers
// (sqlite3_stmt_readonly), its calls to the server's services go as a key's
// that reads (account.GradeRead), and it sends no notice.

// actionReads says whether an app's action only reads.
func (manifest Manifest) actionReads(action string) bool {
	return slices.Contains(manifest.Reads, action)
}

// Changes says whether a request may change anything (app.Service.Changes):
// one that isn't a reading method does, but for an action that only reads.
func (service *Service) Changes(request *http.Request) bool {
	switch request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	case http.MethodPost:
		app, action, found := service.actionOf(request.URL.Path)
		return !found || !app.manifest.actionReads(action)
	}
	return true
}
