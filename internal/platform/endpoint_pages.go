package platform

import (
	"net/http"
	"path"

	"leafen.org/leafen/internal/outbound"
)

// An endpoint's pages, as a page plugin's (outbound/pages.go): a public
// endpoint that declares pages answers {"packageFile": "<name>", "status"}
// for one of its package's site/ files, which Leafen sends as it is in the
// package under a policy of its own — no origin, scripts only from the
// endpoint's address — never a body the worker made.

// sitePrefix is where a package keeps its endpoints' pages.
const sitePrefix = "site/"

// servePage sends one of the package's site/ files as the worker named it.
func (service *Service) servePage(response http.ResponseWriter, request *http.Request, app *installed, endpoint endpointPart, name string,
	status int, plain func(int, string)) {
	clean := path.Clean("/" + name)[1:]
	if !endpoint.Pages || clean == "" || clean != name {
		plain(http.StatusBadGateway, "The app's answer isn't one Leafen sends.")
		return
	}
	data, found, err := service.file(request.Context(), app.manifest.Slug, sitePrefix+clean)
	if err != nil {
		plain(http.StatusInternalServerError, "Leafen couldn't read the app.")
		return
	}
	if !found {
		plain(http.StatusNotFound, "Not found.")
		return
	}
	header := response.Header()
	outbound.SealAnswer(header)
	if outbound.PageHeaders(header, clean) {
		data = outbound.PageWithShim(data)
	}
	header.Set("Cache-Control", "no-cache")
	response.WriteHeader(status)
	if request.Method != http.MethodHead {
		_, _ = response.Write(data)
	}
}
