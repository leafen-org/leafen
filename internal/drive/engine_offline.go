package drive

import (
	"encoding/json"
	"net/http"

	"leafen.org/leafen/internal/account"
)

// serveEngineFiles answers /office/engine/files: the files of a package and
// their sizes, which a device where the person turned offline on keeps to
// open and edit files without the server. Where the organization allows no
// offline use it answers none.
func (service *Service) serveEngineFiles(response http.ResponseWriter, request *http.Request) {
	identity, _ := account.FromRequest(request)
	ctx := request.Context()
	name := request.URL.Query().Get("for")
	allowed, err := service.api.MayUseOffline(ctx, identity.UserID)
	if err == nil && !allowed {
		http.Error(response, "the organization allows no offline use", http.StatusForbidden)
		return
	}
	pkg, found, findErr := service.engineFor(ctx, identity.UserID, name)
	if err != nil || findErr != nil {
		http.Error(response, "the editors can't be read now", http.StatusServiceUnavailable)
		return
	}
	if !found {
		http.NotFound(response, request)
		return
	}
	files, err := engineFiles(pkg)
	if err != nil {
		http.Error(response, "the editors can't be read now", http.StatusServiceUnavailable)
		return
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(response).Encode(map[string]any{"hash": pkg.Hash, "files": files})
}
